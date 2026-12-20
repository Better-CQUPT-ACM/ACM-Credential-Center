package router

import (
	"acm/internal/model"
	"acm/internal/repository"
	"acm/internal/secure"
	"bytes"
	"encoding/json"
	"log"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestCredentialLiteralValues(t *testing.T) {
	f := setupEvent(t)
	const data = "姓名,学号,邮箱,账户,密码\nO'Neil,00'17,o'neil@example.org,, It's42! \n乙,0017,b@example.org,keep,pass\n"
	status(t, f.upload(t, "roster.csv", []byte(data), "false"), 200)
	const edit = `{"id":1,"college":"King's College","examRoom":"A'03","email":"o'neil+acm@example.org"}`
	status(t, f.admin("events/1/participants/edit", strings.NewReader(edit), ""), 204)
	const generate = `{"ids":[1],"account":{"mode":"student","suffix":"_ACM'26"}}`
	status(t, f.admin("events/1/credentials/generate", strings.NewReader(generate), ""), 200)
	var rows []model.Participant
	if json.Unmarshal([]byte(f.get(t, "events/1/participants")), &rows) != nil || len(rows) != 2 ||
		rows[0].College != "King's College" || rows[1].College != "" || rows[1].CredentialVersion != 1 {
		t.Fatal("profile edit or generation changed the wrong participant")
	}
	codes := f.codes(t, "issue", "1,2")
	if len(codes) != 2 || codes[0][0] != "o'neil+acm@example.org" || codes[1][0] != "b@example.org" {
		t.Fatal("issued codes did not preserve recipient addresses")
	}
	checkClaim(t, f.redeem("00'17", codes[0][1]), "00'17_ACM'26", " It's42! ", "O'Neil", "春季赛", "A'03", "")
	checkClaim(t, f.redeem("0017", codes[1][1]), "keep", "pass", "乙", "春季赛", "", "")
}

type legacyParticipant struct {
	EventID int64  `gorm:"uniqueIndex:one_email_per_event"`
	Email   string `gorm:"uniqueIndex:one_email_per_event"`
}

func (legacyParticipant) TableName() string { return "participants" }

type legacyCredential struct {
	EventID    int64  `gorm:"uniqueIndex:credentials_event_id_account_tag_key"`
	AccountTag []byte `gorm:"not null;uniqueIndex:credentials_event_id_account_tag_key"`
}

func (legacyCredential) TableName() string { return "credentials" }

func TestLegacyCredentialUpgrade(t *testing.T) {
	f := setupEvent(t)
	status(t, f.upload(t, "roster.csv", []byte(sheetCSV), "false"), 200)
	code := f.codes(t, "issue", "1")[0][1]
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	m := f.db.Migrator()
	if err := m.CreateIndex(&legacyParticipant{}, "one_email_per_event"); err != nil {
		t.Fatal(err)
	}
	if err := m.CreateIndex(&legacyCredential{}, "credentials_event_id_account_tag_key"); err != nil {
		t.Fatal(err)
	}
	if err := m.AlterColumn(&legacyCredential{}, "AccountTag"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"has_password", "revision"} {
		if err := m.DropColumn("credentials", name); err != nil {
			t.Fatal(err)
		}
	}
	store, err := repository.Open(f.cfg.DatabaseURL, f.cfg.KeyFile)
	if err != nil {
		t.Fatal(err)
	}
	f.store = store
	f = adminSession(t, f.testApp, f.routes())
	const path = "events/1/participants"
	var rows []model.Participant
	if json.Unmarshal([]byte(f.get(t, path)), &rows) != nil || len(rows) != 2 || rows[0].Status != "issued" {
		t.Fatal("legacy roster or issued code missing")
	}
	for _, row := range rows {
		if !row.HasAccount || !row.HasPassword || row.CredentialVersion != 1 {
			t.Fatal("legacy credential flags or revision not initialized")
		}
	}
	checkClaim(t, f.redeem("00032", code), "00123", " A1b ", "甲", "春季赛", "", "")
	const extra = "姓名,学号,邮箱,账户,密码\n丙,00034,a@example.org,00123,new\n丁,00035,a@example.org,,\n"
	status(t, f.upload(t, "extra.csv", []byte(extra), "false"), 200)
	status(t, f.admin(path, strings.NewReader(`{"name":"戊","studentId":"00032","email":"other@example.org"}`), ""), 400)
}

func TestCredentialWorkflow(t *testing.T) {
	f := setupEvent(t)
	post := func(op, body string) *httptest.ResponseRecorder {
		return f.admin("events/1/credentials/"+op, strings.NewReader(body), "")
	}
	const data = "姓名,学号,邮箱,账户,密码\n甲, 001　,b@example.org, ,\n乙,002,b@example.org, user ,\n丙,003,b@example.org,, pass \n丁,004,d@example.org, user ,ok\n"
	status(t, f.upload(t, "a.csv", []byte(data), "false"), 200)
	status(t, f.upload(t, "b.csv", []byte("姓名,学号,邮箱\n戊,005,b@example.org\n"), "false"), 200)
	status(t, f.admin("events/1/participants", strings.NewReader(`{"name":"己","studentId":"006","email":"x@example.org"}`), ""), 204)
	status(t, f.admin("events/1/participants/edit", strings.NewReader(`{"id":6,"email":"b@example.org"}`), ""), 204)
	status(t, f.admin("events/1/participants", strings.NewReader(`{"name":"重复","studentId":"001","email":"x@example.org"}`), ""), 400)
	var rows []model.Participant
	list := f.get(t, "events/1/participants")
	if json.Unmarshal([]byte(list), &rows) != nil || len(rows) != 6 || rows[0].StudentID != "001" ||
		rows[0].HasAccount || rows[0].HasPassword || !rows[1].HasAccount || rows[1].HasPassword ||
		rows[2].HasAccount || !rows[2].HasPassword || !rows[3].HasAccount || !rows[3].HasPassword ||
		strings.Contains(list, " pass ") || strings.Contains(list, " user ") {
		t.Fatal("mixed credential flags or exposed login")
	}
	status(t, f.admin("events/1/issue", strings.NewReader(`{"ids":[4,1]}`), ""), 400)
	for _, body := range []string{`{}`, `{"ids":[]}`, `{"ids":[5]}`, `{"all":true,"ids":[1]}`, `{"ids":[4,4]}`, `{"ids":[4,100]}`} {
		status(t, post("export", body), 400)
	}
	for _, body := range []string{`{"ids":[1]}`, `{"ids":[1,1],"password":{"mode":"random"}}`, `{"ids":[1,100],"account":{"mode":"student"}}`} {
		status(t, post("generate", body), 400)
	}
	gen := post("generate", `{"ids":[1,2,3,4],"account":{"mode":"student","suffix":" _acm　"},"password":{"mode":"pattern","blocks":["word","digits"],"separator":"-"}}`)
	status(t, gen, 200)
	if gen.Body.String() != `{"count":3}` {
		t.Fatal("unexpected generation result")
	}
	for _, body := range []string{`{"ids":[1,3]}`, `{"all":true}`} {
		file := post("export", body)
		status(t, file, 200)
		if !strings.HasPrefix(file.Body.String(), "PK") || file.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("bad XLSX response")
		}
	}
	codes := f.codes(t, "issue", "1,2,3,4")
	status(t, post("generate", `{"ids":[1,5],"password":{"mode":"random","overwrite":true}}`), 400)
	var first, second model.ClaimResult
	for i, dest := range []*model.ClaimResult{&first, &second} {
		got := f.redeem(rows[i].StudentID, codes[i][1])
		status(t, got, 200)
		if json.Unmarshal(got.Body.Bytes(), dest) != nil || !regexp.MustCompile("^[A-Z][aeiou][a-z][aeiou]-[0-9]{4}$").MatchString(dest.Password) {
			t.Fatal("invalid pattern")
		}
	}
	if first.Username != "001_acm" || second.Username != " user " {
		t.Fatal("account replaced or suffix not normalized")
	}
	checkClaim(t, f.redeem("003", codes[2][1]), "003_acm", " pass ", "丙", "春季赛", "", "")
	status(t, post("export", `{"ids":[1,2,3]}`), 200)
	status(t, post("generate", `{"ids":[3],"account":{"mode":"random","overwrite":true}}`), 400)
	status(t, f.admin("events/1/revoke", strings.NewReader(`{"ids":[4]}`), ""), 204)
	status(t, post("generate", `{"ids":[4,5,6],"versions":{"4":1,"5":1,"6":1},"account":{"mode":"student","overwrite":true}}`), 200)
	status(t, f.admin("events/1/issue", strings.NewReader(`{"ids":[5]}`), ""), 400)
	status(t, post("generate", `{"ids":[5,6],"password":{"mode":"random"}}`), 200)
	status(t, post("generate", `{"ids":[4,5],"versions":{"4":2,"5":2},"password":{"mode":"random","overwrite":true}}`), 400)
	code := f.codes(t, "issue", "4")[0][1]
	checkClaim(t, f.redeem("004", code), "004", "ok", "丁", "春季赛", "", "")
	expectRows(t, f.db.Table("credentials").Where(map[string]any{"person_id": 6}).Update("sealed", []byte("bad")), 1)
	status(t, post("generate", `{"ids":[6],"password":{"mode":"random","overwrite":true}}`), 500)
	status(t, post("export", `{"all":true}`), 500)
}

