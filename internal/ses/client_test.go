package ses

import (
	"acm/internal/config"
	"acm/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type mockTransport func(*http.Request) (*http.Response, error)

type sendRequest struct {
	FromEmailAddress, ReplyToAddresses, Subject string
	Destination, Cc, Bcc                        []string
	TriggerType                                 int
	Template                                    struct {
		TemplateID   uint64
		TemplateData string
	}
}

func (m mockTransport) RoundTrip(req *http.Request) (*http.Response, error) { return m(req) }
func fakeSES(t *testing.T, transport mockTransport) *Client {
	t.Helper()
	c, err := New(&config.SES{
		Region: "ap-guangzhou", SecretID: "test-id", SecretKey: "fake-key", From: "notice@example.org", ReplyTo: "reply@example.org",
		Subject: "领取通知", TemplateID: 123, PromotionSubject: "晋级通知", PromotionTemplateID: 234, AwardSubject: "获奖通知",
	})
	if err != nil {
		t.Fatal(err)
	}
	c.api.WithHttpTransport(transport)
	return c
}
func response(data string) (*http.Response, error) {
	body := `{"Response":{` + data + `,"RequestId":"sample"}}`
	return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestTemplateSend(t *testing.T) {
	sent := time.Date(2025, 6, 30, 16, 0, 0, 0, time.UTC)
	msg := model.Notification{Kind: model.MailClaim, TemplateID: 777, To: "a@example.org", Event: "赛<事>{{code}}", Name: "甲\n<b>", Code: "CExampleCode", Starts: sent, Ends: sent.Add(time.Hour)}
	calls := 0
	c := fakeSES(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" || r.URL.Host != endpoint || r.Method != "POST" || r.Header.Get("X-TC-Action") != "SendEmail" || r.Header.Get("Authorization") == "" {
			t.Fatal("not a signed SES request")
		}
		var content sendRequest
		if err := json.NewDecoder(r.Body).Decode(&content); err != nil {
			t.Fatal("invalid JSON")
		}
		if len(content.Destination) != 1 || content.Destination[0] != msg.To || len(content.Cc) != 0 || len(content.Bcc) != 0 || content.Template.TemplateID != msg.TemplateID || content.TriggerType != 1 || content.ReplyToAddresses != "reply@example.org" || content.FromEmailAddress != "notice@example.org" || content.Subject != "领取通知" {
			t.Fatal("unexpected addressing or template")
		}
		var data map[string]string
		if json.Unmarshal([]byte(content.Template.TemplateData), &data) != nil || len(data) != 5 || data["code"] != msg.Code || data["name"] != "甲 &lt;b&gt;" || data["event_name"] != "赛&lt;事&gt;&#123;&#123;code&#125;&#125;" || data["start_time"] != "2025-07-01 00:00:00" || data["end_time"] != "2025-07-01 01:00:00" {
			t.Fatal("invalid or unsafe template variables")
		}
		return response(`"MessageId":"accepted-id"`)
	})
	if status, id := c.Send(t.Context(), msg); status != model.MailAccepted || id != "accepted-id" || calls != 1 {
		t.Fatal("acceptance was not recorded")
	}
}

func TestResultTemplates(t *testing.T) {
	for _, tc := range []struct {
		kind, subject, field string
		id                   uint64
	}{
		{model.MailPromotion, "晋级通知", "next_event_name", 456},
		{model.MailAward, "获奖通知", "award", 345},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			msg := model.Notification{To: "a@example.org", Event: "春季赛", Name: "小明", Kind: tc.kind, TemplateID: tc.id, Detail: "甲&乙<组>{{code}}"}
			c := fakeSES(t, func(r *http.Request) (*http.Response, error) {
				var request sendRequest
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Subject != tc.subject || request.Template.TemplateID != tc.id {
					t.Fatal("wrong result template or subject")
				}
				var values map[string]string
				if json.Unmarshal([]byte(request.Template.TemplateData), &values) != nil || len(values) != 3 ||
					values["name"] != msg.Name || values["event_name"] != msg.Event || values[tc.field] != "甲&amp;乙&lt;组&gt;&#123;&#123;code&#125;&#125;" {
					t.Fatal("incorrect result variables")
				}
				return response(`"MessageId":"result-id"`)
			})
			if status, id := c.Send(t.Context(), msg); status != model.MailAccepted || id != "result-id" {
				t.Fatal("missing receipt for email without a code")
			}
		})
	}
}

