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
}

const (
	metricCPU  = "cpu"
	metricMem  = "mem"
	metricDisk = "disk"
)

var metricLabel = map[string]string{
	metricCPU:  "CPU",
	metricMem:  "内存",
	metricDisk: "磁盘",
}

// metricState tracks a single metric's overload state (edge-triggered).
type metricState struct {
	aboveSince time.Time // 首次超过阈值的时间，用于「持续 N 秒」判定
	overloaded bool       // 当前是否处于过载状态
}

type serverAlertState struct {
	name    string
	ip      string
	metrics map[string]*metricState

	offlineSince   time.Time
	offlineAlerted bool // 本次离线是否已发出告警
}

// AlertEngine detects overload / offline transitions and fires one-shot
// notifications: once when a problem starts, once when it recovers.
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

// MarkOnline fires a recovery notification if the server was previously
// alerted as offline, then resets the offline state.
func (a *AlertEngine) MarkOnline(serverID uint64, name, ip string) {
	if !a.Enabled() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state(serverID, name, ip)
	if s.offlineAlerted {
		a.fireOnline(s, time.Since(s.offlineSince))
	}
	s.offlineSince = time.Time{}
	s.offlineAlerted = false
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
		s.offlineAlerted = false
	}
}

// CheckState evaluates CPU/mem/disk overload on each incoming state sample.
// Alerts fire once when sustained overload begins, recovery once when it ends.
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
			if !ms.overloaded {
				if ms.aboveSince.IsZero() {
					ms.aboveSince = now
				}
				if now.Sub(ms.aboveSince) >= a.cfg.Duration {
					sustained := now.Sub(ms.aboveSince)
					ms.overloaded = true
					ms.aboveSince = time.Time{}
					a.fireAlert(s, c.metric, c.value, c.threshold, sustained)
				}
			}
		} else {
			if ms.overloaded {
				ms.overloaded = false
				a.fireRecovery(s, c.metric, c.threshold)
			}
			ms.aboveSince = time.Time{}
		}
	}
}

// SweepOffline fires a one-shot offline alert after the grace period.
func (a *AlertEngine) SweepOffline() {
	if !a.Enabled() {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for _, s := range a.states {
		if s.offlineSince.IsZero() || s.offlineAlerted {
			continue
		}
		if now.Sub(s.offlineSince) >= a.cfg.OfflineDuration {
			s.offlineAlerted = true
			a.fireOfflineAlert(s, now.Sub(s.offlineSince))
		}
	}
}

func (a *AlertEngine) fireAlert(s *serverAlertState, metric string, value, threshold float64, duration time.Duration) {
	body := fmt.Sprintf("服务器 %s %s使用率 %.1f%% 超过阈值 %.0f%%（持续 %.0f 秒）\nIP: %s",
		s.name, metricLabel[metric], value, threshold, duration.Seconds(), s.ip)
	a.notify("🚨 PolarBear 告警", body)
}

func (a *AlertEngine) fireRecovery(s *serverAlertState, metric string, threshold float64) {
	body := fmt.Sprintf("服务器 %s %s已恢复正常（低于 %.0f%%）\nIP: %s",
		s.name, metricLabel[metric], threshold, s.ip)
	a.notify("✅ PolarBear 恢复", body)
}

func (a *AlertEngine) fireOfflineAlert(s *serverAlertState, duration time.Duration) {
	body := fmt.Sprintf("服务器 %s 已离线超过 %.0f 秒\nIP: %s",
		s.name, duration.Seconds(), s.ip)
	a.notify("🚨 PolarBear 告警", body)
}

func (a *AlertEngine) fireOnline(s *serverAlertState, duration time.Duration) {
	body := fmt.Sprintf("服务器 %s 已上线（离线了 %.0f 秒）\nIP: %s",
		s.name, duration.Seconds(), s.ip)
	a.notify("✅ PolarBear 恢复", body)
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
