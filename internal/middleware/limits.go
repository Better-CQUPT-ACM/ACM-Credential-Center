package middleware

import (
	"acm/internal/model"
	"acm/internal/secure"
	"acm/internal/service"
	"github.com/gin-gonic/gin"
	"strconv"
	"sync"
	"time"
)

// Each key has a fixed one-minute window. Denied requests do not extend it.
// Global buckets bound the number of per-source and per-code entries.
type bucket struct {
	until time.Time
	count int
}
type Limiter struct {
	mu      sync.Mutex
	entries map[string]bucket
	sweep   time.Time
}
type quota struct {
	key string
	max int
}

func (l *Limiter) allow(rules ...quota) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := time.Now()
	if l.entries == nil {
		l.entries = make(map[string]bucket)
	}
	if t.After(l.sweep) {
		for k, v := range l.entries {
			if !t.Before(v.until) {
				delete(l.entries, k)
			}
		}
		l.sweep = t.Add(time.Minute)
	}
	for _, rule := range rules {
		if b := l.entries[rule.key]; t.Before(b.until) && b.count >= rule.max {
			return false, 1 + int(b.until.Sub(t).Seconds())
		}
	}
	for _, rule := range rules {
		b := l.entries[rule.key]
		if !t.Before(b.until) {
			b = bucket{until: t.Add(time.Minute)}
		}
		b.count++
		l.entries[rule.key] = b
	}
	return true, 0
}

func (l *Limiter) Limit(s *service.Service, kind string, total, perIP int) gin.HandlerFunc {
	return func(c *gin.Context) {
		if kind == "password" {
			if err := s.LoginCooldown(); err != nil {
				Fail(c, err)
				return
			}
		}
		if ok, seconds := l.allow(quota{kind, total}, quota{kind + ":" + c.GetString("source"), perIP}); !ok {
			if kind == "claim" {
				c.Header("Retry-After", strconv.Itoa(seconds))
			}
			if log, _ := l.allow(quota{"alarm:" + kind, 1}); log {
				s.ReportLimit(kind)
			}
			Fail(c, model.Limited)
			return
		}
		c.Next()
	}
}
func (l *Limiter) AllowCode(code string) bool {
	ok, _ := l.allow(quota{"code:" + string(secure.Digest(code)), 30})
	return ok
}
