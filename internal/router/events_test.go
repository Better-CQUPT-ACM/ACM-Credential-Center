package router

import (
	"acm/internal/secure"
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"gorm.io/gorm/clause"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fixture struct {
	*testApp
	h             http.Handler
	session, csrf string
}

func setupEvent(t *testing.T) *fixture {
	t.Helper()
	a := newTestApp(t)
	f := &fixture{a, a.routes(), secure.Token(), secure.Token()}
	now := time.Now().UnixMilli()
	expectRows(t, a.db.Table("sessions").Create(map[string]any{
		"digest": a.operator.SessionID(f.session), "csrf": f.csrf, "created": now, "seen": now,
	}), 1)
	status(t, f.admin("events", strings.NewReader(`{"name":"春季赛","startsAt":"2020-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`), ""), 200)
	return f
}

func (f *fixture) setWindow(t *testing.T, starts, ends int64) {
	t.Helper()
	expectRows(t, f.db.Table("events").Where(map[string]any{"id": 1}).Updates(map[string]any{"starts": starts, "ends": ends}), 1)
}

// Copy the first participant's ciphertext onto the second, keeping the original for verification or repair.
func (f *fixture) substituteCiphertext(t *testing.T, table, column string) []byte {
	t.Helper()
	var sealed [][]byte
	expectRows(t, f.db.Table(table).Where(map[string]any{"person_id": []int{1, 2}}).
		Order(clause.OrderByColumn{Column: clause.Column{Name: "person_id"}}).Pluck(column, &sealed), 2)
	expectRows(t, f.db.Table(table).Where(map[string]any{"person_id": 2}).Update(column, sealed[0]), 1)
	return sealed[1]
}

func (f *fixture) admin(path string, body io.Reader, media string) *httptest.ResponseRecorder {
	r := req("POST", "admin/"+path, body)
	if media != "" {
		r.Header.Set("Content-Type", media)
	}
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	r.Header.Set("X-CSRF-Token", f.csrf)
	return perform(f.h, r)
}

func (f *fixture) upload(t *testing.T, name string, data []byte, preview string, overwrite ...string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	part, err := m.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(data)
	m.WriteField("preview", preview)
	for _, value := range overwrite {
		m.WriteField("overwrite", value)
	}
	m.Close()
	return f.admin("events/1/import", &body, m.FormDataContentType())
}

const sheetCSV = "姓名,学号,邮箱,账户,密码\n甲,00032,a@example.org,00123, A1b \n乙,00033,b@example.org,00987,BBb2\n"

func (f *fixture) codes(t *testing.T, op, ids string) [][]string {
	t.Helper()
	w := f.admin("events/1/"+op, strings.NewReader(`{"ids":[`+ids+`]}`), "")
	return exportedCodes(t, w)
}

func exportedCodes(t *testing.T, w *httptest.ResponseRecorder) [][]string {
	t.Helper()
	status(t, w, 200)
	rows, err := csv.NewReader(w.Body).ReadAll()
	if err != nil || len(rows) < 2 || strings.Join(rows[0], ",") != "email,code" {
		t.Fatal("unexpected export")
	}
	return rows[1:]
}
func (f *fixture) redeem(studentID, code string) *httptest.ResponseRecorder {
	return perform(f.h, req("POST", "claim", strings.NewReader(fmt.Sprintf(`{"studentId":%q,"code":%q}`, studentID, code))))
}

func checkClaim(t *testing.T, w *httptest.ResponseRecorder, username, password, name, event, room, group string) {
	t.Helper()
	status(t, w, 200)
	want := map[string]string{"username": username, "password": password, "name": name, "eventName": event, "room": room}
	if group != "" {
		want["eventGroup"] = group
	}
	var got map[string]string
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || !maps.Equal(got, want) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("incorrect, excessive or cacheable claim data")
	}
}

