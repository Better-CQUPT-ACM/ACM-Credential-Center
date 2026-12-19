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
	for key, bad := range map[string]string{"ACM_SES_SECRET_ID": "", "ACM_SES_SECRET_KEY": "", "ACM_SES_TEMPLATE_ID": "0", "ACM_SES_REGION": "bad.example.org", "ACM_SES_REPLY_TO": "User <a@example.org>", "ACM_SES_FROM": "a@example.org,b@example.org", "ACM_SES_SUBJECT": "unsafe\nBcc:b@example.org"} {
		old := v[key]
		v[key] = bad
		if sesConfig(get) != nil {
			t.Fatalf("accepted invalid %s", key)
		}
		v[key] = old
	}
	for _, subject := range []string{"领取码 {{code}}", "{{name}}，你好", "{{event_name}}", "主题{", "主题}"} {
		v["ACM_SES_SUBJECT"] = subject
		if sesConfig(get) != nil {
			t.Fatal("non-static subject enabled sending")
		}
	}
	v["ACM_SES_SUBJECT"] = "春季赛报名确认"
	if c := sesConfig(get); c == nil || c.Subject != "春季赛报名确认" {
		t.Fatal("static subject rejected")
	}
}
