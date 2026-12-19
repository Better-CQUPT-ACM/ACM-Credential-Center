package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func checkRejectedClaim(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	status(t, w, 400)
	if w.Body.String() != `{"error":"无法领取，请检查学号和兑换码或联系组委会"}` {
		t.Fatal("invalid claim returned unexpected data")
	}
}

func TestClaimRequiresExactStudentID(t *testing.T) {
	f := setupEvent(t)
	data := strings.Replace(sheetCSV, "00032", "00Ab32", 1)
	status(t, f.upload(t, "input.csv", []byte(data), "false"), 200)
	codes := f.codes(t, "issue", "1,2")
	first, second := codes[0][1], codes[1][1]
	for _, body := range []string{`{"code":"` + first + `"}`, `{"studentId":"00Ab32"}`, `{"studentId":33,"code":"` + second + `"}`} {
		checkRejectedClaim(t, perform(f.h, req("POST", "claim", strings.NewReader(body))))
	}
	for _, wrong := range []string{"", "Ab32", "00ab32", "00Ab32 ", " 00Ab32", "00033"} {
		checkRejectedClaim(t, f.redeem(wrong, first))
	}
	checkRejectedClaim(t, f.redeem("00Ab32", second))
	checkRejectedClaim(t, f.redeem("33", second))
	if again := f.codes(t, "export", "1,2"); again[0][1] != first || again[1][1] != second {
		t.Fatal("mistyped ID consumed or changed code")
	}
	status(t, f.redeem("00Ab32", first), 200)
	checkRejectedClaim(t, f.redeem("00Ab32", first))
	status(t, f.redeem("00033", second), 200)
}

func TestClaimBoundToCodeEvent(t *testing.T) {
	f := setupEvent(t)
	status(t, f.admin("events/1/participants", strings.NewReader(single), ""), 204)
	status(t, f.admin("events", strings.NewReader(`{"name":"秋季决赛","eventGroup":" 001234567 ","startsAt":"2020-01-01T00:00:00Z","endsAt":"2080-01-01T00:00:00Z"}`), ""), 200)
	const other = `{"name":"参赛人乙","studentId":"0007","username":"second-login","password":"second-pass","examRoom":"北楼-003","email":"second@example.org"}`
	status(t, f.admin("events/2/participants", strings.NewReader(other), ""), 204)
	first := f.codes(t, "issue", "1")[0][1]
	second := exportedCodes(t, f.admin("events/2/issue", strings.NewReader(`{"ids":[2]}`), ""))[0][1]
	checkClaim(t, f.redeem("0007", second), "second-login", "second-pass", "参赛人乙", "秋季决赛", "北楼-003", "001234567")
	if _, err := f.db.Exec("UPDATE events SET starts=0,ends=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{first, second} {
		checkRejectedClaim(t, f.redeem("0007", code))
	}
	audit := f.get(t, "audit")
	for _, marker := range []string{"参赛人乙", "秋季决赛", "北楼-003", "001234567", "second-login", "second-pass", "second@example.org", second} {
		if strings.Contains(audit, marker) {
			t.Fatal("claim data leaked into an audit record")
		}
	}
}

func TestCodeRateLimitIndependentOfStudentID(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "input.csv", []byte(sheetCSV), "false"), 200)
	codes := f.codes(t, "issue", "1,2")
	for i := range 30 {
		status(t, f.redeem(fmt.Sprintf("invalid-%d", i), codes[0][1]), 400)
	}
	status(t, f.redeem("00032", codes[0][1]), 429)
	status(t, f.redeem("00033", codes[1][1]), 200)
	if f.codes(t, "export", "1")[0][1] != codes[0][1] {
		t.Fatal("failed checks consumed the code")
	}
}

func TestStudentIDValidationAndUniqueness(t *testing.T) {
	f := setupEvent(t)
	for _, csv := range []string{
		"email,username,password\na@example.org,a,b\n",
		"姓名,邮箱,账户,密码\n甲,a@example.org,a,b\n",
		strings.Replace(sheetCSV, "00032", "", 1),
		strings.Replace(sheetCSV, "00032", "00033", 1),
	} {
		for _, preview := range []string{"true", "false"} {
			status(t, f.upload(t, "bad.csv", []byte(csv), preview), 400)
		}
	}
	for _, id := range []string{"", " 007", "007 ", "00 7", "00\u200b7", strings.Repeat("A", 65)} {
		status(t, f.admin("events/1/participants", strings.NewReader(strings.Replace(single, "0007", id, 1)), ""), 400)
	}
	if f.get(t, "events/1/participants") != "[]" {
		t.Fatal("invalid rows were persisted")
	}
	status(t, f.upload(t, "input.csv", []byte(sheetCSV), "false"), 200)
	for _, preview := range []string{"true", "false"} {
		status(t, f.upload(t, "dup.csv", []byte("姓名,学号,邮箱,账户,密码\n丙,00032,c@example.org,C,Q\n"), preview), 400)
	}
	status(t, f.admin("events/1/participants", strings.NewReader(strings.Replace(single, "0007", "00032", 1)), ""), 400)
	// Rolled-back imports may have consumed identity values.
	if _, err := f.db.Exec("UPDATE participants SET student_id='00032' WHERE student_id='00033'"); err == nil {
		t.Fatal("missing unique database constraint")
	}
}

func TestFillLegacyStudentID(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "input.csv", []byte(sheetCSV), "false"), 200)
	old := f.codes(t, "issue", "1")[0][1]
	if _, err := f.db.Exec("UPDATE participants SET student_id=''"); err != nil {
		t.Fatal(err)
	}
	status(t, f.redeem("", old), 400)
	status(t, f.redeem("00032", old), 400)
	for _, op := range []string{"export", "reissue"} {
		status(t, f.admin("events/1/"+op, strings.NewReader(`{"ids":[1]}`), ""), 400)
	}
	status(t, f.admin("events/1/issue", strings.NewReader(`{"ids":[2]}`), ""), 400)
	const path = "events/1/student-id"
	const first = `{"id":1,"studentId":"legacy-001"}`
	r := req("POST", "admin/"+path, strings.NewReader(first))
	r.AddCookie(&http.Cookie{Name: "session", Value: f.session})
	status(t, perform(f.h, r), 403)
	status(t, f.admin("events/2/student-id", strings.NewReader(first), ""), 400)
	status(t, f.admin(path, strings.NewReader(first), ""), 204)
	status(t, f.admin(path, strings.NewReader(`{"id":1,"studentId":"other"}`), ""), 400)
	status(t, f.admin(path, strings.NewReader(`{"id":2,"studentId":"legacy-001"}`), ""), 400)
	if got := f.codes(t, "export", "1")[0][1]; got != old {
		t.Fatal("backfill rotated the code")
	}
	// Pre-export installations only have a digest. It remains redeemable.
	if _, err := f.db.Exec("UPDATE claim_tokens SET sealed_code=NULL WHERE person_id=1"); err != nil {
		t.Fatal(err)
	}
	status(t, f.admin("events/1/export", strings.NewReader(`{"ids":[1]}`), ""), 400)
	status(t, f.redeem("legacy-001", old), 200)
	status(t, f.redeem("legacy-001", old), 400)
	if _, err := f.db.Exec("UPDATE participants SET student_id='' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	status(t, f.admin(path, strings.NewReader(first), ""), 400)
	if audit := f.get(t, "audit"); strings.Count(audit, "补录学号") != 1 || strings.Contains(audit, "legacy-001") {
		t.Fatal("backfill audit is missing, duplicated or leaks the student ID")
	}
}
