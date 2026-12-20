package model

import (
	"strconv"
	"time"
)

const (
	MailClaim     = "claim"
	MailPromotion = "promotion"
	MailAward     = "award"

	MailQueued    = "queued"
	MailSending   = "sending"
	MailAccepted  = "accepted"
	MailDelivered = "delivered"
	MailFailed    = "failed"
	MailUnknown   = "unknown"
	MailCancelled = "cancelled"
)

// Keep IDs as decimal strings through JSON to avoid rounding them in browsers.
type MailTemplates struct {
	Version      int64  `json:"version"`
	Claim        string `json:"claim"`
	Promotion    string `json:"promotion"`
	Award        string `json:"award"`
	ServiceReady bool   `json:"serviceReady" gorm:"-"`
}

func (t MailTemplates) ID(kind string) uint64 {
	var value string
	switch kind {
	case MailClaim:
		value = t.Claim
	case MailPromotion:
		value = t.Promotion
	case MailAward:
		value = t.Award
	}
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0
	}
	return id
}

type MailOverview struct {
	Kind                string       `json:"kind"`
	TemplateID          string       `json:"templateId,omitempty"`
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
	EntryID    *int64  `json:"entryId,omitempty"`
	Detail     string  `json:"detail,omitempty"`
	SentDetail string  `json:"sentDetail,omitempty"`
	TokenID    *int64  `json:"tokenId"`
	JobID      *int64  `json:"jobId"`
	Status     string  `json:"status"`
	UpdatedAt  *string `json:"updatedAt"`
	Eligible   bool    `json:"eligible"`
	CanRefresh bool    `json:"canRefresh"`
}

type MailRequest struct {
	QueueID       int64    `json:"queueId"`
	IDs           []int64  `json:"ids"`
	EntryIDs      []int64  `json:"entryIds"`
	TokenIDs      []int64  `json:"tokenIds"`
	JobIDs        []int64  `json:"jobIds"`
	ConfirmResend *bool    `json:"confirmResend"`
	NextEventName *string  `json:"nextEventName"`
	Awards        []string `json:"awards"`
}

// Notification exists only while delivering one authorized template request.
type Notification struct {
	TemplateID            uint64
	Kind, Detail          string
	To, Name, Event, Code string
	Starts, Ends          time.Time
}
