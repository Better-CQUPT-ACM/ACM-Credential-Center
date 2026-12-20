package router

import (
	"acm/internal/model"
	"acm/internal/repository"
	"acm/internal/service"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

type mailRecorder struct {
	sent chan model.Notification
}

func (m *mailRecorder) DefaultTemplateID(string) uint64 { return 123 }

func (m *mailRecorder) Send(_ context.Context, msg model.Notification) (string, string) {
	m.sent <- msg
	if msg.To == "b@example.org" {
		return model.MailUnknown, ""
	}
	return model.MailAccepted, "test-message"
}
func (m *mailRecorder) Check(_ context.Context, id, email string, _ time.Time) string {
	if id == "test-message" && email == "a@example.org" {
		return model.MailDelivered
	}
	return model.MailFailed
}
func (f *fixture) mail(t *testing.T) []model.MailStatus {
	t.Helper()
	var result model.MailOverview
	raw := f.get(t, "events/1/mail")
	if err := json.Unmarshal([]byte(raw), &result); err != nil || !result.Enabled || result.MailIntervalSeconds < 1 || result.Rows == nil || strings.Contains(raw, "test-message") || strings.Contains(raw, "@") {
		t.Fatal("unsafe mail list")
	}
	return result.Rows
}
func (f *fixture) mailAction(action, body string) *httptest.ResponseRecorder {
	return f.admin("events/1/mail/"+action, strings.NewReader(body), "")
}
func (f *fixture) progress(t *testing.T) model.MailQueue {
	t.Helper()
	var q model.MailQueue
	var overview model.MailOverview
	if json.Unmarshal([]byte(f.get(t, "events/1/mail/progress")), &q) != nil ||
		json.Unmarshal([]byte(f.get(t, "events/1/mail")), &overview) != nil || overview.Queue != q ||
		q.Total != q.Queued+q.Sending+q.Cancelled+q.Processed || q.Cancelled < 0 {
		t.Fatal("inconsistent queue progress")
	}
	return q
}
func queueBody(q model.MailQueue) string { return fmt.Sprintf(`{"queueId":%d}`, q.ID) }
func (f *fixture) enableMail() *service.Service {
	app := service.New(f.store, f.operator).WithMailer(&mailRecorder{sent: make(chan model.Notification, 10)})
	f.h = New(f.cfg, app)
	return app
}
func (f *fixture) runMail(t *testing.T, app *service.Service) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); app.RunMail(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
}
func (f *fixture) waitMail(t *testing.T, pid int64, status string) model.MailStatus {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		for _, row := range f.mail(t) {
			if row.ID == pid && row.Status == status {
				return row
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("missing mail state %s", status)
	return model.MailStatus{}
}

func TestConfigureMailTemplates(t *testing.T) {
	f := setupEvent(t)
	const path = "mail/templates"
	read := func() model.MailTemplates {
		t.Helper()
		var cfg model.MailTemplates
		if err := json.Unmarshal([]byte(f.get(t, path)), &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	write := func(body string, want int) {
		t.Helper()
		status(t, f.admin(path, strings.NewReader(body), ""), want)
	}
	status(t, perform(f.h, req("GET", "admin/"+path, nil)), 401)
	if cfg := read(); cfg.ServiceReady || cfg.Version != 0 {
		t.Fatal("unexpected mail provider")
	}
	app, sent := f.recordNotices()
	if cfg := read(); !cfg.ServiceReady || cfg.Claim != "123" || cfg.Promotion != "123" {
		t.Fatal("missing environment defaults")
	}
	const empty = `{"version":0,"claim":"","promotion":"","award":""}`
	write(`{"version":0,"claim":"123"}`, 400)
	write(`{"version":0,"claim":"","promotion":"","award":"","enabled":true}`, 400)
	for _, id := range []string{"0", "-1", "1e2", "1.2", "18446744073709551616", "oops"} {
		write(fmt.Sprintf(`{"version":0,"claim":"","promotion":%q,"award":""}`, id), 400)
	}
	write(empty, 200)
	write(empty, 400)
	if cfg := read(); cfg.Version != 1 || cfg.Award != "" || !cfg.ServiceReady {
		t.Fatal("clearing templates failed")
	}
	status(t, f.admin("events/1/participants", strings.NewReader(single), ""), 204)
	report := f.addNotices(t, model.MailAward, `{"ids":[1],"awards":["金奖"]}`, 1)
	if report.Enabled {
		t.Fatal("environment default used after clearing template")
	}
	status(t, f.mailAction("send?kind=award", noticeBatch(report, 1)), 400)
	f.runMail(t, app)
	write(`{"version":1,"claim":"","promotion":"","award":" 18446744073709551615 "}`, 200)
	if f.noticeReport(t, model.MailPromotion).Enabled || !f.noticeReport(t, model.MailAward).Enabled {
		t.Fatal("template availability did not update independently")
	}
	status(t, f.mailAction("send?kind=award", noticeBatch(report, 1)), 202)
	select {
	case msg := <-sent:
		if msg.TemplateID != ^uint64(0) || msg.Detail != "金奖" {
			t.Fatal("dispatch did not use current template")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not pick up template")
	}
	f.enableMail()
	if cfg := read(); cfg.Version != 2 || cfg.Claim != "" || cfg.Award != "18446744073709551615" {
		t.Fatal("saved settings did not survive restart")
	}
}

func TestMailDelivery(t *testing.T) {
	f := setupEvent(t)
	if got := f.get(t, "events/1/mail"); !strings.Contains(got, `"enabled":false`) {
		t.Fatal("unconfigured sender")
	}
	status(t, f.mailAction("send", `{"ids":[1],"tokenIds":[1]}`), 400)
	provider := &mailRecorder{sent: make(chan model.Notification, 10)}
	app := service.New(f.store, f.operator).WithMailer(provider)
	f.h = New(f.cfg, app)
	if len(f.mail(t)) != 0 {
		t.Fatal("expected empty roster")
	}
	status(t, f.upload(t, "a.csv", []byte(sheetCSV), "false"), 200)
	if f.mail(t)[0].Eligible {
		t.Fatal("unissued participant can send")
	}
	issued := f.codes(t, "issue", "1,2")
	initial := f.mail(t)
	if len(initial) != 2 || !initial[0].Eligible || initial[0].JobID != nil {
		t.Fatal("eligibility")
	}
	body := fmt.Sprintf(`{"ids":[2,1],"tokenIds":[%d,%d]}`, *initial[1].TokenID, *initial[0].TokenID)
	for _, bad := range []string{`{}`, `{"ids":[1]}`, `{"ids":[1,2],"tokenIds":[1,999]}`, `{"ids":[2,1],"tokenIds":[1,2]}`, `{"ids":[1,1],"tokenIds":[1,1]}`, `{"ids":[1],"tokenIds":[1],"email":"intruder@example.org"}`} {
		status(t, f.mailAction("send", bad), 400)
	}
	status(t, f.admin("events/2/mail/send", strings.NewReader(body), ""), 400)
	status(t, perform(f.h, req("POST", "admin/events/1/mail/send", strings.NewReader(body))), 401)
	r := req("POST", "admin/events/1/mail/send", strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	crossSite := req("POST", "admin/events/1/mail/send", strings.NewReader(body))
	crossSite.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	crossSite.Header.Set("X-CSRF-Token", f.csrf)
	crossSite.Header.Set("Origin", "https://malicious.example.org")
	status(t, perform(f.h, crossSite), 403)
	if f.mail(t)[0].Status != "unsent" {
		t.Fatal("failed batch submitted partially")
	}
	outcomes := make(chan int, 2)
	for range 2 {
		go func() { outcomes <- f.mailAction("send", body).Code }()
	}
	if a, b := <-outcomes, <-outcomes; !(a == 202 && b == 400 || a == 400 && b == 202) {
		t.Fatalf("concurrent queue %d %d", a, b)
	}
	queued := f.mail(t)
	if queued[0].Status != "queued" || queued[1].Status != "queued" {
		t.Fatal("not queued")
	}
	// A pending notification should use the details at dispatch, not at enqueue.
	status(t, f.admin("events/1/edit", strings.NewReader(`{"name":"春季决赛","startsAt":"2021-01-01T00:00:00Z","endsAt":"2079-01-01T00:00:00Z"}`), ""), 200)
	f.runMail(t, app)
	first := f.waitMail(t, 1, "accepted")
	second := f.waitMail(t, 2, "unknown")
	var sent []int64
	expectRows(t, f.db.Table("mail_jobs").Pluck("sent", &sent), 2)
	previous := slices.Max(sent)
	if previous-slices.Min(sent) < 3000 {
		t.Fatal("worker skipped the default per-event interval")
	}
	if !first.CanRefresh || second.CanRefresh {
		t.Fatal("incorrect status lookup eligibility")
	}
	seen := map[string]string{}
	for range 2 {
		msg := <-provider.sent
		seen[msg.To] = msg.Code
		if msg.Event != "春季决赛" || msg.Name == "" || msg.Starts.UTC().Year() != 2021 || msg.Ends.UTC().Year() != 2079 {
			t.Fatal("missing or stale template data")
		}
	}
	for _, row := range issued {
		if seen[row[0]] != row[1] {
			t.Fatal("recipient code mismatch")
		}
	}
	status(t, f.mailAction("refresh", `{"ids":[1,2]}`), 400)
	status(t, f.mailAction("refresh", `{"ids":[1]}`), 202)
	f.waitMail(t, 1, "delivered")
	if len(provider.sent) != 0 {
		t.Fatal("automatic resend after uncertain response")
	}
	for _, flag := range []string{"", `,"confirmResend":false`, `,"confirmResend":null`, `,"confirmResend":"true"`} {
		body := fmt.Sprintf(`{"ids":[2],"jobIds":[%d]%s}`, *second.JobID, flag)
		status(t, f.mailAction("resend", body), 400)
	}
	if current := f.mail(t)[1]; current.Status != second.Status || *current.JobID != *second.JobID || len(provider.sent) != 0 {
		t.Fatal("unconfirmed resend changed a job")
	}
	resend := fmt.Sprintf(`{"ids":[2],"jobIds":[%d],"confirmResend":true}`, *second.JobID)
	status(t, f.mailAction("resend", resend), 202)
	status(t, f.mailAction("resend", resend), 400)
	retried := f.waitMail(t, 2, "unknown")
	var retriedJob struct{ Sent int64 }
	expectRows(t, f.db.Table("mail_jobs").Where(map[string]any{"id": *retried.JobID}).Take(&retriedJob), 1)
	if retriedJob.Sent-previous < 3000 {
		t.Fatal("explicit resend bypassed the event interval")
	}
	if *retried.JobID == *second.JobID || (<-provider.sent).Code != issued[1][1] {
		t.Fatal("explicit resend changed code or reused job")
	}
	status(t, f.redeem("00032", issued[0][1]), 200)
	status(t, f.mailAction("resend", fmt.Sprintf(`{"ids":[1],"jobIds":[%d],"confirmResend":true}`, *first.JobID)), 400)
	public := f.get(t, "events/1/mail") + f.get(t, "audit")
	for _, marker := range []string{issued[0][1], issued[1][1], "a@example.org", "test-message", "00123", "A1b"} {
		if strings.Contains(public, marker) {
			t.Fatal("private data in mail status or audit")
		}
	}
}

func TestEditParticipantMailRecipient(t *testing.T) {
	f := setupEvent(t)
	provider := &mailRecorder{sent: make(chan model.Notification, 2)}
	app := service.New(f.store, f.operator).WithMailer(provider)
	f.h = New(f.cfg, app)
	status(t, f.admin("events/1/participants", strings.NewReader(single), ""), 204)
	code := f.codes(t, "issue", "1")[0][1]
	edit := func(email string) {
		t.Helper()
		body := fmt.Sprintf(`{"id":1,"name":"更正姓名","email":%q}`, email)
		status(t, f.admin("events/1/participants/edit", strings.NewReader(body), ""), 204)
	}
	const send = `{"ids":[1],"tokenIds":[1]}`
	edit("first@example.org")
	status(t, f.mailAction("send", send), 400)
	status(t, f.mailAction("send", fmt.Sprintf(`{"ids":[1],"tokenIds":[1],"queueId":%d}`, f.progress(t).ID)), 202)
	edit("second@example.org")
	f.runMail(t, app)
	first := f.waitMail(t, 1, "accepted")
	if msg := <-provider.sent; msg.Name != "更正姓名" || msg.To != "second@example.org" || msg.Code != code {
		t.Fatal("queued notice used stale participant data")
	}
	edit("third@example.org")
	changed := f.mail(t)[0]
	if changed.Status != "previous_address" || changed.CanRefresh || *changed.JobID == *first.JobID || len(provider.sent) != 0 {
		t.Fatal("previous delivery applied to new address")
	}
	status(t, f.mailAction("refresh", `{"ids":[1]}`), 400)
	resend := func(id int64) *httptest.ResponseRecorder {
		return f.mailAction("resend", fmt.Sprintf(`{"ids":[1],"jobIds":[%d],"confirmResend":true}`, id))
	}
	status(t, resend(*first.JobID), 400)
	status(t, resend(*changed.JobID), 202)
	f.waitMail(t, 1, "accepted")
	if msg := <-provider.sent; msg.To != "third@example.org" || msg.Code != code {
		t.Fatal("resend ignored the new email or changed the code")
	}
}

func TestMailInterval(t *testing.T) {
	f := setupEvent(t)
	// The organizer can configure the queue before SES credentials are set.
	const path = "events/1/mail/interval"
	set := func(body string) *httptest.ResponseRecorder { return f.admin(path, strings.NewReader(body), "") }
	for _, bad := range []string{`{}`, `{"seconds":0}`, `{"seconds":-1}`, `{"seconds":1.5}`, `{"seconds":3601}`, `{"seconds":"3"}`, `{"seconds":3,"id":2}`} {
		status(t, set(bad), 400)
	}
	const slow = `{"seconds":3600}`
	r := req("POST", "admin/"+path, strings.NewReader(slow))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	status(t, f.admin("events/2/mail/interval", strings.NewReader(slow), ""), 400)
	if !strings.Contains(f.get(t, "events"), `"mailIntervalSeconds":3`) {
		t.Fatal("incorrect default")
	}
	w := set(slow)
	status(t, w, 200)
	if w.Body.String() != `{"mailIntervalSeconds":3600}` || !strings.Contains(f.get(t, "events/1/mail"), `"mailIntervalSeconds":3600`) || !strings.Contains(f.get(t, "audit"), "调整邮件发送间隔") {
		t.Fatal("interval not confirmed or audited")
	}
	create := f.admin("events", strings.NewReader(`{"name":"乙场","startsAt":"2020-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`), "")
	status(t, create, 200)
	var events []model.Event
	if !strings.Contains(create.Body.String(), `"mailIntervalSeconds":3`) || json.Unmarshal([]byte(f.get(t, "events")), &events) != nil || len(events) != 2 || events[0].MailIntervalSeconds != 3 || events[1].MailIntervalSeconds != 3600 {
		t.Fatal("event configuration leaked")
	}
	f.enableMail()
	status(t, f.upload(t, "input.csv", []byte(sheetCSV), "false"), 200)
	f.codes(t, "issue", "1,2")
	status(t, f.mailAction("send", `{"ids":[1,2],"tokenIds":[1,2]}`), 202)
	status(t, f.admin("events/2/participants", strings.NewReader(single), ""), 204)
	status(t, f.admin("events/2/issue", strings.NewReader(`{"ids":[3]}`), ""), 200)
	status(t, f.admin("events/2/mail/send", strings.NewReader(`{"ids":[3],"tokenIds":[3]}`), ""), 202)
	status(t, f.admin("events/2/mail/cancel", strings.NewReader(queueBody(f.progress(t))), ""), 400)
	take := func(want int64) {
		t.Helper()
		got, err := f.store.TakeMail()
		if err != nil || got != want {
			t.Fatalf("selected job %d, wanted %d: %v", got, want, err)
		}
	}
	take(1)
	take(3) // B runs while A's older queued job is cooling down.
	take(0)
	var schedule struct{ LastAttempt int64 }
	expectRows(t, f.db.Table("mail_schedules").Where(map[string]any{"event_id": 1}).Take(&schedule), 1)
	expectRows(t, f.db.Table("mail_schedules").Where(map[string]any{"event_id": 1}).Update("last_attempt", schedule.LastAttempt-5000), 1)
	take(0)
	status(t, set(`{"seconds":1}`), 200)
	take(2)
}

func TestMailProgressSnapshot(t *testing.T) {
	f := setupEvent(t)
	f.enableMail()
	status(t, f.admin("events/1/participants", strings.NewReader(single), ""), 204)
	code := f.codes(t, "issue", "1")[0][1]
	status(t, f.mailAction("send", `{"ids":[1],"tokenIds":[1]}`), 202)
	const path = "admin/events/1/mail/progress?cursor="
	poll := func(cursor string) *httptest.ResponseRecorder {
		r := req("GET", path+cursor, nil)
		r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
		return perform(f.h, r)
	}
	var report model.MailOverview
	update := func(want string) {
		t.Helper()
		w := poll(report.Cursor)
		status(t, w, 200)
		var next model.MailOverview
		if json.Unmarshal(w.Body.Bytes(), &next) != nil || next.Cursor == "" || next.Cursor == report.Cursor ||
			len(next.Rows) != 1 || next.Rows[0].Status != want {
			t.Fatal("missing changed mail snapshot")
		}
		for _, private := range []string{code, "new@example.org", "receipt-id", "pass-a", "id-a"} {
			if strings.Contains(w.Body.String(), private) {
				t.Fatal("private mail data in progress")
			}
		}
		unchanged := poll(next.Cursor)
		status(t, unchanged, 204)
		if unchanged.Body.Len() != 0 {
			t.Fatal("unchanged poll retransmitted rows")
		}
		report = next
	}
	update("queued")
	id, err := f.store.TakeMail()
	if err != nil || id == 0 {
		t.Fatal("missing send")
	}
	update("sending")
	if report.Queue.Sending != 1 || report.Queue.Queued != 0 {
		t.Fatal("queue and list out of sync")
	}
	if err := f.store.Transaction(func(tx *repository.Tx) error {
		return tx.FinishMail(id, model.MailAccepted, "receipt-id", time.Now().UnixMilli())
	}); err != nil {
		t.Fatal(err)
	}
	update("accepted")
	done := report.Queue
	if !report.PendingChecks || done.Processed != 1 || done.Sending != 0 {
		t.Fatal("missing pending receipt after dispatch")
	}
	status(t, f.mailAction("refresh", `{"ids":[1]}`), 202)
	update("accepted") // Only next_check and manual refresh availability changed.
	if report.Rows[0].CanRefresh || !report.PendingChecks {
		t.Fatal("manual check not reflected")
	}
	check, err := f.store.NextMailCheck()
	if err != nil || check.ID != id {
		t.Fatal("read-only poll consumed a receipt")
	}
	if err := f.store.ApplyMailCheck(check, model.MailDelivered, nil); err != nil {
		t.Fatal(err)
	}
	update("delivered")
	if report.PendingChecks || report.Queue != done {
		t.Fatal("receipt changed send progress")
	}
	status(t, f.redeem("0007", code), 200)
	update("delivered")
	if report.Rows[0].Eligible || report.Queue != done {
		t.Fatal("eligibility change not reflected")
	}
}

func TestConcurrentQueueControl(t *testing.T) {
	f := setupEvent(t)
	f.enableMail()
	other := adminSession(t, f.testApp, f.h)
	status(t, f.upload(t, "a.csv", []byte(sheetCSV), "false"), 200)
	f.codes(t, "issue", "1")
	status(t, f.mailAction("send", `{"ids":[1],"tokenIds":[1]}`), 202)
	command := queueBody(f.progress(t))
	done := make(chan int, 2)
	for _, actor := range []*fixture{f, other} {
		go func() { done <- actor.mailAction("pause", command).Code }()
	}
	a, b := <-done, <-done
	if !(a == 204 && b == 400 || a == 400 && b == 204) {
		t.Fatalf("concurrent controls returned %d and %d", a, b)
	}
	status(t, f.admin("events/1/delete", strings.NewReader(`{"ids":[1]}`), ""), 204)
	if q := f.progress(t); q.Paused || q.Queued != 0 || q.Cancelled != 1 {
		t.Fatal("participant deletion left phantom work")
	}
}

func TestMailRotationAndRecovery(t *testing.T) {
	f := setupEvent(t)
	app := f.enableMail()
	status(t, f.upload(t, "a.csv", []byte(sheetCSV), "false"), 200)
	original := f.codes(t, "issue", "1,2")
	const body = `{"ids":[1,2],"tokenIds":[1,2]}`
	status(t, f.mailAction("send", body), 202)
	f.codes(t, "reissue", "1")
	queue := f.progress(t)
	status(t, f.mailAction("send", fmt.Sprintf(`{"ids":[1],"tokenIds":[1],"queueId":%d}`, queue.ID)), 400)
	status(t, f.redeem("00033", original[1][1]), 200)
	status(t, f.mailAction("interval", `{"seconds":3600}`), 200)
	status(t, f.mailAction("send", fmt.Sprintf(`{"ids":[1],"tokenIds":[3],"queueId":%d}`, queue.ID)), 202)
	f.runMail(t, app)
	f.waitMail(t, 1, "accepted") // Obsolete queued jobs must not consume an hour each.
	f.waitMail(t, 2, "cancelled")
	if rowCount(t, f.db.Table("mail_jobs").Where(map[string]any{"status": "cancelled"})) != 2 {
		t.Fatal("stale code dispatched")
	}
	if q := f.progress(t); q.Total != 3 || q.Cancelled != 2 || q.Processed != 1 {
		t.Fatal("stale tasks counted as attempts")
	}
	expectRows(t, f.db.Table("mail_jobs").Where(map[string]any{"status": "cancelled"}).
		Updates(map[string]any{"status": "sending", "updated": 0}), 2)
	if err := f.store.RecoverMail(); err != nil {
		t.Fatal(err)
	}
	if rowCount(t, f.db.Table("mail_jobs").Where(map[string]any{"status": "unknown"})) != 2 {
		t.Fatal("ambiguous dispatch could be retried")
	}
}

func TestMailQueueControls(t *testing.T) {
	f := setupEvent(t)
	f.enableMail()
	status(t, f.upload(t, "a.csv", []byte(sheetCSV), "false"), 200)
	issued := f.codes(t, "issue", "1,2")
	if q := f.progress(t); q != (model.MailQueue{}) {
		t.Fatal("unsent rows included in progress")
	}
	status(t, f.mailAction("send", `{"ids":[1],"tokenIds":[1],"queueId":0}`), 202)
	first := f.progress(t)
	for _, bad := range []string{`{}`, `{"queueId":0}`, `{"queueId":-1}`, `{"queueId":1,"ids":[1]}`} {
		status(t, f.mailAction("pause", bad), 400)
	}
	r := req("POST", "admin/events/1/mail/pause", strings.NewReader(queueBody(first)))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	status(t, f.mailAction("pause", queueBody(first)), 204)
	paused := f.progress(t)
	if !paused.Paused || paused.ID == first.ID {
		t.Fatal("pause not persisted")
	}
	add := fmt.Sprintf(`{"ids":[2],"tokenIds":[2],"queueId":%d}`, paused.ID)
	status(t, f.mailAction("send", add), 202)
	appended := f.progress(t)
	if !appended.Paused || appended.Total != 2 || appended.Queued != 2 || appended.ID == paused.ID {
		t.Fatal("appended mail did not stay paused")
	}
	status(t, f.mailAction("cancel", queueBody(paused)), 400)
	if id, err := f.store.TakeMail(); id != 0 || err != nil {
		t.Fatal("paused queue released a send")
	}
	status(t, f.mailAction("resume", queueBody(appended)), 204)
	active := f.progress(t)
	id, err := f.store.TakeMail()
	if err != nil || id == 0 {
		t.Fatal("resumed queue did not run")
	}
	status(t, f.mailAction("cancel", queueBody(active)), 204)
	if q := f.progress(t); q.Sending != 1 || q.Queued != 0 || q.Cancelled != 1 || q.Paused {
		t.Fatal("cancel affected in-flight job")
	}
	if rows := f.mail(t); rows[0].Status != "sending" || rows[1].Status != "unsent" || rows[1].JobID != nil {
		t.Fatal("first notice not selectable after cancellation")
	}
	status(t, f.mailAction("send", add), 400)
	status(t, f.mailAction("send", `{"ids":[2],"tokenIds":[2]}`), 400)
	err = f.store.Transaction(func(tx *repository.Tx) error {
		return tx.FinishMail(id, model.MailAccepted, "receipt", time.Now().UnixMilli())
	})
	if err != nil {
		t.Fatal(err)
	}
	if q := f.progress(t); q.Processed != 1 || q.Total != 2 || q.Cancelled != 1 {
		t.Fatal("completed queue miscounted")
	}
	resend := func(id int64) string { return fmt.Sprintf(`{"ids":[1],"jobIds":[%d],"confirmResend":true}`, id) }
	status(t, f.mailAction("resend", resend(id)), 202)
	pending := f.progress(t)
	if pending.Total != 1 || pending.Queued != 1 {
		t.Fatal("history leaked into new round")
	}
	status(t, f.mailAction("pause", queueBody(pending)), 204)
	status(t, f.mailAction("cancel", queueBody(f.progress(t))), 204)
	restored := f.mail(t)[0]
	if restored.Status != "accepted" || !restored.CanRefresh || *restored.JobID == id {
		t.Fatal("prior receipt lost or stale resend still permitted")
	}
	status(t, f.mailAction("resend", resend(id)), 400)
	status(t, f.mailAction("resend", resend(*restored.JobID)), 202)
	status(t, f.redeem("00032", issued[0][1]), 200)
	if id, err := f.store.TakeMail(); err != nil || id != 0 {
		t.Fatal("selected ineligible resend")
	}
	if row := f.mail(t)[0]; row.Status != "accepted" || !row.CanRefresh {
		t.Fatal("expiry of resend discarded earlier receipt")
	}
	after := f.progress(t)
	status(t, f.mailAction("refresh", `{"ids":[1]}`), 202)
	if q := f.progress(t); q != after || q.Cancelled != 1 || q.Processed != 0 {
		t.Fatal("receipt check counted as a send")
	}
	status(t, f.mailAction("send", fmt.Sprintf(`{"ids":[2],"tokenIds":[2],"queueId":%d}`, after.ID)), 202)
	if q := f.progress(t); q.Total != 1 || q.Queued != 1 || q.Paused {
		t.Fatal("cancelled first notice cannot restart")
	}
	audit := f.get(t, "audit")
	for _, label := range []string{"暂停邮件发送", "继续邮件发送", "取消邮件发送"} {
		if !strings.Contains(audit, label) {
			t.Fatal("missing control audit")
		}
	}
}
