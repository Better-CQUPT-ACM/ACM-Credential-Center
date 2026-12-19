package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"archive/zip"
	"bufio"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"net/mail"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var badSheet = model.Invalid("请提供单工作表且无公式的有效 XLSX 文件")

type source interface {
	io.Reader
	io.ReaderAt
}

func (s *Service) Import(session model.Session, eid int64, file source, name string, size int64, preview bool) (model.ImportResult, error) {
	var rows [][]string
	var result model.ImportResult
	var err error
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv":
		rows, err = readCSV(file)
	case ".xlsx":
		rows, err = readSheet(file, size)
	default:
		return result, model.Invalid("仅支持 CSV 或 XLSX")
	}
	if err != nil {
		return result, err
	}
	if len(rows) < 2 {
		return result, model.Invalid("需要表头以及至少一位选手")
	}
	headers, err := parseHeaders(rows[0])
	if err != nil {
		return result, err
	}
	return s.writeRows(session, eid, headers, rows[1:], preview)
}
func (s *Service) Add(session model.Session, eid int64, profile model.Profile, pair model.LoginPair) error {
	headers := []string{"姓名", "学号", "邮箱", "账户", "密码", "类别", "学院", "考场号"}
	row := []string{profile.Name, profile.StudentID, profile.Email, pair.Username, pair.Password, profile.Category, profile.College, profile.ExamRoom}
	_, err := s.writeRows(session, eid, headers, [][]string{row}, false)
	if invalid, ok := err.(model.Invalid); ok {
		return model.Invalid(strings.TrimPrefix(string(invalid), "第 2 行"))
	}
	return err
}

func (s *Service) EditParticipant(session model.Session, eid, pid int64, changes model.ProfileChanges) error {
	if changes == (model.ProfileChanges{}) {
		return model.Invalid("请提供要修改的选手信息")
	}
	for _, field := range []struct {
		name  string
		value *string
	}{
		{"姓名", changes.Name}, {"学号", changes.StudentID}, {"邮箱", changes.Email},
		{"类别", changes.Category}, {"学院", changes.College}, {"考场号", changes.ExamRoom},
	} {
		if field.value != nil {
			value, err := participantField(field.name, *field.value)
			if err != nil {
				return err
			}
			*field.value = value
		}
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		return tx.EditParticipant(eid, pid, changes)
	})
}

func (s *Service) writeRows(session model.Session, eid int64, headers []string, rows [][]string, preview bool) (model.ImportResult, error) {
	var result model.ImportResult
	err := s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.OpenEvent(eid); err != nil {
			return err
		}
		emails, students, users := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for i, row := range rows {
			line := i + 2
			profile, pair, err := parseParticipant(headers, row, line)
			if err != nil {
				return err
			}
			email := strings.ToLower(profile.Email)
			hasEmail, hasStudent, hasName, err := tx.Duplicates(eid, profile, pair.Username)
			if err != nil {
				return err
			}
			if hasEmail || emails[email] {
				return model.Invalid(fmt.Sprintf("第 %d 行邮箱重复", line))
			}
			if hasStudent || students[profile.StudentID] {
				return model.Invalid(fmt.Sprintf("第 %d 行学号重复", line))
			}
			if hasName || users[pair.Username] {
				return model.Invalid(fmt.Sprintf("第 %d 行账户重复", line))
			}
			emails[email], students[profile.StudentID], users[pair.Username] = true, true, true
			if preview {
				if len(result.Rows) < 5 {
					result.Rows = append(result.Rows, profile)
				}
			} else if err = tx.AddParticipant(eid, profile, pair); err != nil {
				return err
			}
			result.Count++
		}
		if preview {
			return nil
		}
		return tx.Audit("导入名单", target(eid, result.Count))
	})
	if err != nil {
		return model.ImportResult{}, err
	}
	return result, nil
}

