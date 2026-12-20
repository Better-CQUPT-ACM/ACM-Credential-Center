package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"acm/internal/secure"
	"crypto/subtle"
	"sync"
	"time"
)

type Service struct {
	store       *repository.Store
	operator    *secure.Operator
	mailer      Mailer
	templateMu  sync.Mutex
	templates   *model.MailTemplates
	loginMu     sync.Mutex
	failures    int
	lockedUntil time.Time
}

func New(db *repository.Store, operator *secure.Operator) *Service {
	return &Service{store: db, operator: operator}
}

func (s *Service) cooldown() error {
	if s.lockedUntil.IsZero() {
		return nil
	}
	if time.Now().Before(s.lockedUntil) {
		return model.LoginLocked
	}
	s.lockedUntil, s.failures = time.Time{}, 0
	return nil
}

func (s *Service) LoginCooldown() error {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	return s.cooldown()
}

func (s *Service) Login(user, password string) (string, error) {
	// Serialize password checks for the single administrator. No database
	// transaction is held during Argon2id, and other API calls remain independent.
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if err := s.cooldown(); err != nil {
		return "", err
	}
	if s.operator == nil || user == "" || password == "" || len(password) > 1024 {
		return "", model.FailedLogin
	}
	known, valid := s.operator.Verify(user, password)
	if !valid {
		s.store.Failure("管理员登录", "管理端")
		if known {
			s.failures++
			if s.failures == 5 {
				s.lockedUntil = time.Now().Add(time.Hour)
				s.store.Failure("管理员登录冷却", "管理端")
				return "", model.LoginLocked
			}
		}
		return "", model.FailedLogin
	}
	session := secure.Token()
	if err := s.store.Login(s.operator.SessionID(session)); err != nil {
		return "", err
	}
	s.failures = 0
	return session, nil
}

type SessionPolicy struct {
	Write, RequireFresh, Background bool
}

func (s *Service) Authorize(cookie, csrf string, policy SessionPolicy) (model.Session, error) {
	if s.operator == nil || cookie == "" {
		return model.Session{}, model.Unauthorized
	}
	key := s.operator.SessionID(cookie)
	expected, created, err := s.store.Session(key)
	if err != nil {
		return model.Session{}, err
	}
	if policy.Write && subtle.ConstantTimeCompare([]byte(expected), []byte(csrf)) != 1 {
		return model.Session{}, model.Forbidden
	}
	if policy.RequireFresh && time.Now().UnixMilli()-created >= 900000 {
		return model.Session{}, model.Unauthorized
	}
	if !policy.Background {
		if err = s.store.Touch(key); err != nil {
			return model.Session{}, err
		}
	}
	return model.Session{Key: key, CSRF: expected}, nil
}
func (s *Service) Logout(session model.Session) error { return s.store.Logout(session.Key) }
func (s *Service) ReportLimit(kind string)            { s.store.Failure("限制访问", kind) }
