package router

import (
	"acm/internal/model"
	"acm/internal/repository"
	"acm/internal/secure"
	"acm/internal/testdb"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (f *fixture) get(t *testing.T, path string) string {
	t.Helper()
	r := req("GET", "admin/"+path, nil)
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	w := perform(f.h, r)
	status(t, w, 200)
	return w.Body.String()
}

func TestRosterImports(t *testing.T) {
	f := setupEvent(t)
	for _, optional := range []string{"", ",类别", ",考场号", ",类别,学院", ",学院,考场号", ",类别,学院,考场号"} {
		data := "姓名,学号,邮箱,账号,密码" + optional + "\n甲,00032,a@example.org,acct-secret,pwd-secret" + strings.Repeat(",", strings.Count(optional, ",")) + "\n"
		status(t, f.upload(t, "a.csv", []byte(data), "true"), 200)
	}
	csv := []byte("\ufeff姓名,学号,邮箱,账户,密码,类别,学院,考场号\n甲,00032,a@example.org,acct-secret,pwd-secret,乙,学院A,0010\n")
	preview := f.upload(t, "a.csv", csv, "true")
	status(t, preview, 200)
	if f.get(t, "events/1/participants") != "[]" {
		t.Fatal("preview wrote records")
	}
	status(t, f.upload(t, "a.csv", csv, "false"), 200)
	var headers strings.Builder
	for i, name := range []string{"姓名", "学号", "邮箱", "比赛账号", "密码", "类别", "学院", "考场号"} {
		fmt.Fprintf(&headers, `<c r="%c1" t="str"><v>%s</v></c>`, 'A'+i, name)
	}
	sheet := `<worksheet><sheetData><row r="1">` + headers.String() + `</row><row r="2">
 <c r="A2" t="str"><v>乙</v></c><c r="B2" t="str"><v>0088</v></c><c r="C2" t="str"><v>b@example.org</v></c>
 <c r="D2" t="str"><v>acct-secret-B</v></c><c r="E2" t="str"><v>pwd-secret-B</v></c><c r="F2" s="3"/><c r="H2" t="str"><v>005</v></c>
 </row><row r="3"><c r="A3" t="str"><v>丙</v></c><c r="B3"><v>999</v></c><c r="C3" t="str"><v>c@example.org</v></c>
 <c r="D3" t="str"><v>acct-secret-C</v></c><c r="E3" t="str"><v>pwd-secret-C</v></c><c r="G3" t="str"><v>学院B</v></c>
 </row></sheetData></worksheet>`
	file := xlsx(t, map[string]string{"xl/worksheets/sheet1.xml": sheet})
	xpreview := f.upload(t, "b.xlsx", file, "true")
	status(t, xpreview, 200)
	status(t, f.upload(t, "b.xlsx", file, "false"), 200)
	list := f.get(t, "events/1/participants")
	var rows []model.Participant
	if json.Unmarshal([]byte(list), &rows) != nil || len(rows) != 3 || rows[0].StudentID != "00032" || rows[0].ExamRoom != "0010" || rows[1].StudentID != "0088" || rows[1].ExamRoom != "005" || rows[1].College != "" || rows[2].StudentID != "999" || rows[2].College != "学院B" || rows[2].ExamRoom != "" {
		t.Fatal("lost participant fields")
	}
	issued := f.codes(t, "issue", "1,2")
	all := preview.Body.String() + xpreview.Body.String() + list + f.get(t, "audit") + fmt.Sprint(issued)
	for _, marker := range []string{"acct-secret", "pwd-secret", "username", "password", "sealed", "account_tag"} {
		if strings.Contains(all, marker) {
			t.Fatalf("exposed %s", marker)
		}
	}
	checkClaim(t, f.redeem("0088", issued[1][1]), "acct-secret-B", "pwd-secret-B", "乙", "春季赛", "005", "")
	if stats := f.get(t, "events"); !strings.Contains(stats, `"total":3`) || !strings.Contains(stats, `"claimed":1`) {
		t.Fatal("bad counts")
	}
}

const single = `{"name":"甲","studentId":"0007","username":"id-a","password":"pass-a","email":"new@example.org"}`

func TestAddDelete(t *testing.T) {
	f := setupEvent(t)
	const add = "events/1/participants"
	status(t, f.admin(add, strings.NewReader(single), ""), 204)
	status(t, f.admin(add, strings.NewReader(single), ""), 400)
	status(t, f.admin("events", strings.NewReader(`{"name":"其他","startsAt":"2020-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`), ""), 200)
	status(t, f.admin("events/2/participants", strings.NewReader(single), ""), 204)
	code := f.codes(t, "issue", "1")[0][1]
	remove := func(ids string) *httptest.ResponseRecorder {
		return f.admin("events/1/delete", strings.NewReader(`{"ids":[`+ids+`]}`), "")
	}
	status(t, remove("1,2"), 400)
	status(t, f.redeem("0007", code), 200)
	status(t, remove("1"), 204)
	status(t, f.admin(add, strings.NewReader(single), ""), 204)
	status(t, remove("1"), 400)
	code = f.codes(t, "issue", "3")[0][1]
	ch := make(chan int, 1)
	go func() { ch <- f.redeem("0007", code).Code }()
	status(t, remove("3"), 204)
	if got := <-ch; got != 200 && got != 400 {
		t.Fatalf("unexpected outcome %d", got)
	}
	status(t, f.redeem("0007", code), 400)
	status(t, f.admin(add, strings.NewReader(single), ""), 204)
	status(t, remove("3"), 400)
	if list := f.get(t, add); !strings.Contains(list, `"id":4`) {
		t.Fatal("participant ID reused")
	}
}

func TestPostgresRestart(t *testing.T) {
	dsn, db := testdb.New(t)
	key := filepath.Join(t.TempDir(), "master.key")
	store, err := repository.Open(dsn, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Login(secure.RandomBytes()); err != nil {
		t.Fatal(err)
	}
	store.Close()
	// Simulate a pre-upgrade database with an existing event.
	if _, err := db.Exec(`ALTER TABLE events DROP COLUMN event_group;
		INSERT INTO events(name,starts,ends) VALUES('legacy',0,1)`); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "absent")
	if _, err := repository.Open(dsn, missing); err == nil {
		t.Fatal("replaced missing key")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("new key written on existing installation")
	}
	wrong := filepath.Join(t.TempDir(), "wrong.key")
	if err := os.WriteFile(wrong, secure.RandomBytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Open(dsn, wrong); err == nil {
		t.Fatal("accepted wrong key")
	}
	store, err = repository.Open(dsn, key)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	events, err := store.Events()
	if err != nil || len(events) != 1 || events[0].Name != "legacy" || events[0].EventGroup != "" {
		t.Fatal("legacy event did not upgrade with an empty group")
	}
	var ok bool
	if err := db.QueryRow("SELECT NOT EXISTS(SELECT FROM sessions) AND EXISTS(SELECT FROM audit_logs)").Scan(&ok); err != nil || !ok {
		t.Fatal("sessions survived restart or audit missing")
	}
}

func TestGinBoundary(t *testing.T) {
	f := setupEvent(t)
	for _, media := range []string{"application/bson", "application/xml", "text/plain"} {
		status(t, f.admin("events/1/participants", strings.NewReader(single), media), 400)
	}
	for _, raw := range []string{single + "{}", strings.TrimSuffix(single, "}") + `,"admin":true}`} {
		status(t, f.admin("events/1/participants", strings.NewReader(raw), ""), 400)
	}
	status(t, perform(f.h, req("POST", "admin/events/1/participants", strings.NewReader(single))), 401)
	status(t, perform(f.h, req("POST", "admin/events/1/participants/", strings.NewReader(single))), 404)
	if f.get(t, "events/1/participants") != "[]" {
		t.Fatal("invalid request wrote participants")
	}
}
