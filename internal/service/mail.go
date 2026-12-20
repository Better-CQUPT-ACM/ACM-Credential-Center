package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"context"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"
)

type Mailer interface {
	DefaultTemplateID(kind string) uint64
	Send(context.Context, model.Notification) (status, messageID string)
	Check(context.Context, string, string, time.Time) string
}

// Configure once during startup before serving HTTP or starting the worker.
func (s *Service) WithMailer(provider Mailer) *Service { s.mailer = provider; return s }

func (s *Service) MailStatuses(eid int64, kind string) (model.MailOverview, error) {
	settings, err := s.MailTemplates()
	if err != nil {
		return model.MailOverview{}, err
	}
	result, err := s.store.MailStatuses(eid, kind)
	result.TemplateID = templateID(settings.ID(kind))
	result.Enabled = settings.ServiceReady && result.TemplateID != ""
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

func mailDetail(value string) (string, error) {
	if strings.IndexFunc(value, invalidNameRune) >= 0 {
		return "", model.Invalid("通知内容不能包含换行、控制字符或隐藏格式字符")
	}
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > 128 {
		return "", model.Invalid("下一场赛事名称或奖项须为 1 至 128 个字符")
	}
	return value, nil
}

func validateMail(kind, action string, r *model.MailRequest) error {
	const invalid = model.Invalid("请选择有效的通知记录")
	n := len(r.IDs)
	if n == 0 || n > maxRows {
		return invalid
	}
	needsEntry := kind != model.MailClaim && action != "add" && action != "refresh"
	if (action == "send" && kind == model.MailClaim) != (r.TokenIDs != nil) ||
		(action == "resend") != (r.JobIDs != nil) || needsEntry != (r.EntryIDs != nil) {
		return invalid
	}
	for _, ids := range [][]int64{r.IDs, r.TokenIDs, r.JobIDs, r.EntryIDs} {
		if ids == nil {
			continue
		}
		if len(ids) != n {
			return invalid
		}
		seen := make(map[int64]bool, n)
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return model.Invalid("选择包含重复或无效记录")
			}
			seen[id] = true
		}
	}
	writing := action == "add" || action == "edit"
	promotion := kind == model.MailPromotion && writing
	award := kind == model.MailAward && writing
	if promotion != (r.NextEventName != nil) || award != (r.Awards != nil) || award && len(r.Awards) != n {
		return model.Invalid("请填写下一场赛事名称或为每位选手分别填写奖项")
	}
	var err error
	if promotion {
		*r.NextEventName, err = mailDetail(*r.NextEventName)
		return err
	}
	for i, value := range r.Awards {
		if r.Awards[i], err = mailDetail(value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ChangeMailList(session model.Session, eid int64, kind, action string, r model.MailRequest) error {
	name := map[string]string{model.MailPromotion: "晋级名单", model.MailAward: "获奖名单"}[kind]
	op := map[string]string{"add": "加入", "edit": "编辑", "remove": "移出"}[action]
	if name == "" || op == "" || action == "edit" && len(r.IDs) != 1 {
		return model.Invalid("请选择有效的名单及选手")
	}
	if err := validateMail(kind, action, &r); err != nil {
		return err
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.ChangeMailList(eid, kind, action, r); err != nil {
			return err
		}
		return tx.Audit(op+name, target(eid, len(r.IDs)))
	})
}

func (s *Service) QueueMail(session model.Session, eid int64, kind, action string, r model.MailRequest) error {
	name := map[string]string{model.MailClaim: "领取通知", model.MailPromotion: "晋级通知", model.MailAward: "获奖通知"}[kind]
	label := map[string]string{"send": "发送" + name, "resend": "补发" + name, "refresh": "刷新" + name + "投递状态"}[action]
	if name == "" || label == "" {
		return model.Forbidden
	}
	settings, err := s.MailTemplates()
	if err != nil {
		return err
	}
	if !settings.ServiceReady || settings.ID(kind) == 0 {
		return model.Invalid(name + "邮件服务未配置或配置无效")
	}
	if err := validateMail(kind, action, &r); err != nil {
		return err
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.QueueMail(eid, kind, action, r); err != nil {
			return err
		}
		return tx.Audit(label, target(eid, len(r.IDs)))
	})
}

// At most five sends and five status checks per second, one request at a time.
func (s *Service) RunMail(ctx context.Context) {
	if s.mailer == nil {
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
	settings, err := s.MailTemplates()
	if err != nil {
		return err
	}
	var kinds []string
	for _, kind := range []string{model.MailClaim, model.MailPromotion, model.MailAward} {
		if settings.ID(kind) != 0 {
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		return nil
	}
	id, err := s.store.TakeMail(kinds...)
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
		message.TemplateID = settings.ID(message.Kind)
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
