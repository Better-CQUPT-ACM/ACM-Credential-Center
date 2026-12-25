package model

import (
	"time"
)

type EventDetails struct {
	Name       string    `json:"name"`
	EventGroup string    `json:"eventGroup,omitempty"`
	Starts     time.Time `json:"startsAt"`
	Ends       time.Time `json:"endsAt"`
}

type Event struct {
	EventDetails
	Total               int   `json:"total"`
	Claimed             int   `json:"claimed"`
	ID                  int64 `json:"id"`
	MailIntervalSeconds int   `json:"mailIntervalSeconds"`
}

type EventChanges struct {
	Name       *string    `json:"name"`
	EventGroup *string    `json:"eventGroup"`
	Starts     *time.Time `json:"startsAt"`
	Ends       *time.Time `json:"endsAt"`
}

type Participant struct {
	Profile
	CredentialVersion int     `json:"credentialVersion"`
	HasAccount        bool    `json:"hasAccount"`
	HasPassword       bool    `json:"hasPassword"`
	ID                int64   `json:"id"`
	Status            string  `json:"status"`
	ClaimedAt         *string `json:"claimedAt"`
}

type LoginPair struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (p LoginPair) Complete() bool { return p.Username != "" && p.Password != "" }

type ClaimResult struct {
	LoginPair
	Name       string `json:"name"`
	EventName  string `json:"eventName"`
	EventGroup string `json:"eventGroup,omitempty"`
	Room       string `json:"room"`
}

type Audit struct {
	ID      int64  `json:"id"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	Result  string `json:"result"`
	Created string `json:"createdAt"`
}

const SessionLifetime = 7 * 24 * time.Hour

type Session struct {
	Key       []byte
	CSRF      string
	ExpiresAt time.Time
}
type Profile struct {
	Name      string `json:"name"`
	StudentID string `json:"studentId"`
	Email     string `json:"email"`
	Category  string `json:"category"`
	College   string `json:"college"`
	ExamRoom  string `json:"examRoom"`
}
type ProfileChanges struct {
	Name      *string `json:"name"`
	StudentID *string `json:"studentId"`
	Email     *string `json:"email"`
	Category  *string `json:"category"`
	College   *string `json:"college"`
	ExamRoom  *string `json:"examRoom"`
}
type ImportResult struct {
	Count        int       `json:"count"`
	Added        int       `json:"added"`
	Updated      int       `json:"updated"`
	Unchanged    int       `json:"unchanged"`
	EmailChanges int       `json:"emailChanges"`
	Rows         []Profile `json:"rows,omitempty"`
}
