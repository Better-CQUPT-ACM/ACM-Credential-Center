package model

import (
	"time"
)

type Event struct {
	Total               int       `json:"total"`
	Claimed             int       `json:"claimed"`
	ID                  int64     `json:"id"`
	Name                string    `json:"name"`
	EventGroup          string    `json:"eventGroup,omitempty"`
	Starts              time.Time `json:"startsAt"`
	Ends                time.Time `json:"endsAt"`
	MailIntervalSeconds int       `json:"mailIntervalSeconds"`
}

type Participant struct {
	Profile
	ID        int64   `json:"id"`
	Status    string  `json:"status"`
	ClaimedAt *string `json:"claimedAt"`
}

type LoginPair struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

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
type Session struct {
	Key  []byte
	CSRF string
}
type Profile struct {
	Name      string `json:"name"`
	StudentID string `json:"studentId"`
	Email     string `json:"email"`
	Category  string `json:"category"`
	College   string `json:"college"`
	ExamRoom  string `json:"examRoom"`
}
type ImportResult struct {
	Count int       `json:"count"`
	Rows  []Profile `json:"rows,omitempty"`
}
