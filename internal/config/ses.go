package config

import (
	"net/mail"
	"strconv"
	"strings"
	"unicode"
)

type SES struct {
	SecretID, SecretKey, Region, From, ReplyTo, Subject string
	TemplateID                                          uint64
}

func sesConfig(get func(string) string) *SES {
	v := &SES{
		SecretID: get("ACM_SES_SECRET_ID"), SecretKey: get("ACM_SES_SECRET_KEY"),
		Region: get("ACM_SES_REGION"), From: get("ACM_SES_FROM"),
		ReplyTo: get("ACM_SES_REPLY_TO"), Subject: get("ACM_SES_SUBJECT"),
	}
	if v.Region == "" {
		v.Region = "ap-guangzhou"
	}
	if v.Region != "ap-guangzhou" && v.Region != "ap-hongkong" {
		return nil
	}
	if v.Subject == "" {
		v.Subject = "比赛账号领取通知"
	}
	// SES also interpolates template variables in the subject. Keep it static.
	if strings.TrimSpace(v.Subject) == "" || strings.ContainsAny(v.Subject, "{}") {
		return nil
	}
	var err error
	v.TemplateID, err = strconv.ParseUint(get("ACM_SES_TEMPLATE_ID"), 10, 64)
	if err != nil || v.TemplateID == 0 || strings.TrimSpace(v.SecretID) == "" || strings.TrimSpace(v.SecretKey) == "" {
		return nil
	}
	for _, value := range []string{v.SecretID, v.SecretKey, v.Region, v.From, v.ReplyTo, v.Subject} {
		if strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) }) >= 0 {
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
