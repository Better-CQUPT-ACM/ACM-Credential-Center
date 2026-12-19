package router

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReExport(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "in.csv", []byte(sheetCSV), "false"), 200)
	first := f.codes(t, "issue", "1,2")
	repeated := f.codes(t, "export", "1,2")
	for i := range first {
		if first[i][1] != repeated[i][1] || first[i][0] != repeated[i][0] {
			t.Fatal("export replaced a code")
		}
	}
	export := func(ids string) *httptest.ResponseRecorder {
		return f.admin("events/1/export", strings.NewReader(`{"ids":[`+ids+`]}`), "")
	}
	exec := func(query string, args ...any) {
		if _, err := f.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	var sealed []byte
	if err := f.db.QueryRow("SELECT sealed_code FROM claim_tokens WHERE person_id=2").Scan(&sealed); err != nil || len(sealed) == 0 || bytes.Contains(sealed, []byte(first[1][1])) {
		t.Fatal("code was not encrypted")
	}
	exec("UPDATE claim_tokens SET sealed_code=(SELECT sealed_code FROM claim_tokens WHERE person_id=1) WHERE person_id=2")
	damaged := export("1,2")
	status(t, damaged, 500)
	if strings.Contains(damaged.Body.String(), first[0][1]) {
		t.Fatal("partial export")
	}
	exec("UPDATE claim_tokens SET sealed_code=NULL WHERE person_id=2")
	old := export("2")
	status(t, old, 400)
	if !strings.Contains(old.Body.String(), "换码") {
		t.Fatal("missing legacy explanation")
	}
	status(t, f.redeem("00033", first[1][1]), 200)
	status(t, export("1,2"), 400)
	exec("UPDATE events SET ends=$1 WHERE id=1", time.Now().UnixMilli()-1000)
	status(t, export("1"), 400)
	exec("UPDATE events SET ends=$1 WHERE id=1", time.Now().UnixMilli()+3600000)
	status(t, f.admin("events/1/revoke", strings.NewReader(`{"ids":[1]}`), ""), 204)
	status(t, export("1"), 400)
	f.codes(t, "issue", "1")
	newCode := f.codes(t, "reissue", "1")[0][1]
	if f.codes(t, "export", "1")[0][1] != newCode {
		t.Fatal("incorrect reissue export")
	}
	status(t, f.redeem("00032", newCode), 200)
	status(t, export("1"), 400)
	var n int
	if f.db.QueryRow("SELECT count(*) FROM claim_tokens WHERE sealed_code IS NOT NULL").Scan(&n) != nil || n != 0 {
		t.Fatal("stale ciphertext retained")
	}
	output := f.get(t, "events/1/participants") + f.get(t, "audit")
	if strings.Contains(output, newCode) || strings.Contains(output, "sealed_code") {
		t.Fatal("code leaked outside export")
	}
}

func TestDeleteEvent(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "in.csv", []byte(sheetCSV), "false"), 200)
	other := f.codes(t, "issue", "1")[0][1]
	const create = `{"name":"新赛事","startsAt":"2020-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`
	for _, name := range []string{`新\n赛事`, `新赛事\r`, `新\t赛事`, `新\u200b赛事`, `新\u2028赛事`} {
		status(t, f.admin("events", strings.NewReader(strings.Replace(create, "新赛事", name, 1)), ""), 400)
	}
	status(t, f.admin("events", strings.NewReader(create), ""), 200)
	status(t, f.admin("events/2/participants", strings.NewReader(single), ""), 204)
	issued := f.admin("events/2/issue", strings.NewReader(`{"ids":[3]}`), "")
	rows := exportedCodes(t, issued)
	status(t, f.admin("events/1/export", strings.NewReader(`{"ids":[1,3]}`), ""), 400)
	remove := func(body string) *httptest.ResponseRecorder {
		return f.admin("events/2/delete-event", strings.NewReader(body), "")
	}
	for _, bad := range []string{`{}`, `{"name":"春季赛"}`, `{"name":"新赛事 "}`, `{"ids":[2]}`} {
		status(t, remove(bad), 400)
	}
	r := req("POST", "admin/events/2/delete-event", strings.NewReader(`{"name":"新赛事"}`))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	if f.get(t, "events/2/participants") == "[]" {
		t.Fatal("incorrect confirmation caused deletion")
	}
	status(t, remove(`{"name":"新赛事"}`), 204)
	status(t, f.redeem("0007", rows[0][1]), 400)
	status(t, f.redeem("00032", other), 200)
	status(t, f.admin("events", strings.NewReader(create), ""), 200)
	status(t, remove(`{"name":"新赛事"}`), 400)
	if !strings.Contains(f.get(t, "events"), `"id":3`) {
		t.Fatal("event ID reused")
	}
	if audit := f.get(t, "audit"); !strings.Contains(audit, "删除赛事") || strings.Contains(audit, "new@example.org") {
		t.Fatal("missing or unsafe deletion audit")
	}
}
