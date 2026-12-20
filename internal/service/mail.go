package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"context"
	"fmt"
	"log"
	"time"
)

type Mailer interface {
	Send(context.Context, model.Notification) (status, messageID string)
	Check(context.Context, string, string, time.Time) string
}

// Configure once during startup before serving HTTP or starting the worker.
func (s *Service) WithMailer(provider Mailer) *Service { s.mailer = provider; return s }
func (s *Service) MailEnabled() bool                   { return s.mailer != nil }
func (s *Service) MailStatuses(eid int64) (model.MailOverview, error) {
	result, err := s.store.MailStatuses(eid)
	result.Enabled = s.MailEnabled()
	result.PendingChecks = result.Enabled && result.PendingChecks
	return result, err
}

func (s *Service) MailProgress(eid int64) (model.MailQueue, error) {
	return s.store.MailProgress(eid)
}

func (s *Service) ControlMail(session model.Session, eid, version int64, action string) error {
	label := map[string]string{"pause": "暂停邮件发送", "resume": "继续邮件发送", "cancel": "取消邮件发送"}[action]
	if label == "" {
		return model.Forbidden
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		count, err := tx.ControlMail(eid, version, action)
		if err != nil {
			return err
		}
		return tx.Audit(label, target(eid, count))
	})
}

func (s *Service) SetMailInterval(session model.Session, eid int64, seconds int) error {
	if seconds < 1 || seconds > 3600 {
		return model.Invalid("邮件发送间隔须为 1 至 3600 秒")
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.SetMailInterval(eid, seconds); err != nil {
			return err
		}
		return tx.Audit("调整邮件发送间隔", fmt.Sprintf("赛事 #%d · %d 秒", eid, seconds))
	})
}

func (s *Service) QueueMail(session model.Session, eid, version int64, action string, ids, tokenIDs, jobIDs []int64) error {
	if !s.MailEnabled() {
		return model.Invalid("邮件服务未配置或配置无效")
	}
	label := map[string]string{"send": "发送领取通知", "resend": "补发领取通知", "refresh": "刷新投递状态"}[action]
	if label == "" {
		return model.Forbidden
	}
	versions := tokenIDs
	if action == "resend" {
		versions = jobIDs
	}
	if len(ids) == 0 || len(ids) > maxRows || (action != "refresh" && len(versions) != len(ids)) || (action != "send" && len(tokenIDs) != 0) || (action != "resend" && len(jobIDs) != 0) {
		return model.Invalid("请选择有效的通知记录")
	}
	seen := map[int64]bool{}
	for i, id := range ids {
		if id <= 0 || seen[id] || (action != "refresh" && versions[i] <= 0) {
			return model.Invalid("选择包含重复或无效记录")
		}
		seen[id] = true
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.QueueMail(eid, version, action, ids, versions); err != nil {
			return err
		}
		return tx.Audit(label, target(eid, len(ids)))
	})
}

// At most five sends and five status checks per second, one request at a time.
func (s *Service) RunMail(ctx context.Context) {
	if !s.MailEnabled() {
		return
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Minute)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-cleanup.C:
			if err := s.store.RecoverMail(); err != nil {
				log.Print("邮件任务恢复失败")
			}
		case <-tick.C:
			if err := s.sendNext(ctx); err != nil {
				log.Print("邮件任务处理失败，未自动重发")
			}
			if err := s.checkNext(ctx); err != nil {
				log.Print("邮件状态更新失败")
			}
		}
	}
}

func (s *Service) sendNext(ctx context.Context) error {
	id, err := s.store.TakeMail()
	if err != nil || id == 0 {
		return err
	}
	return s.store.Transaction(func(tx *repository.Tx) error {
		// Keep the code row locked from final eligibility check until SES returns,
		// so a claim, revocation or rotation cannot commit in the middle of dispatch.
		message, err := tx.MailMessage(id)
		switch err {
		case model.InvalidClaim:
			return tx.FinishMail(id, model.MailCancelled, "", 0)
		case model.CorruptCode:
			return tx.FinishMail(id, model.MailFailed, "", 0)
		case nil:
		default:
			return err
		}
		call, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		sent := time.Now().UnixMilli()
		status, mid := s.mailer.Send(call, message)
		return tx.FinishMail(id, status, mid, sent)
	})
}

func (s *Service) checkNext(ctx context.Context) error {
	item, err := s.store.NextMailCheck()
	if err != nil || item.ID == 0 {
		return err
	}
	call, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	status := s.mailer.Check(call, item.MessageID, item.Email, time.UnixMilli(item.Sent))
	var next *int64
	delays := [...]time.Duration{2 * time.Minute, 10 * time.Minute, time.Hour}
	if status == model.MailAccepted && item.Checks < len(delays) {
		at := time.Now().Add(delays[item.Checks]).UnixMilli()
		next = &at
	}
	return s.store.ApplyMailCheck(item, status, next)
}
