package model

import (
	"time"
)

const (
	MailQueued    = "queued"
	MailSending   = "sending"
	MailAccepted  = "accepted"
	MailDelivered = "delivered"
	MailFailed    = "failed"
	MailUnknown   = "unknown"
	MailCancelled = "cancelled"
)

type MailOverview struct {
	Enabled             bool         `json:"enabled"`
	Cursor              string       `json:"cursor,omitempty"`
	PendingChecks       bool         `json:"pendingChecks"`
	MailIntervalSeconds int          `json:"mailIntervalSeconds"`
	Queue               MailQueue    `json:"queue"`
	Rows                []MailStatus `json:"rows"`
}

type MailQueue struct {
	ID        int64 `json:"id"`
	Total     int   `json:"total"`
	Processed int   `json:"processed"`
	Queued    int   `json:"queued"`
	Sending   int   `json:"sending"`
	Cancelled int   `json:"cancelled"`
	Paused    bool  `json:"paused"`
}

type MailStatus struct {
	ID         int64   `json:"id"`
	TokenID    *int64  `json:"tokenId"`
	JobID      *int64  `json:"jobId"`
	Status     string  `json:"status"`
	UpdatedAt  *string `json:"updatedAt"`
	Eligible   bool    `json:"eligible"`
	CanRefresh bool    `json:"canRefresh"`
}

// Notification exists only while delivering one authorized template request.
type Notification struct {
	To, Name, Event, Code string
	Starts, Ends          time.Time
}