func parseHeaders(headers []string) ([]string, error) {
	seen := map[string]bool{}
	for i, v := range headers {
		v = strings.TrimSpace(v)
		switch v {
		case "账号", "比赛账号":
			v = "账户"
		case "姓名", "学号", "邮箱", "账户", "密码", "类别", "学院", "考场号":
		default:
			return nil, model.Invalid(fmt.Sprintf("第 %d 列表头无法识别", i+1))
		}
		if seen[v] {
			return nil, model.Invalid("表头重复：" + v)
		}
		headers[i] = v
		seen[v] = true
	}
	for _, v := range []string{"姓名", "学号", "邮箱", "账户", "密码"} {
		if !seen[v] {
			return nil, model.Invalid("缺少必填列：" + v)
		}
	}
	return headers, nil
}

const invalidStudentID = model.Invalid("学号须为 1 至 64 个字符，不能包含空白、控制或隐藏格式字符")

func validStudentID(id string) bool {
	return id != "" && utf8.RuneCountInString(id) <= 64 && strings.IndexFunc(id, func(r rune) bool {
		return unicode.IsSpace(r) || invalidNameRune(r) || r == utf8.RuneError
	}) < 0
}

func parseParticipant(headers, row []string, line int) (model.Profile, model.LoginPair, error) {
	var profile model.Profile
	var pair model.LoginPair
	if len(row) > len(headers) {
		return profile, pair, model.Invalid(fmt.Sprintf("第 %d 行数据超出表头", line))
	}
	fields := map[string]*string{"姓名": &profile.Name, "学号": &profile.StudentID, "邮箱": &profile.Email, "账户": &pair.Username, "密码": &pair.Password, "类别": &profile.Category, "学院": &profile.College, "考场号": &profile.ExamRoom}
	for col, name := range headers {
		var value string
		if col < len(row) {
			value = row[col]
		}
		value, err := participantField(name, value)
		if err != nil {
			return profile, pair, model.Invalid(fmt.Sprintf("第 %d 行%s", line, err))
		}
		*fields[name] = value
	}
	return profile, pair, nil
}

func participantField(name, value string) (string, error) {
	optional := name == "类别" || name == "学院" || name == "考场号"
	if len(value) > 1024 || strings.ContainsRune(value, 0) || !utf8.ValidString(value) || (!optional && strings.TrimSpace(value) == "") {
		return "", model.Invalid(name + "为空、过长或编码错误")
	}
	if name == "学号" && !validStudentID(value) {
		return "", invalidStudentID
	}
	if name != "账户" && name != "密码" && name != "学号" {
		value = strings.TrimSpace(value)
	}
	if name == "邮箱" {
		parsed, err := mail.ParseAddress(value)
		if err != nil || parsed.Address != value || len(value) > 254 || strings.ContainsRune("=+-@＝＋－＠", []rune(value)[0]) || strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			return "", model.Invalid("邮箱格式无效或可能触发表格公式")
		}
	}
	return value, nil
}

func readCSV(file io.Reader) ([][]string, error) {
	lines := bufio.NewScanner(file)
	lines.Buffer(make([]byte, 24576), 24576)
	var rows [][]string
	for lines.Scan() {
		line := lines.Text()
		if len(rows) == 0 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		reader := csv.NewReader(strings.NewReader(line))
		reader.FieldsPerRecord = -1
		row, err := reader.Read()
		if err != nil || len(row) > 8 {
			return nil, model.Invalid(fmt.Sprintf("第 %d 行 CSV 格式有误，请检查引号和列数", len(rows)+1))
		}
		if len(rows) > maxRows {
			return nil, model.Invalid("每次最多 5000 位选手")
		}
		rows = append(rows, row)
	}
	if lines.Err() != nil {
		return nil, model.Invalid("CSV 行过长或读取失败")
	}
	return rows, nil
}

