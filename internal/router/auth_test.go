package router

import (
	"acm/internal/config"
	"acm/internal/repository"
	"acm/internal/secure"
	"acm/internal/service"
	"acm/internal/testdb"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testPassword = "fixture only. 1234"

type testApp struct {
	db       *gorm.DB
	store    *repository.Store
	operator *secure.Operator
	cfg      *config.Config
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	dsn, db := testdb.New(t)
	origin, _ := url.Parse(config.LocalOrigin)
	cfg := &config.Config{Origin: origin, DatabaseURL: dsn, KeyFile: filepath.Join(t.TempDir(), "master.key")}
	store, err := repository.Open(cfg.DatabaseURL, cfg.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	a := &testApp{db, store, secure.ParseOperator("test", secure.EncodePassword([]byte(testPassword))), cfg}
	t.Cleanup(func() { a.store.Close() })
	return a
}

func expectRows(t *testing.T, result *gorm.DB, want int64) {
	t.Helper()
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	if result.RowsAffected != want {
		t.Fatalf("got %d rows, want %d", result.RowsAffected, want)
	}
}

func rowCount(t *testing.T, query *gorm.DB) int64 {
	t.Helper()
	var count int64
	if err := query.Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func (f *fixture) sessionRow() *gorm.DB {
	return f.db.Table("sessions").Where(clause.Eq{Column: "digest", Value: f.operator.SessionID(f.session)})
}

func (f *fixture) setSessionTimes(t *testing.T, created, seen int64) {
	t.Helper()
	expectRows(t, f.sessionRow().Updates(map[string]any{"created": created, "seen": seen}), 1)
}

func (a *testApp) routes() http.Handler {
	return New(a.cfg, service.New(a.store, a.operator))
}

func req(method, path string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, config.LocalOrigin+"/api/"+path, body)
	r.RemoteAddr = "127.0.0.1:9001"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", config.LocalOrigin)
	return r
}
func perform(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func status(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
	}
}

const validLogin = `{"username":"test","password":"` + testPassword + `"}`
const wrongLogin = `{"username":"test","password":"wrong"}`

func loginAt(h http.Handler, body string, ip int) *httptest.ResponseRecorder {
	r := req("POST", "admin/login", strings.NewReader(body))
	r.RemoteAddr = fmt.Sprintf("127.0.0.%d:8000", ip)
	return perform(h, r)
}

func adminSession(t *testing.T, a *testApp, h http.Handler) *fixture {
	t.Helper()
	w := loginAt(h, validLogin, 1)
	status(t, w, 204)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "session" || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].MaxAge != 7*24*60*60 || cookies[0].Value == "" {
		t.Fatal("missing protected session")
	}
	r := req("GET", "admin/session", nil)
	r.AddCookie(cookies[0])
	w = perform(h, r)
	status(t, w, 200)
	var data struct{ CSRF string }
	if json.Unmarshal(w.Body.Bytes(), &data) != nil || data.CSRF == "" {
		t.Fatal("missing CSRF token")
	}
	return &fixture{a, h, cookies[0].Value, data.CSRF}
}

func TestPasswordLogin(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	for _, body := range []string{wrongLogin, strings.Replace(validLogin, `"test"`, `"unknown"`, 1), `{}`, `{"username":"test"}`, validLogin + "{}"} {
		w := loginAt(h, body, 1)
		status(t, w, 401)
		if len(w.Result().Cookies()) != 0 || w.Body.String() != `{"error":"验证失败，请重新输入账号和密码"}` {
			t.Fatal("failed login leaked information")
		}
	}
	first, second := adminSession(t, a, h), adminSession(t, a, h)
	if first.session == second.session || first.csrf == second.csrf {
		t.Fatal("reused session or CSRF token")
	}
	other := *first
	other.csrf = second.csrf
	status(t, other.admin("logout", nil, ""), 403)
	logout := first.admin("logout", nil, "")
	status(t, logout, 204)
	cookies := logout.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "session" || cookies[0].Path != "/" || cookies[0].Value != "" || cookies[0].MaxAge >= 0 {
		t.Fatal("logout did not clear the current cookie")
	}
	status(t, first.admin("logout", nil, ""), 401)
	audit := second.get(t, "audit")
	if !strings.Contains(audit, "管理员登录") || !strings.Contains(audit, "退出登录") || strings.Contains(audit, testPassword) || strings.Contains(audit, second.session) {
		t.Fatal("missing or sensitive audit")
	}
}

func TestFiveIndependentSessions(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	var users [5]*fixture
	for i := range users {
		users[i] = adminSession(t, a, h)
	}
	status(t, loginAt(h, wrongLogin, 1), 401)
	for _, f := range users {
		f.get(t, "session")
	}
	newest := adminSession(t, a, h)
	if rowCount(t, a.db.Table("sessions")) != 5 {
		t.Fatal("sixth login did not keep exactly five sessions")
	}
	status(t, users[0].admin("logout", nil, ""), 401)
	status(t, users[1].admin("logout", nil, ""), 204)
	for _, f := range users[2:] {
		f.get(t, "session")
	}
	newest.get(t, "session")
}

func TestSessionExpiryAndPasswordChange(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	f := adminSession(t, a, h)
	now := time.Now().UnixMilli()
	age := func(created, seen int64) {
		f.setSessionTimes(t, now-created, now-seen)
	}
	read := func(h http.Handler) *httptest.ResponseRecorder {
		r := req("GET", "admin/session", nil)
		r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
		return perform(h, r)
	}
	const day = int64(24 * time.Hour / time.Millisecond)
	age(6*day, 6*day)
	status(t, f.admin("events", strings.NewReader(`{"name":"练习赛","startsAt":"2026-01-01T00:00:00Z","endsAt":"2027-01-01T00:00:00Z"}`), ""), 200)
	w := read(h)
	status(t, w, 200)
	var data struct{ RemainingMs int64 }
	if json.Unmarshal(w.Body.Bytes(), &data) != nil || data.RemainingMs <= 0 || data.RemainingMs > day || len(w.Result().Cookies()) != 0 {
		t.Fatal("session check failed to preserve the original seven-day expiry")
	}
	age(7*day, 0)
	status(t, read(h), 401)
	status(t, f.admin("events", strings.NewReader(`{}`), ""), 401)
	age(0, 0)
	a.operator = secure.ParseOperator("test", secure.EncodePassword([]byte("fresh test password")))
	status(t, read(a.routes()), 401)
}

func TestProgressDoesNotExtendSession(t *testing.T) {
	f := setupEvent(t)
	var initial struct{ Cursor string }
	if json.Unmarshal([]byte(f.get(t, "events/1/mail")), &initial) != nil || initial.Cursor == "" {
		t.Fatal("missing initial mail cursor")
	}
	const path = "admin/events/1/mail/progress"
	query := "?cursor=" + initial.Cursor
	status(t, perform(f.h, req("GET", path+query, nil)), 401)
	poll := func(suffix string) *httptest.ResponseRecorder {
		r := req("GET", path+suffix, nil)
		r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
		return perform(f.h, r)
	}
	last := time.Now().Add(-6 * 24 * time.Hour).UnixMilli()
	f.setSessionTimes(t, last, last)
	status(t, poll(""), 200)
	status(t, poll("?cursor="), 200)
	status(t, poll(query), 204)
	f.get(t, "events/1/mail")
	var session struct{ Created int64 }
	expectRows(t, f.sessionRow().Take(&session), 1)
	if session.Created != last {
		t.Fatal("polling or manual refresh extended the session")
	}
	f.setSessionTimes(t, last-(24*time.Hour).Milliseconds(), last)
	status(t, poll(""), 401)
	status(t, poll(query), 401)
}

func TestAccountCooldown(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	for i := range 4 {
		status(t, loginAt(h, wrongLogin, i+2), 401)
	}
	f := adminSession(t, a, h) // Successful login clears the counter.
	for i := range 4 {
		status(t, loginAt(h, wrongLogin, i+2), 401)
	}
	for _, body := range []string{`{"username":"unknown","password":"wrong"}`, `{"username":"test"}`, "{"} {
		status(t, loginAt(h, body, 7), 401)
	}
	for _, body := range []string{wrongLogin, validLogin, `{"username":"unknown","password":"wrong"}`, "{"} {
		w := loginAt(h, body, 8)
		status(t, w, 429)
		if w.Header().Get("Retry-After") != "" || w.Body.String() != `{"error":"管理员登录已锁定，请稍后再试"}` || len(w.Result().Cookies()) > 0 {
			t.Fatal("login lock leaked timing or issued a session")
		}
	}
	if audit := f.get(t, "audit"); strings.Count(audit, "管理员登录冷却") != 1 {
		t.Fatal("missing or duplicate lock audit")
	}
	status(t, loginAt(a.routes(), validLogin, 1), 204) // No persisted cooldown.
}

func TestConcurrentFailures(t *testing.T) {
	h := newTestApp(t).routes()
	start := make(chan struct{})
	results := make(chan int, 12)
	for i := range 12 {
		go func() { <-start; results <- loginAt(h, wrongLogin, i+1).Code }()
	}
	close(start)
	counts := map[int]int{}
	for range 12 {
		counts[<-results]++
	}
	if counts[401] != 4 || counts[429] != 8 {
		t.Fatalf("unexpected concurrent results %v", counts)
	}
	status(t, loginAt(h, validLogin, 20), 429)
}

func TestNoAuthFallback(t *testing.T) {
	a := newTestApp(t)
	a.operator = nil
	h := a.routes()
	status(t, loginAt(h, validLogin, 1), 401)
	for _, path := range []string{"login/begin", "login/finish", "devices/begin", "devices/finish", "unbind"} {
		status(t, perform(h, req("POST", "admin/"+path, strings.NewReader("{}"))), 404)
	}
	status(t, perform(h, req("GET", "admin/devices", nil)), 404)
	if secure.ParseOperator("test", "$argon2id$v=19$m=999999999,t=3,p=1$A$B") != nil {
		t.Fatal("unsafe parameters")
	}
}

func TestQuotas(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	for i := 0; i < 65; i++ {
		r := req("POST", "admin/login", strings.NewReader("{"))
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.2.1.%d", i))
		w := perform(h, r)
		if i < 8 {
			status(t, w, 401)
		} else {
			status(t, w, 429)
			if w.Header().Get("Retry-After") != "" || w.Body.String() != `{"error":"操作过于频繁，请稍后再试"}` {
				t.Fatal("login throttling exposed a wait duration")
			}
		}
	}
	r := req("POST", "admin/login", strings.NewReader("{"))
	r.RemoteAddr = "127.0.0.2:8000"
	status(t, perform(h, r), 401)
	for i := range 15 {
		status(t, loginAt(h, "{", i+3), 401)
	}
	status(t, loginAt(h, validLogin, 30), 429)
}

func TestTrustedProxy(t *testing.T) {
	const origin = "https://claim.example.org"
	a := newTestApp(t)
	a.cfg.Origin, _ = url.Parse(origin)
	a.cfg.Proxy = netip.MustParseAddr("172.18.0.2")
	h := a.routes()
	request := func() *http.Request {
		r := req("POST", "admin/login", strings.NewReader(fmt.Sprintf(`{"username":"test","password":%q}`, testPassword)))
		r.Host = "claim.example.org"
		r.RemoteAddr = "172.18.0.2:1234"
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Forwarded-For", "192.0.2.211")
		return r
	}
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.RemoteAddr = "172.18.0.3:1234" },
		func(r *http.Request) { r.Header.Add("X-Forwarded-For", "192.0.2.20") },
		func(r *http.Request) { r.Header.Del("X-Forwarded-For") },
		func(r *http.Request) { r.Header.Set("X-Forwarded-For", "192.0.2.211, invalid") },
		func(r *http.Request) { r.Header.Set("Origin", "https://other.invalid") },
		func(r *http.Request) { r.Host = "other.invalid" },
	} {
		r := request()
		change(r)
		status(t, perform(h, r), 403)
	}
	for i := 0; i <= 8; i++ {
		r := request()
		r.Header.Set("X-Real-IP", fmt.Sprintf("172.19.0.%d", i))
		if i > 0 {
			r.Header.Set("X-Forwarded-For", fmt.Sprintf("192.0.2.%d, 192.0.2.211", i))
		}
		w := perform(h, r)
		if i == 8 {
			status(t, w, 429)
			continue
		}
		status(t, w, 204)
		c := w.Result().Cookies()[0]
		if !c.Secure || !c.HttpOnly || c.Name != "__Host-session" || c.Path != "/" || c.Domain != "" {
			t.Fatal("insecure session cookie")
		}
	}
}
