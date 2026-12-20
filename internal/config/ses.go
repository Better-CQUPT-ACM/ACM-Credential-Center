package config

import (
	"net/mail"
	"strconv"
	"strings"
	"unicode"
)

type SES struct {
	SecretID, SecretKey, Region, From, ReplyTo       string
	Subject, PromotionSubject, AwardSubject          string
	TemplateID, PromotionTemplateID, AwardTemplateID uint64
}

func unsafeHeader(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
	}) >= 0
}

func sesTemplate(get func(string) string, prefix, fallback string) (uint64, string) {
	subject := get(prefix + "SUBJECT")
	if subject == "" {
		subject = fallback
	}
	// SES also interpolates template variables in the subject. Keep it static.
	if strings.TrimSpace(subject) == "" || strings.ContainsAny(subject, "{}") || unsafeHeader(subject) {
		return 0, fallback
	}
	// A database template can use the subject even without an environment ID.
	id, err := strconv.ParseUint(get(prefix+"TEMPLATE_ID"), 10, 64)
	if err != nil {
		return 0, subject
	}
	return id, subject
}

func sesConfig(get func(string) string) *SES {
	v := &SES{
		SecretID: get("ACM_SES_SECRET_ID"), SecretKey: get("ACM_SES_SECRET_KEY"),
		Region: get("ACM_SES_REGION"), From: get("ACM_SES_FROM"),
		ReplyTo: get("ACM_SES_REPLY_TO"),
	}
	if v.Region == "" {
		v.Region = "ap-guangzhou"
	}
	if v.Region != "ap-guangzhou" && v.Region != "ap-hongkong" {
		return nil
	}
	if strings.TrimSpace(v.SecretID) == "" || strings.TrimSpace(v.SecretKey) == "" {
		return nil
	}
	v.TemplateID, v.Subject = sesTemplate(get, "ACM_SES_", "比赛账号领取通知")
	v.PromotionTemplateID, v.PromotionSubject = sesTemplate(get, "ACM_SES_PROMOTION_", "比赛晋级通知")
	v.AwardTemplateID, v.AwardSubject = sesTemplate(get, "ACM_SES_AWARD_", "比赛获奖通知")
	for _, value := range []string{v.SecretID, v.SecretKey, v.From, v.ReplyTo} {
		if unsafeHeader(value) {
			return nil
		}
	}
	from, err := mail.ParseAddress(v.From)
	if err != nil || strings.Contains(v.From, ":") || (v.From != from.Address && (from.Name == "" || v.From != from.Name+" <"+from.Address+">")) {
		return nil
	}
	if v.ReplyTo != "" {
		reply, err := mail.ParseAddress(v.ReplyTo)
		if err != nil || reply.Address != v.ReplyTo {
			return nil
		}
	}
	return v
}
