package router

import (
	"acm/internal/model"
	"acm/internal/service"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func (f *fixture) recordNotices() (*service.Service, <-chan model.Notification) {
	provider := &mailRecorder{sent: make(chan model.Notification, 8)}
	app := service.New(f.store, f.operator).WithMailer(provider)
	f.h = New(f.cfg, app)
	return app, provider.sent
}

func (f *fixture) noticeReport(t *testing.T, kind string) model.MailOverview {
	t.Helper()
	var report model.MailOverview
	raw := f.get(t, "events/1/mail?kind="+kind)
	if json.Unmarshal([]byte(raw), &report) != nil || report.Kind != kind {
		t.Fatalf("invalid %s report", kind)
	}
	for _, row := range report.Rows {
		if row.EntryID == nil || *row.EntryID <= 0 || row.TokenID != nil || row.Detail == "" {
			t.Fatalf("invalid %s entry for participant %d", kind, row.ID)
		}
	}
	return report
}

func (f *fixture) addNotices(t *testing.T, kind, body string, count int) model.MailOverview {
	t.Helper()
	w := f.mailAction("add?kind="+kind, body)
	status(t, w, 200)
	var result struct{ Count int }
	report := f.noticeReport(t, kind)
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Count != count || len(report.Rows) != count {
		t.Fatalf("unexpected %s list size", kind)
	}
	for _, row := range report.Rows {
		if row.Status != "unsent" || row.JobID != nil || row.SentDetail != "" {
			t.Fatal("saving the list created a delivery")
		}
	}
	return report
}

func noticeBatch(report model.MailOverview, ids ...int64) string {
	versions := make(map[int64]int64, len(report.Rows))
	for _, row := range report.Rows {
		versions[row.ID] = *row.EntryID
	}
	entries := make([]int64, len(ids))
	for i, id := range ids {
		entries[i] = versions[id]
	}
	body, _ := json.Marshal(map[string]any{"queueId": report.Queue.ID, "ids": ids, "entryIds": entries})
	return string(body)
}

func (f *fixture) notice(t *testing.T, kind string, pid int64, want string) model.MailStatus {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		report := f.noticeReport(t, kind)
		for _, row := range report.Rows {
			if row.ID == pid && row.Status == want {
				if !report.Enabled || !row.Eligible || row.JobID == nil {
					t.Fatalf("invalid %s delivery for participant %d", kind, pid)
				}
				return row
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing %s state %s for participant %d", kind, want, pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestPromotionAndAwardDelivery(t *testing.T) {
	f := setupEvent(t)
	app, sent := f.recordNotices()
	status(t, f.upload(t, "list.csv", []byte(sheetCSV), "false"), 200)
	status(t, f.mailAction("interval", `{"seconds":1}`), 200)
	// Leave a stale claim job alongside notices for a claimant and a participant without a code.
	code := f.codes(t, "issue", "1")[0][1]
	status(t, f.mailAction("send", `{"ids":[1],"tokenIds":[1]}`), 202)
	status(t, f.redeem("00032", code), 200)
	f.setWindow(t, 0, 1)
	promotion := f.addNotices(t, model.MailPromotion, `{"ids":[2,1],"nextEventName":" 春季决赛 "}`, 2)
	status(t, f.mailAction("send?kind=promotion", noticeBatch(promotion, 2, 1)), 202)
	award := f.addNotices(t, model.MailAward, `{"ids":[2,1],"awards":["银奖"," 金奖 "]}`, 2)
	status(t, f.mailAction("send?kind=award", noticeBatch(award, 2, 1)), 202)
	if q := f.progress(t); q.Queued != 5 {
		t.Fatalf("unexpected shared queue: %+v", q)
	}
	f.runMail(t, app)
	for _, kind := range []string{model.MailPromotion, model.MailAward} {
		first := f.notice(t, kind, 1, model.MailAccepted)
		second := f.notice(t, kind, 2, model.MailUnknown)
		if !first.CanRefresh || second.CanRefresh {
			t.Fatalf("incorrect %s receipt eligibility", kind)
		}
	}
	if q := f.progress(t); q.Processed != 4 || q.Cancelled != 1 || len(sent) != 4 {
		t.Fatalf("stale claim affected participant notices: %+v", q)
	}
	want := map[string]string{
		"promotion/a@example.org": "甲/春季决赛", "promotion/b@example.org": "乙/春季决赛",
		"award/a@example.org": "甲/金奖", "award/b@example.org": "乙/银奖",
	}
	for range 4 {
		m := <-sent
		key := m.Kind + "/" + m.To
		if want[key] != m.Name+"/"+m.Detail || m.Event != "春季赛" || m.Code != "" {
			t.Fatalf("wrong notice sent for %s", key)
		}
		delete(want, key)
	}
	status(t, f.mailAction("refresh?kind=award", `{"ids":[1]}`), 202)
	if f.notice(t, model.MailAward, 1, model.MailDelivered).Detail != "金奖" ||
		f.notice(t, model.MailPromotion, 1, model.MailAccepted).Detail != "春季决赛" {
		t.Fatal("receipts mixed notice kinds")
	}
	progress := f.get(t, "events/1/mail/progress?cursor=&kind=award")
	if !strings.Contains(progress, "银奖") || strings.Contains(progress, "春季决赛") || strings.Contains(progress, code) {
		t.Fatal("incorrect award progress snapshot")
	}
	if audit := f.get(t, "audit"); strings.Contains(audit, "金奖") || strings.Contains(audit, "春季决赛") {
		t.Fatal("notice details leaked into audit")
	}
}

func TestRemoveNoticesAfterDelivery(t *testing.T) {
	f := setupEvent(t)
	app, sent := f.recordNotices()
	status(t, f.upload(t, "list.csv", []byte(sheetCSV), "false"), 200)
	f.codes(t, "issue", "1")
	promotion := f.addNotices(t, model.MailPromotion, `{"ids":[1,2],"nextEventName":"复赛"}`, 2)
	first, second := *promotion.Rows[0].EntryID, *promotion.Rows[1].EntryID
	f.copyPeople(t, fmt.Sprintf(`{"ids":[1],"kind":"promotion","entryIds":[%d],"newEvent":%s}`, first, newFinal), 1, 0)
	before, copied := f.get(t, "events/1/participants"), f.get(t, "events/2/participants")
	status(t, f.mailAction("send?kind=promotion", noticeBatch(promotion, 1)), 202)
	award := f.addNotices(t, model.MailAward, `{"ids":[1],"awards":["一等奖"]}`, 1)
	status(t, f.mailAction("interval", `{"seconds":1}`), 200)
	status(t, f.mailAction("send?kind=award", noticeBatch(award, 1)), 202)

	remove := fmt.Sprintf(`{"ids":[2,1],"entryIds":[%d,%d]}`, second, first)
	status(t, f.mailAction("remove?kind=promotion", remove), 400)
	if len(f.noticeReport(t, model.MailPromotion).Rows) != 2 {
		t.Fatal("a mixed batch partially removed an unsent notice")
	}
	f.runMail(t, app)
	prior := f.notice(t, model.MailPromotion, 1, model.MailAccepted)
	f.notice(t, model.MailAward, 1, model.MailAccepted)
	status(t, f.mailAction("refresh?kind=award", `{"ids":[1]}`), 202)
	f.notice(t, model.MailAward, 1, model.MailDelivered)
	queue := f.progress(t)
	status(t, f.mailAction("remove?kind=award", fmt.Sprintf(`{"ids":[1],"entryIds":[%d]}`, *award.Rows[0].EntryID)), 200)
	if len(f.noticeReport(t, model.MailAward).Rows) != 0 || len(f.noticeReport(t, model.MailPromotion).Rows) != 2 {
		t.Fatal("removing a delivered award changed the wrong list")
	}
	status(t, f.mailAction("remove?kind=promotion", remove), 200)
	status(t, f.mailAction("refresh?kind=promotion", `{"ids":[1]}`), 400)
	if len(f.noticeReport(t, model.MailPromotion).Rows) != 0 || f.progress(t) != queue ||
		f.get(t, "events/1/participants") != before || f.get(t, "events/2/participants") != copied ||
		rowCount(t, f.db.Table("mail_jobs")) != 2 || rowCount(t, f.db.Table("claim_tokens")) != 1 {
		t.Fatal("removing notices changed participants, copies, codes, or delivery history")
	}
	if audit := f.get(t, "audit"); !strings.Contains(audit, "移出晋级名单") || !strings.Contains(audit, "移出获奖名单") {
		t.Fatal("missing removal audit")
	}

	status(t, f.mailAction("add?kind=promotion", `{"ids":[1],"nextEventName":"决赛"}`), 200)
	current := f.notice(t, model.MailPromotion, 1, model.MailAccepted)
	if *current.EntryID == first || *current.JobID != *prior.JobID || current.SentDetail != "复赛" || current.Detail != "决赛" {
		t.Fatal("re-adding a notice lost the receipt or reused the entry version")
	}
	status(t, f.mailAction("remove?kind=promotion", fmt.Sprintf(`{"ids":[1],"entryIds":[%d]}`, first)), 400)
	status(t, f.mailAction("send?kind=promotion", noticeBatch(f.noticeReport(t, model.MailPromotion), 1)), 400)
	if len(sent) != 2 || f.progress(t) != queue {
		t.Fatal("re-adding a notice triggered a duplicate send")
	}
	resend := fmt.Sprintf(`{"ids":[1],"entryIds":[%d],"jobIds":[%d],"confirmResend":true}`, *current.EntryID, *current.JobID)
	status(t, f.mailAction("resend?kind=promotion", resend), 202)
}

func TestNoticeListsWithoutMail(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "list.csv", []byte(sheetCSV), "false"), 200)
	const add = `{"ids":[1],"nextEventName":"复赛"}`
	status(t, perform(f.h, req("POST", "admin/events/1/mail/add?kind=promotion", strings.NewReader(add))), 401)
	promotion := f.addNotices(t, model.MailPromotion, add, 1)
	award := f.addNotices(t, model.MailAward, `{"ids":[1],"awards":["优秀奖"]}`, 1)
	if promotion.Enabled || award.Enabled || promotion.Rows[0].Detail != "复赛" || award.Rows[0].Detail != "优秀奖" {
		t.Fatal("independent notice lists require no SES configuration")
	}
	status(t, f.mailAction("send?kind=promotion", noticeBatch(promotion, 1)), 400)
	old := *promotion.Rows[0].EntryID
	edit := fmt.Sprintf(`{"ids":[1],"entryIds":[%d],"nextEventName":"决赛"}`, old)
	status(t, f.mailAction("edit?kind=promotion", edit), 200)
	status(t, f.mailAction("edit?kind=promotion", edit), 400)
	current := f.noticeReport(t, model.MailPromotion)
	if len(current.Rows) != 1 || *current.Rows[0].EntryID == old || current.Rows[0].Detail != "决赛" {
		t.Fatal("editing the promotion did not replace its version")
	}
	remove := func(id int64) string { return fmt.Sprintf(`{"ids":[1],"entryIds":[%d]}`, id) }
	status(t, f.mailAction("remove?kind=promotion", remove(old)), 400)
	status(t, f.mailAction("remove?kind=award", remove(*current.Rows[0].EntryID)), 400)
	status(t, f.mailAction("remove?kind=promotion", remove(*current.Rows[0].EntryID)), 200)
	if len(f.noticeReport(t, model.MailPromotion).Rows) != 0 || f.progress(t).Total != 0 {
		t.Fatal("list maintenance left entries or queued a message")
	}
	f.enableMail()
	status(t, f.mailAction("send?kind=promotion", noticeBatch(current, 1)), 400)
	remaining := f.noticeReport(t, model.MailAward)
	if len(remaining.Rows) != 1 || *remaining.Rows[0].EntryID != *award.Rows[0].EntryID {
		t.Fatal("promotion removal affected the award list")
	}
	status(t, f.mailAction("send?kind=award", noticeBatch(remaining, 1)), 202)
}

func TestPromotionAndAwardValidation(t *testing.T) {
	f := setupEvent(t)
	f.enableMail()
	status(t, f.upload(t, "list.csv", []byte(sheetCSV), "false"), 200)
	status(t, f.admin("events", strings.NewReader(`{"name":"别场","startsAt":"2020-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`), ""), 200)
	status(t, f.admin("events/2/participants", strings.NewReader(single), ""), 204)
	for _, bad := range []struct{ kind, body string }{
		{"other", `{"ids":[1],"nextEventName":"决赛"}`},
		{"promotion", `{"ids":[1],"nextEventName":" "}`},
		{"promotion", `{"ids":[1],"nextEventName":"决\n赛"}`},
		{"promotion", `{"ids":[1],"nextEventName":"决赛","awards":["一等奖"]}`},
		{"promotion", `{"ids":[1,3],"nextEventName":"决赛"}`},
		{"award", `{"ids":[1,3],"awards":["金奖","银奖"]}`},
		{"award", `{"ids":[1,1],"awards":["金奖","银奖"]}`},
		{"award", `{"ids":[1,2],"awards":["金奖"]}`},
		{"award", `{"ids":[1,2],"awards":["金奖"," "]}`},
		{"award", `{"ids":[1],"awards":["` + strings.Repeat("奖", 129) + `"]}`},
		{"award", `{"ids":[1],"awards":["银奖"],"tokenIds":[1]}`},
		{"award", `{"ids":[1],"awards":["银奖"],"email":"other@example.org"}`},
	} {
		status(t, f.mailAction("add?kind="+bad.kind, bad.body), 400)
	}
	if f.progress(t).Total != 0 || len(f.noticeReport(t, model.MailAward).Rows)+len(f.noticeReport(t, model.MailPromotion).Rows) != 0 {
		t.Fatal("invalid batch added or queued notices")
	}
	promotion := f.addNotices(t, model.MailPromotion, `{"ids":[2],"nextEventName":"决赛"}`, 1)
	award := f.addNotices(t, model.MailAward, `{"ids":[1],"awards":["金奖"]}`, 1)
	status(t, f.mailAction("add?kind=award", `{"ids":[2,1],"awards":["铜奖","银奖"]}`), 400)
	status(t, f.mailAction("send?kind=award", noticeBatch(promotion, 2)), 400)
	status(t, f.mailAction("send?kind=award", `{"ids":[1],"awards":["银奖"]}`), 400)
	first := *award.Rows[0].EntryID
	status(t, f.mailAction("send?kind=award", fmt.Sprintf(`{"ids":[1],"entryIds":[%d],"awards":["银奖"]}`, first)), 400)
	status(t, f.mailAction("add?kind=award", `{"ids":[2],"awards":["铜奖"]}`), 200)
	status(t, f.mailAction("send?kind=award", fmt.Sprintf(`{"ids":[2],"entryIds":[%d]}`, first)), 400)
	status(t, f.mailAction("send?kind=award", noticeBatch(f.noticeReport(t, model.MailAward), 1)), 202)
	status(t, f.mailAction("send?kind=promotion", noticeBatch(promotion, 2)), 400)
	queued := f.noticeReport(t, model.MailAward)
	status(t, f.mailAction("send?kind=award", noticeBatch(queued, 2, 1)), 400)
	if queued.Queue.Queued != 1 || len(queued.Rows) != 2 || f.notice(t, model.MailAward, 1, model.MailQueued).Detail != "金奖" {
		t.Fatal("duplicate partially committed or overwrote the original award")
	}
	status(t, f.admin("events/1/delete", strings.NewReader(`{"ids":[1]}`), ""), 204)
	remaining := f.noticeReport(t, model.MailAward)
	if remaining.Queue.Cancelled != 1 || remaining.Queue.Queued != 0 || len(remaining.Rows) != 1 ||
		remaining.Rows[0].ID != 2 || remaining.Rows[0].Status != "unsent" {
		t.Fatal("deleting a participant affected another award or left a pending job")
	}
}

func TestAwardCorrectionAndRecipient(t *testing.T) {
	f := setupEvent(t)
	app, sent := f.recordNotices()
	status(t, f.admin("events/1/participants", strings.NewReader(`{"name":"甲","studentId":"0007","email":"original@example.org"}`), ""), 204)
	status(t, f.mailAction("interval", `{"seconds":3600}`), 200)
	award := f.addNotices(t, model.MailAward, `{"ids":[1],"awards":["二等奖"]}`, 1)
	status(t, f.mailAction("send?kind=award", noticeBatch(award, 1)), 202)
	correction := fmt.Sprintf(`{"ids":[1],"entryIds":[%d],"awards":["一等奖"]}`, *award.Rows[0].EntryID)
	status(t, f.mailAction("edit?kind=award", correction), 400)
	status(t, f.mailAction("remove?kind=award", fmt.Sprintf(`{"ids":[1],"entryIds":[%d]}`, *award.Rows[0].EntryID)), 400)
	edit := func(email string) {
		t.Helper()
		status(t, f.admin("events/1/participants/edit", strings.NewReader(fmt.Sprintf(`{"id":1,"email":%q}`, email)), ""), 204)
	}
	edit("a@example.org")
	f.runMail(t, app)
	first := f.notice(t, model.MailAward, 1, model.MailAccepted)
	if msg := <-sent; msg.To != "a@example.org" || msg.Detail != "二等奖" {
		t.Fatal("queued award used stale participant data")
	}
	resend := func(row model.MailStatus) string {
		return fmt.Sprintf(`{"ids":[1],"entryIds":[%d],"jobIds":[%d],"confirmResend":true}`, *row.EntryID, *row.JobID)
	}
	status(t, f.mailAction("resend?kind=promotion", resend(first)), 400)
	status(t, f.mailAction("edit?kind=award", correction), 200)
	corrected := f.notice(t, model.MailAward, 1, model.MailAccepted)
	if *corrected.EntryID == *first.EntryID || corrected.Detail != "一等奖" || corrected.SentDetail != "二等奖" {
		t.Fatal("editing a sent award lost the original delivery detail")
	}
	status(t, f.mailAction("resend?kind=award", resend(first)), 400)
	status(t, f.mailAction("resend?kind=award", resend(corrected)), 202)
	status(t, f.mailAction("cancel", queueBody(f.progress(t))), 204)
	restored := f.notice(t, model.MailAward, 1, model.MailAccepted)
	if restored.Detail != "一等奖" || restored.SentDetail != "二等奖" || !restored.CanRefresh || *restored.JobID == *corrected.JobID {
		t.Fatal("cancellation did not preserve the edited award and prior receipt")
	}
	edit("final@example.org")
	changed := f.notice(t, model.MailAward, 1, "previous_address")
	if changed.CanRefresh || changed.Detail != restored.Detail {
		t.Fatal("old address receipt applied to a new recipient")
	}
	status(t, f.mailAction("resend?kind=award", resend(restored)), 400)
	status(t, f.mailAction("resend?kind=award", resend(changed)), 202)
	status(t, f.mailAction("interval", `{"seconds":1}`), 200)
	delivered := f.notice(t, model.MailAward, 1, model.MailAccepted)
	if delivered.Detail != "一等奖" || delivered.SentDetail != "" || len(sent) != 1 {
		t.Fatal("award correction did not replace the previous receipt exactly once")
	}
	if msg := <-sent; msg.To != "final@example.org" || msg.Detail != "一等奖" {
		t.Fatal("award correction reached the wrong recipient or used old content")
	}
}

func TestMailOnlyDispatchesConfiguredKinds(t *testing.T) {
	f := setupEvent(t)
	f.enableMail()
	status(t, f.admin("events/1/participants", strings.NewReader(single), ""), 204)
	award := f.addNotices(t, model.MailAward, `{"ids":[1],"awards":["一等奖"]}`, 1)
	status(t, f.mailAction("send?kind=award", noticeBatch(award, 1)), 202)
	promotion := f.addNotices(t, model.MailPromotion, `{"ids":[1],"nextEventName":"决赛"}`, 1)
	status(t, f.mailAction("send?kind=promotion", noticeBatch(promotion, 1)), 202)
	// Simulate restarting with only the promotion template configured.
	if id, err := f.store.TakeMail(model.MailClaim); err != nil || id != 0 {
		t.Fatal("unconfigured notices should remain queued")
	}
	id, err := f.store.TakeMail(model.MailPromotion)
	if err != nil || id != *f.notice(t, model.MailPromotion, 1, model.MailSending).JobID {
		t.Fatal("an unconfigured template blocked delivery of a configured one")
	}
	status(t, f.mailAction("remove?kind=promotion", fmt.Sprintf(`{"ids":[1],"entryIds":[%d]}`, *promotion.Rows[0].EntryID)), 400)
	if f.notice(t, model.MailAward, 1, model.MailQueued).Detail != "一等奖" {
		t.Fatal("skipping an unavailable template lost the queued award")
	}
}
