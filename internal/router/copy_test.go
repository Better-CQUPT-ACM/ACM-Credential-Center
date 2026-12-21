package router

import (
	"acm/internal/model"
	"acm/internal/service"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const newFinal = `{"name":"决赛","startsAt":"2079-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`
const copyPath = "events/1/participants/copy"

func (f *fixture) copyPeople(t *testing.T, body string, copied, skipped int) {
	t.Helper()
	w := f.admin(copyPath, strings.NewReader(body), "")
	status(t, w, 200)
	var result service.CopyResult
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.TargetEventID != 2 || result.Copied != copied || result.Skipped != skipped {
		t.Fatalf("unexpected copy result: %+v", result)
	}
}

func TestCopyParticipants(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "list.csv", []byte(sheetCSV), "false"), 200)
	status(t, f.admin("events/1/participants/edit", strings.NewReader(`{"id":1,"category":"个人","college":"甲学院","examRoom":"007"}`), ""), 204)
	code := f.codes(t, "issue", "1")[0][1]
	status(t, f.redeem("00032", code), 200)
	f.setWindow(t, 0, 1)
	promoted := f.addNotices(t, model.MailPromotion, `{"ids":[1],"nextEventName":"决赛"}`, 1)
	awarded := f.addNotices(t, model.MailAward, `{"ids":[1,2],"awards":["金奖","银奖"]}`, 2)
	before := f.get(t, "events/1/participants")
	f.copyPeople(t, fmt.Sprintf(`{"ids":[1],"kind":"promotion","entryIds":[%d],"newEvent":%s}`, *promoted.Rows[0].EntryID, newFinal), 1, 0)
	var rows []model.Participant
	if json.Unmarshal([]byte(f.get(t, "events/2/participants")), &rows) != nil || len(rows) != 1 {
		t.Fatal("did not copy exactly the selected participant")
	}
	want := model.Profile{Name: "甲", StudentID: "00032", Email: "a@example.org", Category: "个人", College: "甲学院", ExamRoom: "007"}
	if rows[0].Profile != want || rows[0].ID == 1 || rows[0].HasAccount || rows[0].HasPassword ||
		rows[0].CredentialVersion != 1 || rows[0].Status != "pending" || rows[0].ClaimedAt != nil {
		t.Fatal("copied the wrong fields or carried over credentials or claim state")
	}
	status(t, f.admin("events/2/participants/edit", strings.NewReader(fmt.Sprintf(`{"id":%d,"name":"已修改"}`, rows[0].ID)), ""), 204)
	f.copyPeople(t, fmt.Sprintf(`{"ids":[1,2],"kind":"award","entryIds":[%d,%d],"targetEventId":2}`, *awarded.Rows[0].EntryID, *awarded.Rows[1].EntryID), 1, 1)
	f.copyPeople(t, `{"ids":[1,2],"targetEventId":2}`, 0, 2)
	if json.Unmarshal([]byte(f.get(t, "events/2/participants")), &rows) != nil || len(rows) != 2 ||
		rows[0].Name != "已修改" || rows[1].StudentID != "00033" || f.get(t, "events/1/participants") != before {
		t.Fatal("copy overwrote an existing participant or changed the source")
	}
	if rowCount(t, f.db.Table("mail_entries")) != 3 || rowCount(t, f.db.Table("claim_tokens")) != 1 || rowCount(t, f.db.Table("mail_jobs")) != 0 {
		t.Fatal("copy changed mail lists, tokens or jobs")
	}
	if audit := f.get(t, "audit"); !strings.Contains(audit, "新建赛事并复制选手") || !strings.Contains(audit, "跳过 2 人") ||
		strings.Contains(audit, "a@example.org") || strings.Contains(audit, code) {
		t.Fatal("incorrect or unsafe copy audit")
	}
}

func TestCopyValidationAndRollback(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "list.csv", []byte(sheetCSV), "false"), 200)
	status(t, f.admin("events", strings.NewReader(newFinal), ""), 200)
	status(t, f.admin("events/2/participants", strings.NewReader(single), ""), 204)
	const body = `{"targetEventId":2,"ids":[1,2]}`
	status(t, perform(f.h, req("POST", "admin/"+copyPath, strings.NewReader(body))), 401)
	r := req("POST", "admin/"+copyPath, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	report := f.addNotices(t, model.MailPromotion, `{"ids":[1],"nextEventName":"决赛"}`, 1)
	entry := *report.Rows[0].EntryID
	status(t, f.mailAction("edit?kind=promotion", fmt.Sprintf(`{"ids":[1],"entryIds":[%d],"nextEventName":"复赛"}`, entry)), 200)
	before := f.get(t, "events/2/participants")
	for _, invalid := range []string{
		`{}`, `{"ids":[1]}`, `{"ids":[],"targetEventId":2}`, `{"ids":[1],"targetEventId":1}`,
		`{"ids":[1],"targetEventId":99}`, `{"ids":[1,3],"targetEventId":2}`, `{"ids":[1,1],"targetEventId":2}`,
		`{"ids":[1],"targetEventId":2,"newEvent":` + newFinal + `}`, `{"ids":[1],"targetEventId":2,"username":"injected"}`,
		`{"ids":[1],"targetEventId":2,"kind":"claim"}`, `{"ids":[1],"targetEventId":2,"kind":"promotion"}`,
		`{"ids":[1],"targetEventId":2,"kind":"award","entryIds":[0]}`,
		fmt.Sprintf(`{"ids":[1],"targetEventId":2,"kind":"promotion","entryIds":[%d]}`, entry),
		`{"ids":[1],"newEvent":{"name":"过期","startsAt":"2020-01-01T00:00:00Z","endsAt":"2021-01-01T00:00:00Z"}}`,
	} {
		status(t, f.admin(copyPath, strings.NewReader(invalid), ""), 400)
	}
	expectRows(t, f.db.Table("participants").Where(map[string]any{"id": 2}).Update("student_id", ""), 1)
	status(t, f.admin(copyPath, strings.NewReader(body), ""), 400)
	status(t, f.admin(copyPath, strings.NewReader(`{"ids":[1,2],"newEvent":`+newFinal+`}`), ""), 400)
	if f.get(t, "events/2/participants") != before || rowCount(t, f.db.Table("events")) != 2 || strings.Contains(f.get(t, "audit"), "复制选手") {
		t.Fatal("failed copy left partial data or audit")
	}
	f.setWindow(t, 0, 1)
	status(t, f.admin("events/2/participants/copy", strings.NewReader(`{"targetEventId":1,"ids":[3]}`), ""), 400)
}