func TestOptionalEventGroup(t *testing.T) {
	f := setupEvent(t)
	create := func(group string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"name":"测试赛","eventGroup":%q,"startsAt":"2020-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`, group)
		return f.admin("events", strings.NewReader(body), "")
	}
	for _, group := range []string{"123\n456", "123\u200b456", strings.Repeat("群", 257)} {
		status(t, create(group), 400)
	}
	status(t, create("   "), 200)
	if strings.Contains(f.get(t, "events"), "eventGroup") {
		t.Fatal("blank group returned in event list")
	}
	status(t, create(" https://example.org/join?group=007 "), 200)
	if !strings.Contains(f.get(t, "events"), `"eventGroup":"https://example.org/join?group=007"`) {
		t.Fatal("event group missing from event list")
	}
}

func TestEditEventGroupAfterIssue(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "roster.csv", []byte(sheetCSV), "false"), 200)
	codes := f.codes(t, "issue", "1,2")
	const path = "events/1/group"
	set := func(body string) *httptest.ResponseRecorder {
		return f.admin(path, strings.NewReader(body), "")
	}
	const fill = `{"eventGroup":" 001234567 "}`
	status(t, perform(f.h, req("POST", "admin/"+path, strings.NewReader(fill))), 401)
	r := req("POST", "admin/"+path, strings.NewReader(fill))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	status(t, f.admin("events/2/group", strings.NewReader(fill), ""), 400)
	w := set(fill)
	status(t, w, 200)
	if w.Body.String() != `{"eventGroup":"001234567"}` {
		t.Fatal("group number not normalized")
	}
	for _, bad := range []string{`{}`, `{"eventGroup":null}`, `{"eventGroup":123}`, `{"eventGroup":"","id":2}`,
		`{"eventGroup":"a\nb"}`, `{"eventGroup":"` + strings.Repeat("群", 257) + `"}`} {
		status(t, set(bad), 400)
	}
	if !strings.Contains(f.get(t, "events"), `"eventGroup":"001234567"`) {
		t.Fatal("invalid edit changed the stored group")
	}
	const link = "https://example.org/join/007"
	status(t, set(`{"eventGroup":"`+link+`"}`), 200)
	checkClaim(t, f.redeem("00032", codes[0][1]), "00123", " A1b ", "甲", "春季赛", "", link)
	status(t, set(`{"eventGroup":""}`), 200)
	checkRejectedClaim(t, f.redeem("00032", codes[0][1]))
	checkClaim(t, f.redeem("00033", codes[1][1]), "00987", "BBb2", "乙", "春季赛", "", "")
	if strings.Contains(f.get(t, "events"), "eventGroup") {
		t.Fatal("cleared group still present")
	}
	audit := f.get(t, "audit")
	if strings.Count(audit, "修改赛事群") != 3 || strings.Contains(audit, link) || strings.Contains(audit, "001234567") {
		t.Fatal("incorrect group audit records")
	}
}

