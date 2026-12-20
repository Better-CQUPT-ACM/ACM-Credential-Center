package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestRandomCredentialLengthsAndClasses(t *testing.T) {
	accountChars := regexp.MustCompile(`^[a-z0-9]+$`)
	for n := 8; n <= 20; n++ {
		var length *int
		if n != 10 {
			length = &n
		}
		a := AccountRule{Mode: "random", Length: length}
		p := PasswordRule{Mode: "random", Length: length}
		account, err := a.positions()
		if err != nil {
			t.Fatal(err)
		}
		password, err := p.positions()
		if err != nil {
			t.Fatal(err)
		}
		for range 8 {
			name, err := randomText(account, false)
			if err != nil || len(name) != n || !accountChars.MatchString(name) {
				t.Fatalf("invalid random account of length %d: %v", n, err)
			}
			pw, err := randomText(password, true)
			if err != nil || len(pw) != n || !strings.ContainsAny(pw, upper) || !strings.ContainsAny(pw, lower) ||
				!strings.ContainsAny(pw, digits) || !strings.ContainsAny(pw, symbols) {
				t.Fatalf("invalid strong password of length %d: %v", n, err)
			}
		}
	}
}

func TestPasswordBlocksInOrder(t *testing.T) {
	p := PasswordRule{Mode: "pattern", Blocks: []string{"word", "symbol", "digits", "cap", "two", "upper", "lower"}}
	format := regexp.MustCompile(`^[B-DF-HJ-NP-TV-Z][aeiou][b-df-hj-np-tv-z][aeiou][!@#$%&*?_][0-9]{4}[A-Z][0-9]{2}[A-Z]{4}[a-z]{4}$`)
	positions, err := p.positions()
	if err != nil {
		t.Fatal(err)
	}
	for range 16 {
		password, err := randomText(positions, false)
		if err != nil || !format.MatchString(password) {
			t.Fatal("incorrect password block order or alphabet", err)
		}
	}
	p.Blocks = []string{"digits", "two", "two"}
	for _, sep := range []string{"", "-", "_", "#", "@"} {
		p.Separator = sep
		positions, err := p.positions()
		if err != nil {
			t.Fatal(err)
		}
		password, err := randomText(positions, false)
		quoted := regexp.QuoteMeta(sep)
		if err != nil || !regexp.MustCompile("^[0-9]{4}"+quoted+"[0-9]{2}"+quoted+"[0-9]{2}$").MatchString(password) {
			t.Fatal("incorrect separator placement", err)
		}
	}
}

func TestPatternLengthIncludesSeparators(t *testing.T) {
	rule := PasswordRule{Mode: "pattern", Blocks: []string{"two", "two", "two"}, Separator: "-"}
	positions, err := rule.positions()
	if err != nil || len(positions) != 8 {
		t.Fatal("six random digits and two separators should be valid", err)
	}
	rule.Separator = "random"
	positions, err = rule.positions()
	if err != nil || !slices.Equal(positions, []string{digits, digits, "-_#@", digits, digits, "-_#@", digits, digits}) {
		t.Fatal("each gap should independently sample one separator", err)
	}
}

func TestStudentSuffixTrim(t *testing.T) {
	for suffix, want := range map[string]string{" \t_acm\u3000": "_acm", " \t ": ""} {
		rule := AccountRule{Mode: "student", Suffix: suffix}
		if _, err := rule.positions(); err != nil || rule.Suffix != want {
			t.Fatalf("suffix %q normalized to %q: %v", suffix, rule.Suffix, err)
		}
	}
}

func TestRejectInvalidCredentialRules(t *testing.T) {
	for _, rule := range []AccountRule{
		{}, {Mode: "other"}, {Mode: "random", Suffix: "_a"}, {Mode: "random", Length: new(0)},
		{Mode: "random", Length: new(21)}, {Mode: "student", Length: new(10)}, {Mode: "student", Suffix: "x y"},
		{Mode: "student", Suffix: "x\u200b"}, {Mode: "student", Suffix: strings.Repeat("字", 65)},
	} {
		if _, err := rule.positions(); err == nil {
			t.Fatalf("accepted invalid account rule %+v", rule)
		}
	}
	for _, rule := range []PasswordRule{
		{}, {Mode: "other"}, {Mode: "random", Length: new(7)}, {Mode: "random", Length: new(21)},
		{Mode: "random", Separator: "-"}, {Mode: "random", Blocks: []string{"word"}},
		{Mode: "pattern"}, {Mode: "pattern", Blocks: []string{"word", "word"}, Length: new(8)},
		{Mode: "pattern", Blocks: []string{"word", "digits", "invalid"}},
		{Mode: "pattern", Blocks: []string{"word", "digits"}, Separator: "/"},
		{Mode: "pattern", Blocks: []string{"word", "digits"}, Separator: "."},
		{Mode: "pattern", Blocks: []string{"word", "digits"}, Separator: "-_"},
		{Mode: "pattern", Blocks: []string{"word", "word", "word", "word", "word"}, Separator: "random"},
		{Mode: "pattern", Blocks: []string{"word", "two"}, Separator: "-"},
		{Mode: "pattern", Blocks: []string{"word", "word", "word", "word", "word"}, Separator: "-"},
	} {
		if _, err := rule.positions(); err == nil {
			t.Fatalf("accepted invalid password rule %+v", rule)
		}
	}
}

func TestCredentialWorkbookText(t *testing.T) {
	row := repository.Credential{
		Profile:   model.Profile{Name: "甲<&>", StudentID: "000123", Email: "student@example.org"},
		LoginPair: model.LoginPair{Username: "00123", Password: " =SUM(A1,A2)\t<&>\r\n "},
	}
	data, err := credentialWorkbook([]repository.Credential{row})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readSheet(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(rows) != 2 || !slices.Equal(rows[0], []string{"姓名", "学号", "邮箱", "账户", "密码"}) ||
		!slices.Equal(rows[1], []string{row.Name, row.StudentID, row.Email, row.Username, row.Password}) {
		t.Fatal("exported login fields did not round-trip as text", err)
	}
	row.Password = "before\x01after"
	if data, err := credentialWorkbook([]repository.Credential{row}); err == nil || data != nil {
		t.Fatal("export replaced an invalid XML character")
	}
}
