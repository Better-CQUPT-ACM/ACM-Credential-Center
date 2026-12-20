package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"strconv"
	"strings"
)

func templateID(id uint64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatUint(id, 10)
}

// A single server runs the mail worker. Publish only committed settings and
// take a copy for each dispatch without a database query on every idle tick.
func (s *Service) MailTemplates() (model.MailTemplates, error) {
	s.templateMu.Lock()
	defer s.templateMu.Unlock()
	if s.templates == nil {
		t, err := s.store.MailTemplates()
		if err != nil {
			return t, err
		}
		t.ServiceReady = s.mailer != nil
		if t.Version == 0 && t.ServiceReady {
			t.Claim = templateID(s.mailer.DefaultTemplateID(model.MailClaim))
			t.Promotion = templateID(s.mailer.DefaultTemplateID(model.MailPromotion))
			t.Award = templateID(s.mailer.DefaultTemplateID(model.MailAward))
		}
		s.templates = &t
	}
	return *s.templates, nil
}

func (s *Service) SaveMailTemplates(session model.Session, t model.MailTemplates) (model.MailTemplates, error) {
	for _, value := range []*string{&t.Claim, &t.Promotion, &t.Award} {
		*value = strings.TrimSpace(*value)
		if *value == "" {
			continue
		}
		id, err := strconv.ParseUint(*value, 10, 64)
		if err != nil || id == 0 || len(*value) > 20 {
			return t, model.Invalid("模板 ID 须为正整数，留空可停用该类邮件")
		}
		*value = templateID(id)
	}
	s.templateMu.Lock()
	defer s.templateMu.Unlock()
	t.Version++
	t.ServiceReady = s.mailer != nil
	err := s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.SaveMailTemplates(t); err != nil {
			return err
		}
		return tx.Audit("更新邮件模板", "全局")
	})
	if err == nil {
		s.templates = &t
	}
	return t, err
}