func TestEditEventWindowAndName(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "roster.csv", []byte(sheetCSV), "false"), 200)
	codes := f.codes(t, "issue", "1,2")
	const path = "events/1/edit"
	edit := func(body string) *httptest.ResponseRecorder {
		return f.admin(path, strings.NewReader(body), "")
	}
	const rename = `{"name":" 春季决赛 "}`
	status(t, perform(f.h, req("POST", "admin/"+path, strings.NewReader(rename))), 401)
	r := req("POST", "admin/"+path, strings.NewReader(rename))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	status(t, f.admin("events/2/edit", strings.NewReader(rename), ""), 400)

	status(t, edit(`{"eventGroup":"007","startsAt":"2079-02-01T08:30:45.123+08:00"}`), 200)
	checkRejectedClaim(t, f.redeem("00032", codes[0][1]))
	status(t, edit(rename), 200)
	before := f.get(t, "events")
	if !strings.Contains(before, `"startsAt":"2079-02-01T00:30:45.123Z"`) || !strings.Contains(before, `"name":"春季决赛"`) {
		t.Fatal("rename lost the stored start time or was not persisted")
	}
	for _, bad := range []string{
		`{}`, `{"id":2}`, `{"name":" "}`, `{"name":"a\nb"}`, `{"name":"` + strings.Repeat("名", 101) + `"}`,
		`{"startsAt":"invalid"}`, `{"startsAt":"2080-01-01T00:00:00Z"}`,
		`{"name":"不应保存","eventGroup":"","endsAt":"2079-01-01T00:00:00Z"}`,
	} {
		status(t, edit(bad), 400)
	}
	if f.get(t, "events") != before {
		t.Fatal("invalid edit changed the event")
	}
	status(t, edit(`{"startsAt":"2020-01-01T00:00:00Z","endsAt":"2021-01-01T00:00:00Z"}`), 200)
	checkRejectedClaim(t, f.redeem("00032", codes[0][1]))
	if strings.Count(f.get(t, "events/1/participants"), `"status":"expired"`) != 2 {
		t.Fatal("roster did not reflect the earlier deadline")
	}
	status(t, edit(`{"endsAt":"2080-02-01T00:00:00Z"}`), 200)
	checkClaim(t, f.redeem("00032", codes[0][1]), "00123", " A1b ", "甲", "春季决赛", "", "007")
	status(t, edit(`{"name":"新决赛","eventGroup":""}`), 200)
	checkRejectedClaim(t, f.redeem("00032", codes[0][1]))
	checkClaim(t, f.redeem("00033", codes[1][1]), "00987", "BBb2", "乙", "新决赛", "", "")
	status(t, f.admin("events/1/delete-event", strings.NewReader(`{"name":"春季赛"}`), ""), 400)
	if audit := f.get(t, "audit"); !strings.Contains(audit, "修改赛事") || strings.Contains(audit, "春季决赛") {
		t.Fatal("missing or unsafe event edit audit")
	}
}

func TestAtomicClaim(t *testing.T) {
	f := setupEvent(t)
	data := []byte(sheetCSV)
	status(t, f.upload(t, "input.csv", data, "true"), 200)
	status(t, f.upload(t, "input.csv", data, "false"), 200)
	status(t, f.upload(t, "input.csv", data, "false"), 400)
	rows := f.codes(t, "issue", "1,2")
	if rows[0][1] == rows[1][1] || rows[0][0] != "a@example.org" {
		t.Fatal("duplicate or misplaced code")
	}
	status(t, f.admin("events/1/reissue", strings.NewReader(`{"ids":[1,999]}`), ""), 400)
	results := make(chan *httptest.ResponseRecorder, 20)
	for range 20 {
		go func() { results <- f.redeem("00032", rows[0][1]) }()
	}
	count := 0
	for range 20 {
		w := <-results
		if w.Code == 200 {
			count++
			checkClaim(t, w, "00123", " A1b ", "甲", "春季赛", "", "")
		} else {
			status(t, w, 400)
		}
	}
	if count != 1 {
		t.Fatalf("%d successes", count)
	}
	status(t, f.redeem("00032", rows[0][1]), 400)
	status(t, f.admin("events/1/reissue", strings.NewReader(`{"ids":[1]}`), ""), 400)
	second := f.codes(t, "reissue", "2")[0][1]
	status(t, f.redeem("00033", rows[1][1]), 400)
	sealed := f.substituteCiphertext(t, "credentials", "sealed")
	failed := f.redeem("00033", second)
	status(t, failed, 500)
	if failed.Body.String() != `{"error":"服务暂不可用，请稍后重试"}` {
		t.Fatal("failed decryption exposed claim data")
	}
	expectRows(t, f.db.Table("credentials").Where(map[string]any{"person_id": 2}).Update("sealed", sealed), 1)
	checkClaim(t, f.redeem("00033", second), "00987", "BBb2", "乙", "春季赛", "", "")
}

type paused struct {
	io.Reader
	once   sync.Once
	onRead func()
}

func (p *paused) Read(b []byte) (int, error) { p.once.Do(p.onRead); return p.Reader.Read(b) }

