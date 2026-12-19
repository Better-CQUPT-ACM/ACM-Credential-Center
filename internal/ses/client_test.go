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

func (m mockTransport) RoundTrip(req *http.Request) (*http.Response, error) { return m(req) }
func fakeSES(t *testing.T, transport mockTransport) *Client {
	t.Helper()
	c, err := New(&config.SES{Region: "ap-guangzhou", SecretID: "test-id", SecretKey: "fake-key", From: "notice@example.org", ReplyTo: "reply@example.org", Subject: "领取通知", TemplateID: 123})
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
	msg := model.Notification{To: "a@example.org", Event: "赛<事>{{code}}", Name: "甲\n<b>", Code: "CExampleCode", Starts: sent, Ends: sent.Add(time.Hour)}
	calls := 0
	c := fakeSES(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" || r.URL.Host != endpoint || r.Method != "POST" || r.Header.Get("X-TC-Action") != "SendEmail" || r.Header.Get("Authorization") == "" {
			t.Fatal("not a signed SES request")
		}
		var content struct {
			FromEmailAddress, ReplyToAddresses, Subject string
			Destination, Cc, Bcc                        []string
			TriggerType                                 int
			Template                                    struct {
				TemplateID   int
				TemplateData string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&content); err != nil {
			t.Fatal("invalid JSON")
		}
		if len(content.Destination) != 1 || content.Destination[0] != msg.To || len(content.Cc) != 0 || len(content.Bcc) != 0 || content.Template.TemplateID != 123 || content.TriggerType != 1 || content.ReplyToAddresses != "reply@example.org" || content.FromEmailAddress != "notice@example.org" || content.Subject != "领取通知" {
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
		if state, id := c.Send(t.Context(), model.Notification{To: "a@example.org", Code: "CExampleCode"}); calls != 1 || state != tc.want || id != "" {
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
