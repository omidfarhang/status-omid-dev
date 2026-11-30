package models

import "time"

// User is an admin account.
type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Theme        string    `json:"theme"`
	CreatedAt    time.Time `json:"created_at"`
}

// Session is a hashed opaque session cookie.
type Session struct {
	ID        int64
	UserID    int64
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// Setting is a key/value application setting.
type Setting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// PublicStatus is a stub payload for the public status page API.
type PublicStatus struct {
	Title       string `json:"title"`
	Blurb       string `json:"blurb"`
	Overall     string `json:"overall"`
	SetupNeeded bool   `json:"setup_needed,omitempty"`
	Message     string `json:"message,omitempty"`
}

// OverviewStub is a minimal admin overview payload for phase 1.
type OverviewStub struct {
	ChecksUp      int `json:"checks_up"`
	ChecksDown    int `json:"checks_down"`
	ChecksUnknown int `json:"checks_unknown"`
	AgentsOnline  int `json:"agents_online"`
	AgentsOffline int `json:"agents_offline"`
}
