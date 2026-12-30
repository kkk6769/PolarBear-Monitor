package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/polarbear/monitor/model"
)

const fcmScope = "https://www.googleapis.com/auth/firebase.messaging"

// FCMNotifier sends push notifications via the Firebase Cloud Messaging HTTP v1 API.
type FCMNotifier struct {
	projectID string
	ts        oauth2.TokenSource
	client    *http.Client
}

// newFCMNotifier loads a service-account JSON file and prepares an OAuth2 token
// source for the FCM v1 API.
func newFCMNotifier(credentialsPath string) (*FCMNotifier, error) {
	data, err := os.ReadFile(credentialsPath)
	if err != nil {
		return nil, fmt.Errorf("read service account: %w", err)
	}
	var sa struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(data, &sa); err != nil {
		return nil, fmt.Errorf("parse service account: %w", err)
	}
	conf, err := google.JWTConfigFromJSON(data, fcmScope)
	if err != nil {
		return nil, fmt.Errorf("jwt config: %w", err)
	}
	return &FCMNotifier{
		projectID: sa.ProjectID,
		ts:        conf.TokenSource(context.Background()),
		client:    &http.Client{Timeout: 10 * time.Second},
	}, nil
}

// SendAll delivers title/body to every registered device token.
func (n *FCMNotifier) SendAll(ctx context.Context, title, body string) {
	if n == nil {
		return
	}
	var tokens []model.PushToken
	if err := db.Find(&tokens).Error; err != nil {
		log.Printf("[fcm] load tokens: %v", err)
		return
	}
	if len(tokens) == 0 {
		log.Printf("[fcm] no registered tokens, skip")
		return
	}
	for _, t := range tokens {
		if err := n.Send(ctx, t.Token, title, body); err != nil {
			log.Printf("[fcm] send failed (%s...): %v", truncate(t.Token, 12), err)
		} else {
			log.Printf("[fcm] sent (%s...)", truncate(t.Token, 12))
		}
	}
}

// Send delivers one message to a single device token.
func (n *FCMNotifier) Send(ctx context.Context, token, title, body string) error {
	oauthToken, err := n.ts.Token()
	if err != nil {
		return fmt.Errorf("oauth token: %w", err)
	}
	payload := map[string]interface{}{
		"message": map[string]interface{}{
			"token": token,
			"notification": map[string]string{
				"title": title,
				"body":  body,
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", n.projectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+oauthToken.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("fcm http %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