func TestClaimRacesReissue(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "race.csv", []byte(sheetCSV), "false"), 200)
	old := f.codes(t, "issue", "1")[0][1]
	// Synchronize in the Gin handlers after authentication, just before
	// each operation reads its JSON body and starts its transaction.
	ready, start := make(chan struct{}, 2), make(chan struct{})
	gate := func(text string) io.Reader {
		return &paused{Reader: strings.NewReader(text), onRead: func() { ready <- struct{}{}; <-start }}
	}
	claims, swaps := make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)
	go func() {
		claims <- perform(f.h, req("POST", "claim", gate(fmt.Sprintf(`{"studentId":"00032","code":%q}`, old))))
	}()
	go func() { swaps <- f.admin("events/1/reissue", gate(`{"ids":[1]}`), "") }()
	for range 2 {
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			close(start)
			t.Fatal("requests failed to reach the barrier")
		}
	}
	close(start)
	claim, swap := <-claims, <-swaps
	status(t, f.redeem("00032", old), 400)
	if swap.Code == 200 {
		status(t, claim, 400)
		fresh := exportedCodes(t, swap)[0][1]
		for range 2 {
			if fresh == old || f.codes(t, "export", "1")[0][1] != fresh {
				t.Fatal("reissue or re-export changed the wrong code")
			}
		}
		status(t, f.redeem("00032", fresh), 200)
		status(t, f.redeem("00032", fresh), 400)
	} else {
		status(t, claim, 200)
		status(t, swap, 400)
	}
	status(t, f.admin("events/1/reissue", strings.NewReader(`{"ids":[1]}`), ""), 400)
}

func TestSessionLogoutDuringRequest(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "input.csv", []byte(sheetCSV), "false"), 200)
	r := req("POST", "admin/events/1/issue", strings.NewReader(`{"ids":[1]}`))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	body := &paused{Reader: strings.NewReader(`{"ids":[1]}`), onRead: func() {
		status(t, f.admin("logout", nil, ""), 204)
	}}
	status(t, f.admin("events/1/issue", body, ""), 401)
	if rowCount(t, f.db.Table("claim_tokens")) != 0 {
		t.Fatal("revoked session issued codes")
	}
}

func workbook(t *testing.T, account string) []byte {
	t.Helper()
	parts := map[string]string{
		"xl/sharedStrings.xml": `<sst><si><t>邮箱</t></si><si><t>账户</t></si><si><t>密码</t></si><si><t>00123</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>
            <row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="str"><v>姓名</v></c><c r="E1" t="str"><v>学号</v></c></row>
            <row r="2"><c r="A2" t="inlineStr"><is><t>a@example.org</t></is></c>` + account + `<c r="C2" t="inlineStr"><is><t xml:space="preserve"> A1b </t></is></c><c r="D2" t="str"><v>甲</v></c><c r="E2" t="str"><v>00032</v></c></row></sheetData></worksheet>`,
	}
	return xlsx(t, parts)
}
func xlsx(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, xml := range parts {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, xml)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImportValidation(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "roster.csv", []byte("\ufeff\"姓名\",学号,邮箱,账户,密码\n甲,00032,a@example.org,00123, A1b \n"), "true"), 200)
	status(t, f.upload(t, "roster.csv", []byte("姓名,学号,邮箱,账户,密码\n甲,00032,\ufeff+bad@example.org,00123,pw\n"), "false"), 400)
	for _, cell := range []string{`<c r="B2"><v>123</v></c>`, `<c r="B2" t="s"><f>1+1</f><v>3</v></c>`, `<c r="C2" t="s"><v>3</v></c>`} {
		status(t, f.upload(t, "roster.xlsx", workbook(t, cell), "false"), 400)
	}
	status(t, f.upload(t, "roster.csv", []byte(sheetCSV+"丙,00034,+bad@example.org,D,C\n"), "false"), 400)
	status(t, f.upload(t, "roster.xlsx", workbook(t, `<c r="B2" t="s"><v>3</v></c>`), "false"), 200)
	var person struct{ ID int64 }
	expectRows(t, f.db.Table("participants").Where(map[string]any{"student_id": "00032"}).Take(&person), 1)
	code := f.codes(t, "issue", fmt.Sprint(person.ID))[0][1]
	checkClaim(t, f.redeem("00032", code), "00123", " A1b ", "甲", "春季赛", "", "")
}
