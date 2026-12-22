package router

import (
	"acm/internal/model"
	"acm/internal/service"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAllAdminRoutesRequireSession(t *testing.T) {
	a := newTestApp(t)
	h := New(a.cfg, service.New(a.store, a.operator))
	var protected int
	for _, route := range h.Routes() {
		if !strings.HasPrefix(route.Path, "/api/") || route.Path == "/api/claim" || route.Path == "/api/admin/login" {
			continue
		}
		path := strings.TrimPrefix(route.Path, "/api/")
		path = strings.NewReplacer(":id", "1", ":op", "delete").Replace(path)
		r := req(route.Method, path, strings.NewReader("{}"))
		if strings.HasSuffix(path, "/import") {
			r.Header.Set("Content-Type", "multipart/form-data; boundary=test")
		}
		if w := perform(h, r); w.Code != 401 {
			t.Fatalf("%s %s failed to require login (%d)", route.Method, path, w.Code)
		}
		protected++
	}
	if protected == 0 {
		t.Fatal("no protected routes")
	}
}

func TestAuditDateFilter(t *testing.T) {
	f := setupEvent(t)
	expectRows(t, f.db.Table("audit_logs").Where(map[string]any{"id": 1}).Update("created", 1000), 1)
	logs := make([]map[string]any, 204)
	for i := range logs {
		logs[i] = map[string]any{"action": "test", "target": "target", "result": "ok", "created": (i + 2) * 1000}
	}
	expectRows(t, f.db.Table("audit_logs").Create(&logs), int64(len(logs)))
	status(t, perform(f.h, req("GET", "admin/audit?from=1000&to=3000", nil)), 401)
	for _, tc := range []struct {
		query       string
		count       int
		first, last int64
	}{
		{"", 200, 205, 6},
		{"?from=1000&to=3000", 2, 2, 1},
		{"?to=4000", 3, 3, 1},
		{"?from=204000", 2, 205, 204},
		{"?from=205001", 0, 0, 0},
		{"?to=0", 0, 0, 0},
		{"?to=204000", 200, 203, 4},
	} {
		var rows []model.Audit
		raw := f.get(t, "audit"+tc.query)
		if err := json.Unmarshal([]byte(raw), &rows); err != nil || rows == nil || len(rows) != tc.count {
			t.Fatalf("%s returned %d rows, expected %d", tc.query, len(rows), tc.count)
		}
		if tc.count > 0 && (rows[0].ID != tc.first || rows[tc.count-1].ID != tc.last) {
			t.Fatalf("%s returned the wrong boundary records", tc.query)
		}
	}
	for _, query := range []string{"from=", "to", "from=1&from=1", "to=2&to=3", "from=20&to=20", "from=20&to=10", "from=1.5", "to=invalid", "to=9223372036854775808", "from=%ZZ"} {
		r := req("GET", "admin/audit?"+query, nil)
		r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
		status(t, perform(f.h, r), 400)
	}
}

func TestDeleteAudits(t *testing.T) {
	f := setupEvent(t)
	// First log records the creation, next two are reserved for deletion.
	for range 2 {
		f.store.Failure("test", "sensitive target")
	}
	const path = "audit/delete"
	remove := func(ids string) *httptest.ResponseRecorder {
		return f.admin(path, strings.NewReader(`{"ids":[`+ids+`]}`), "")
	}
	before := f.get(t, "audit")
	r := req("POST", "admin/"+path, strings.NewReader(`{"ids":[1]}`))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	for _, ids := range []string{"", "0", "-1", "2,2", "2,999", "3,4", strings.Repeat("1,", 200) + "2"} {
		status(t, remove(ids), 400)
	}
	if f.get(t, "audit") != before {
		t.Fatal("failed deletion changed the log")
	}
	status(t, remove("2,3"), 204)
	var rows []model.Audit
	if json.Unmarshal([]byte(f.get(t, "audit")), &rows) != nil || len(rows) != 2 || rows[0].ID != 4 || rows[0].Action != "删除日志" || rows[0].Target != "2 条" || rows[1].ID != 1 {
		t.Fatal("deleted wrong rows or missing summary")
	}
	status(t, remove("3"), 400)
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- remove("4").Code }()
	}
	if a, b := <-results, <-results; !(a == 204 && b == 400 || a == 400 && b == 204) {
		t.Fatalf("concurrent deletion results %d %d", a, b)
	}
	if json.Unmarshal([]byte(f.get(t, "audit")), &rows) != nil || len(rows) != 2 || rows[0].ID != 5 || rows[0].Target != "1 条" {
		t.Fatal("stale ID reused")
	}
	var session struct{ Created, Seen int64 }
	expectRows(t, f.sessionRow().Take(&session), 1)
	expiring := &paused{Reader: strings.NewReader(`{"ids":[1]}`), onRead: func() {
		f.setSessionTimes(t, session.Created-(7*24*time.Hour).Milliseconds(), session.Seen)
	}}
	status(t, f.admin(path, expiring, ""), 401)
	f.setSessionTimes(t, session.Created, session.Seen)
	body := &paused{Reader: strings.NewReader(`{"ids":[1]}`), onRead: func() { status(t, f.admin("logout", nil, ""), 204) }}
	status(t, f.admin(path, body, ""), 401)
	if rowCount(t, f.db.Table("audit_logs").Where(map[string]any{"id": 1})) != 1 {
		t.Fatal("logged-out user deleted a record")
	}
}