// XLSX accepts one conventional worksheet. No extraction,
// styles, external relationships or cached formula results are evaluated.
func readSheet(file io.ReaderAt, size int64) ([][]string, error) {
	z, err := zip.NewReader(file, size)
	if err != nil || len(z.File) > 256 {
		return nil, badSheet
	}
	var sheet, shared *zip.File
	remaining := uint64(16 << 20)
	for _, part := range z.File {
		if part.UncompressedSize64 > remaining {
			return nil, badSheet
		}
		remaining -= part.UncompressedSize64
		switch {
		case part.Name == "xl/sharedStrings.xml":
			if shared != nil {
				return nil, badSheet
			}
			shared = part
		case strings.HasPrefix(part.Name, "xl/worksheets/") && strings.HasSuffix(part.Name, ".xml"):
			if sheet != nil {
				return nil, badSheet
			}
			sheet = part
		}
	}
	if sheet == nil {
		return nil, badSheet
	}
	var texts []string
	if shared != nil {
		err = scanXML(shared, "si", func(d *xml.Decoder, e xml.StartElement) error {
			var text cellText
			if len(texts) >= 8*(maxRows+1) || d.DecodeElement(&text, &e) != nil {
				return badSheet
			}
			texts = append(texts, text.value())
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var rows [][]string
	err = scanXML(sheet, "row", func(d *xml.Decoder, e xml.StartElement) error {
		if len(rows) > maxRows {
			return model.Invalid("每次最多 5000 位选手")
		}
		line := len(rows) + 1

		values := make([]string, 0, 8)
		last := -1
		for {
			token, err := d.Token()
			if err != nil {
				return badSheet
			}
			if end, ok := token.(xml.EndElement); ok && end.Name == e.Name {
				break
			}
			start, ok := token.(xml.StartElement)
			if !ok {
				continue
			}
			if start.Name.Local != "c" {
				return badSheet
			}
			var c struct {
				Ref     string   `xml:"r,attr"`
				Type    string   `xml:"t,attr"`
				Style   string   `xml:"s,attr"`
				Value   string   `xml:"v"`
				Inline  cellText `xml:"is"`
				Formula *string  `xml:"f"`
			}
			if d.DecodeElement(&c, &start) != nil || len(c.Ref) < 2 || c.Ref[0] < 'A' || c.Ref[0] > 'H' || c.Ref[1:] != strconv.Itoa(line) {
				return badSheet
			}
			col := int(c.Ref[0] - 'A')
			if col <= last || c.Formula != nil {
				return badSheet
			}
			last = col
			var value string
			switch c.Type {
			case "s":
				idx, err := strconv.Atoi(c.Value)
				if err != nil || idx < 0 || idx >= len(texts) {
					return badSheet
				}
				value = texts[idx]
			case "inlineStr":
				value = c.Inline.value()
			case "str":
				value = c.Value
			case "", "n":
				if c.Value == "" {
					continue
				}
				var field string
				if len(rows) > 0 && col < len(rows[0]) {
					field = strings.TrimSpace(rows[0][col])
				}
				if (field != "学号" && field != "考场号") || (c.Style != "" && c.Style != "0") || len(c.Value) > 15 || strings.Trim(c.Value, "0123456789") != "" {
					return model.Invalid(fmt.Sprintf("第 %d 行第 %d 列请改用文本格式", line, col+1))
				}
				value = c.Value
			default:
				return badSheet
			}
			if value == "" {
				continue
			}
			for len(values) < col {
				values = append(values, "")
			}
			values = append(values, value)
		}
		rows = append(rows, values)
		return nil
	})
	return rows, err
}

type cellText struct {
	Text string   `xml:"t"`
	Runs []string `xml:"r>t"`
}

func (c cellText) value() string { return c.Text + strings.Join(c.Runs, "") }

func scanXML(part *zip.File, tag string, consume func(*xml.Decoder, xml.StartElement) error) error {
	f, err := part.Open()
	if err != nil {
		return badSheet
	}
	defer f.Close()
	d := xml.NewDecoder(f)
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return badSheet
		}
		if e, ok := t.(xml.StartElement); ok && e.Name.Local == tag {
			if err = consume(d, e); err != nil {
				return err
			}
		}
	}
}
