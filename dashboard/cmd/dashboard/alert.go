package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/polarbear/monitor/model"
)

// AlertConfig holds alert thresholds and behavior.
type AlertConfig struct {
	Enabled         bool
	CPUThreshold    float64
	MemThreshold    float64
	DiskThreshold   float64
	Duration        time.Duration // sustained overload before alerting
	OfflineDuration time.Duration // offline grace period before alerting
	Cooldown        time.Duration // per-metric re-alert cooldown
}

const (
	metricCPU  = "cpu"
	metricMem  = "mem"
	metricDisk = "disk"
)

type metricState struct {
	aboveSince time.Time
	lastAlert  time.Time
}

type serverAlertState struct {
	name    string
	ip      string
	metrics map[string]*metricState

	offlineSince     time.Time
	offlineLastAlert time.Time
}

// AlertEngine detects sustained overload and offline conditions and fires
// push notifications with per-metric cooldown.
type AlertEngine struct {
	mu       sync.Mutex
	cfg      AlertConfig
	notifier *FCMNotifier
	states   map[uint64]*serverAlertState
}

func newAlertEngine(cfg AlertConfig, notifier *FCMNotifier) *AlertEngine {
	return &AlertEngine{
		cfg:      cfg,
		notifier: notifier,
		states:   make(map[uint64]*serverAlertState),
	}
}

func (a *AlertEngine) Enabled() bool {
	return a != nil && a.cfg.Enabled
}

func (a *AlertEngine) state(serverID uint64, name, ip string) *serverAlertState {
	s, ok := a.states[serverID]
	if !ok {
		s = &serverAlertState{
			name: name,
			ip:   ip,
			metrics: map[string]*metricState{
				metricCPU:  {},
				metricMem:  {},
				metricDisk: {},
			},
		}
		a.states[serverID] = s
	} else {
		if name != "" {
			s.name = name
		}
		if ip != "" {
			s.ip = ip
		}
	}
	return s
}

// MarkOnline resets offline tracking when a server comes back.
func (a *AlertEngine) MarkOnline(serverID uint64, name, ip string) {
	if !a.Enabled() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state(serverID, name, ip)
	s.offlineSince = time.Time{}
}

// MarkOffline records when a server goes offline.
func (a *AlertEngine) MarkOffline(serverID uint64, name, ip string) {
	if !a.Enabled() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state(serverID, name, ip)
	if s.offlineSince.IsZero() {
		s.offlineSince = time.Now()
	}
}

// CheckState evaluates CPU/mem/disk overload on each incoming state sample.
func (a *AlertEngine) CheckState(serverID uint64, name, ip string, host *model.Host, state *model.HostState) {
	if !a.Enabled() || state == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state(serverID, name, ip)

	now := time.Now()
	var memTotal, diskTotal uint64
	if host != nil {
		memTotal = host.MemTotal
		diskTotal = host.DiskTotal
	}

	checks := []struct {
		metric    string
		value     float64
		threshold float64
	}{
		{metricCPU, state.CPU, a.cfg.CPUThreshold},
		{metricMem, percent(state.MemUsed, memTotal), a.cfg.MemThreshold},
		{metricDisk, percent(state.DiskUsed, diskTotal), a.cfg.DiskThreshold},
	}

	for _, c := range checks {
		if c.threshold <= 0 {
			continue
		}
		ms := s.metrics[c.metric]
		if c.value > c.threshold {
			if ms.aboveSince.IsZero() {
				ms.aboveSince = now
			}
			sustained := now.Sub(ms.aboveSince) >= a.cfg.Duration
			cooled := ms.lastAlert.IsZero() || now.Sub(ms.lastAlert) >= a.cfg.Cooldown
			if sustained && cooled {
				ms.lastAlert = now
				a.fire(s, c.metric, c.value, c.threshold, now.Sub(ms.aboveSince))
			}
		} else {
			ms.aboveSince = time.Time{}
		}
	}
}

// SweepOffline checks offline servers and fires alerts after the grace period.
func (a *AlertEngine) SweepOffline() {
	if !a.Enabled() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for _, s := range a.states {
		if s.offlineSince.IsZero() {
			continue
		}
		sustained := now.Sub(s.offlineSince) >= a.cfg.OfflineDuration
		cooled := s.offlineLastAlert.IsZero() || now.Sub(s.offlineLastAlert) >= a.cfg.Cooldown
		if sustained && cooled {
			s.offlineLastAlert = now
			a.fireOffline(s, now.Sub(s.offlineSince))
		}
	}
}

func (a *AlertEngine) fire(s *serverAlertState, metric string, value, threshold float64, duration time.Duration) {
	label := map[string]string{
		metricCPU:  "CPU",
		metricMem:  "内存",
		metricDisk: "磁盘",
	}[metric]
	title := "🚨 PolarBear 告警"
	body := fmt.Sprintf("服务器 %s %s %.1f%% > %.0f%%（持续 %.0fs）\nIP: %s",
		s.name, label, value, threshold, duration.Seconds(), s.ip)
	a.notify(title, body)
}

func (a *AlertEngine) fireOffline(s *serverAlertState, duration time.Duration) {
	title := "🚨 PolarBear 告警"
	body := fmt.Sprintf("服务器 %s 已离线（%.0fs）\nIP: %s", s.name, duration.Seconds(), s.ip)
	a.notify(title, body)
}

func (a *AlertEngine) notify(title, body string) {
	if a.notifier == nil {
		log.Printf("[alert] %s | %s", title, body)
		return
	}
	go a.notifier.SendAll(context.Background(), title, body)
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}