func TestNoTemplateFallback(t *testing.T) {
	c := fakeSES(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected mail request")
		return nil, nil
	})
	if c.DefaultTemplateID(model.MailClaim) != 123 || c.DefaultTemplateID(model.MailPromotion) != 234 ||
		c.DefaultTemplateID(model.MailAward) != 0 || c.DefaultTemplateID("other") != 0 {
		t.Fatal("incorrect environment template defaults")
	}
	for _, msg := range []model.Notification{
		{Kind: model.MailClaim, Code: "not-a-fallback"},
		{Kind: model.MailPromotion, Detail: "决赛"},
		{Kind: model.MailAward, Detail: "一等奖"},
		{Kind: "other", TemplateID: 123, Detail: "一等奖", Code: "not-a-fallback"},
		{TemplateID: 123, Code: "not-a-fallback"},
		{Kind: model.MailPromotion, TemplateID: 234, Detail: " "},
		{Kind: model.MailAward, TemplateID: 345, Detail: "\u200b"},
		{Kind: model.MailAward, TemplateID: 345, Code: "not-a-fallback"},
		{Kind: model.MailClaim, TemplateID: 123, Detail: "一等奖"},
		{Kind: model.MailClaim, TemplateID: 123, Code: " "},
	} {
		msg.To, msg.Name, msg.Event = "a@example.org", "小明", "春季赛"
		if status, id := c.Send(t.Context(), msg); status != model.MailFailed || id != "" {
			t.Fatal("invalid email should be rejected before dispatch")
		}
	}
}

func TestResultTitleBreaks(t *testing.T) {
	for _, title := range []string{"一等奖", "本科生非专业组一等奖", "重庆邮电大学程序设计竞赛"} {
		if resultTitle(title) != title {
			t.Fatal("short title was changed")
		}
	}
	for _, title := range []string{
		"重庆邮电大学第二十四届大学生程序设计竞赛暨 ACM 校队选拔赛（决赛）",
		"本科生非专业组程序设计竞赛一等奖",
		"大学生程序设计大赛优秀组织奖（甲组）<b>{{code}}",
	} {
		formatted := resultTitle(title)
		if !strings.Contains(formatted, "\u200b") || !strings.Contains(formatted, "程序设计") ||
			strings.Contains(formatted, "大学\u200b生") || strings.Contains(formatted, "组\u200b织") ||
			strings.Contains(formatted, "\u200b\u200b") || strings.Trim(formatted, "\u200b") != formatted {
			t.Fatalf("unexpected line breaks in %q", formatted)
		}
		plain := strings.NewReplacer("\u200b", "", "\u00a0", " ").Replace(formatted)
		if plain != text(title) {
			t.Fatal("wrapping changed the escaped title")
		}
	}
}

func TestUncertainSendNeverRetries(t *testing.T) {
	for _, tc := range []struct{ result, want string }{
		{"", model.MailUnknown},
		{`"Error":{"Code":"FailedOperation.SendEmailErr","Message":"ambiguous"}`, model.MailUnknown},
		{`"Error":{"Code":"FailedOperation.ExceedSendLimit","Message":"provider private text"}`, model.MailFailed},
		{`"MessageId":"CExampleCode"`, model.MailUnknown},
	} {
		calls := 0
		c := fakeSES(t, func(r *http.Request) (*http.Response, error) {
			calls++
			if tc.result == "" {
				return nil, context.DeadlineExceeded
			}
			return response(tc.result)
		})
		if state, id := c.Send(t.Context(), model.Notification{Kind: model.MailClaim, TemplateID: 123, To: "a@example.org", Code: "CExampleCode"}); calls != 1 || state != tc.want || id != "" {
			t.Fatalf("send calls %d status %s", calls, state)
		}
	}
}

func TestDeliveryStatus(t *testing.T) {
	for _, tc := range []struct {
		send, delivery int
		want           string
	}{
		{0, 0, model.MailAccepted}, {0, 8, model.MailAccepted}, {0, 1, model.MailDelivered}, {0, 2, model.MailFailed}, {0, 3, model.MailFailed}, {1010, 1, model.MailFailed}, {2001, 1, model.MailAccepted}, {9999, 1, model.MailAccepted},
	} {
		calls := 0
		c := fakeSES(t, func(r *http.Request) (*http.Response, error) {
			calls++
			var q struct{ RequestDate, MessageId string }
			if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.MessageId != "mail-1" || r.Header.Get("X-TC-Action") != "GetSendEmailStatus" {
				t.Fatal("incorrect status request")
			}
			if calls == 1 && q.RequestDate == "2025-06-30" {
				return response(`"EmailStatusList":[]`)
			}
			if calls != 2 || q.RequestDate != "2025-07-01" {
				t.Fatal("incorrect query day")
			}
			return response(fmt.Sprintf(`"EmailStatusList":[{"MessageId":"other","ToEmailAddress":"a@example.org","SendStatus":0,"DeliverStatus":1},{"MessageId":"mail-1","ToEmailAddress":"b@example.org","SendStatus":0,"DeliverStatus":1},{"MessageId":"mail-1","ToEmailAddress":"a@example.org","SendStatus":%d,"DeliverStatus":%d}]`, tc.send, tc.delivery))
		})
		if got := c.Check(t.Context(), "mail-1", "a@example.org", time.Date(2025, 6, 30, 15, 59, 59, 0, time.UTC)); calls != 2 || got != tc.want {
			t.Fatalf("status %s, calls %d", got, calls)
		}
	}
}
