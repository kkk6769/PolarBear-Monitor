package model

import "time"

// PushToken stores a device FCM token for push notifications.
type PushToken struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Token     string    `gorm:"uniqueIndex;size:512" json:"token"`
	Platform  string    `gorm:"size:32" json:"platform"`
	CreatedAt time.Time `json:"created_at"`
}

func (PushToken) TableName() string {
	return "push_tokens"
}