func TestTerminalClaimReasons(t *testing.T) {
	f := setupEvent(t)
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(old)
	status(t, f.upload(t, "test.csv", []byte(sheetCSV), "false"), 200)
	code := f.codes(t, "issue", "1")[0][1]
	unknown := "C" + secure.Token()
	checkRejectedClaim(t, f.redeem("00032", "bad"))
	checkRejectedClaim(t, f.redeem("00032", unknown))
	checkRejectedClaim(t, f.redeem("00033", code))
	checkRejectedClaim(t, f.redeem(code, "bad"))
	checkRejectedClaim(t, f.redeem("ID\nforged", code))
	const future = 3400000000000
	f.setWindow(t, future-1, future)
	checkRejectedClaim(t, f.redeem("00032", code))
	f.setWindow(t, 0, 1)
	checkRejectedClaim(t, f.redeem("00032", code))
	f.setWindow(t, 0, future)
	newCode := f.codes(t, "reissue", "1")[0][1]
	checkRejectedClaim(t, f.redeem("00032", code))
	status(t, f.redeem("00032", newCode), 200)
	checkRejectedClaim(t, f.redeem("00032", newCode))
	logs := output.String()
	for _, want := range []string{"导入名单", "签发兑换码", "学号 00032 兑换：成功", "学号 00033 兑换：失败，原因：学号与兑换码不匹配", "兑换码不存在", "兑换码已撤销", "兑换码已使用", "尚未开始领取", "领取已截止", "兑换码为空或格式无效", "学号为空或格式无效"} {
		if !strings.Contains(logs, want) {
			t.Errorf("missing log %s", want)
		}
	}
	for _, secret := range []string{code, newCode, unknown, "forged", "00123", " A1b ", "a@example.org", f.session, f.csrf} {
		if strings.Contains(logs, secret) {
			t.Fatal("sensitive data in terminal")
		}
	}
}
