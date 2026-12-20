package config

import (
	"testing"
)

func TestMailConfiguration(t *testing.T) {
	v := map[string]string{"ACM_SES_SECRET_ID": "test-only", "ACM_SES_SECRET_KEY": "not-real", "ACM_SES_TEMPLATE_ID": "123", "ACM_SES_FROM": "组委会 <notify@example.org>", "ACM_SES_REPLY_TO": "support@example.org"}
	get := func(key string) string { return v[key] }
	cfg := sesConfig(get)
	if cfg == nil || cfg.TemplateID != 123 || cfg.Region != "ap-guangzhou" || cfg.ReplyTo != "support@example.org" {
		t.Fatal("invalid SES configuration")
	}
	for key, bad := range map[string]string{"ACM_SES_SECRET_ID": "", "ACM_SES_SECRET_KEY": "", "ACM_SES_REGION": "bad.example.org", "ACM_SES_REPLY_TO": "User <a@example.org>", "ACM_SES_FROM": "a@example.org,b@example.org"} {
		old := v[key]
		v[key] = bad
		if sesConfig(get) != nil {
			t.Fatalf("accepted invalid %s", key)
		}
		v[key] = old
	}
	for _, subject := range []string{"领取码 {{code}}", "{{name}}，你好", "{{event_name}}", "主题{", "主题}", "unsafe\nBcc:b@example.org", " "} {
		v["ACM_SES_SUBJECT"] = subject
		if c := sesConfig(get); c == nil || c.TemplateID != 0 || c.Subject != "比赛账号领取通知" {
			t.Fatal("unsafe subject should disable only its environment ID and fall back to a safe subject")
		}
	}
	v["ACM_SES_SUBJECT"] = "春季赛报名确认"
	if c := sesConfig(get); c == nil || c.Subject != "春季赛报名确认" {
		t.Fatal("static subject rejected")
	}
}

func TestSESWithoutEnvironmentTemplates(t *testing.T) {
	v := map[string]string{
		"ACM_SES_SECRET_ID": "test-only", "ACM_SES_SECRET_KEY": "not-real", "ACM_SES_FROM": "notify@example.org",
		"ACM_SES_PROMOTION_SUBJECT": "决赛晋级通知",
	}
	get := func(key string) string { return v[key] }
	for _, id := range []string{"", "0", "bad", "18446744073709551616"} {
		v["ACM_SES_PROMOTION_TEMPLATE_ID"] = id
		c := sesConfig(get)
		if c == nil || c.TemplateID != 0 || c.PromotionTemplateID != 0 || c.AwardTemplateID != 0 ||
			c.Subject != "比赛账号领取通知" || c.PromotionSubject != "决赛晋级通知" || c.AwardSubject != "比赛获奖通知" {
			t.Fatal("a database template must work independently of the environment IDs")
		}
	}
}

func TestIndependentMailTemplates(t *testing.T) {
	v := map[string]string{
		"ACM_SES_SECRET_ID": "test-only", "ACM_SES_SECRET_KEY": "not-real", "ACM_SES_FROM": "notify@example.org",
		"ACM_SES_PROMOTION_TEMPLATE_ID": "234", "ACM_SES_AWARD_TEMPLATE_ID": "345",
	}
	get := func(key string) string { return v[key] }
	c := sesConfig(get)
	if c == nil || c.TemplateID != 0 || c.PromotionTemplateID != 234 || c.PromotionSubject != "比赛晋级通知" ||
		c.AwardTemplateID != 345 || c.AwardSubject != "比赛获奖通知" {
		t.Fatal("result templates should work without an account template")
	}
	v["ACM_SES_TEMPLATE_ID"] = "123"
	v["ACM_SES_PROMOTION_SUBJECT"] = "{{next_event_name}}"
	v["ACM_SES_AWARD_SUBJECT"] = "获奖喜报"
	c = sesConfig(get)
	if c == nil || c.TemplateID != 123 || c.PromotionTemplateID != 0 || c.PromotionSubject != "比赛晋级通知" || c.AwardSubject != "获奖喜报" || c.AwardTemplateID != 345 {
		t.Fatal("unsafe promotion subject should only disable the promotion template")
	}
	v["ACM_SES_PROMOTION_TEMPLATE_ID"] = "bad"
	v["ACM_SES_PROMOTION_SUBJECT"] = "晋级结果"
	v["ACM_SES_AWARD_SUBJECT"] = "获奖\r\nBcc:a@example.org"
	c = sesConfig(get)
	if c == nil || c.TemplateID != 123 || c.Subject != "比赛账号领取通知" || c.PromotionTemplateID != 0 || c.AwardTemplateID != 0 || c.AwardSubject != "比赛获奖通知" {
		t.Fatal("invalid result templates should not affect account mail")
	}
}
