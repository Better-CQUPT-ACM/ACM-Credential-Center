package router

import (
	"acm/internal/model"
	"acm/internal/service"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	if _, err := f.db.Exec(`UPDATE audit_logs SET created=1000;
		WITH RECURSIVE seq(n) AS (SELECT 2 UNION ALL SELECT n+1 FROM seq WHERE n<205)
		INSERT INTO audit_logs(action,target,result,created)
		SELECT 'test','target','ok',n*1000 FROM seq`); err != nil {
		t.Fatal(err)
	}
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
	if _, err := f.db.Exec("UPDATE sessions SET created=created-900001"); err != nil {
		t.Fatal(err)
	}
	status(t, remove("1"), 401)
	if _, err := f.db.Exec("UPDATE sessions SET created=seen"); err != nil {
		t.Fatal(err)
	}
	body := &paused{Reader: strings.NewReader(`{"ids":[1]}`), onRead: func() { status(t, f.admin("logout", nil, ""), 204) }}
	status(t, f.admin(path, body, ""), 401)
	var count int
	if err := f.db.QueryRow("SELECT count(*) FROM audit_logs WHERE id=1").Scan(&count); err != nil || count != 1 {
		t.Fatal("logged-out user deleted a record")
	}
}
