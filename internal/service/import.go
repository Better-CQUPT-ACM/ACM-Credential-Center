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

type ImportOptions struct {
	Preview   bool
	Overwrite bool
}

func (s *Service) Import(session model.Session, eid int64, file source, name string, size int64, options ImportOptions) (model.ImportResult, error) {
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
	headers, err := parseHeaders(rows[0], options.Overwrite)
	if err != nil {
		return result, err
	}
	return s.writeRows(session, eid, headers, rows[1:], options)
}

var participantHeaders = []string{"姓名", "学号", "邮箱", "账户", "密码", "类别", "学院", "考场号"}

func participantRow(profile model.Profile, pair model.LoginPair) []string {
	return []string{profile.Name, profile.StudentID, profile.Email, pair.Username, pair.Password, profile.Category, profile.College, profile.ExamRoom}
}

func (s *Service) Add(session model.Session, eid int64, profile model.Profile, pair model.LoginPair) error {
	_, err := s.writeRows(session, eid, participantHeaders, [][]string{participantRow(profile, pair)}, ImportOptions{})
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

// Only non-empty profile fields may replace existing data. Keep the merged
// profile for preview and use the same changes for the database write.
func mergeProfile(current, incoming model.Profile) (model.Profile, model.ProfileChanges) {
	apply := func(field *string, value string) *string {
		if value == "" || value == *field {
			return nil
		}
		*field = value
		return field
	}
	changes := model.ProfileChanges{
		Name:     apply(&current.Name, incoming.Name),
		Email:    apply(&current.Email, incoming.Email),
		Category: apply(&current.Category, incoming.Category),
		College:  apply(&current.College, incoming.College),
		ExamRoom: apply(&current.ExamRoom, incoming.ExamRoom),
	}
	return current, changes
}

func (s *Service) writeRows(session model.Session, eid int64, headers []string, rows [][]string, options ImportOptions) (model.ImportResult, error) {
	var result model.ImportResult
	type entry struct {
		profile model.Profile
		pair    model.LoginPair
	}
	entries := make(map[string]entry, len(rows))
	ids := make([]string, len(rows))
	for i, row := range rows {
		profile, pair, err := parseParticipant(headers, row, i+2, options.Overwrite)
		if err != nil {
			return result, err
		}
		if _, duplicate := entries[profile.StudentID]; duplicate {
			return result, model.Invalid(fmt.Sprintf("第 %d 行学号重复", i+2))
		}
		ids[i] = profile.StudentID
		entries[profile.StudentID] = entry{profile, pair}
	}
	err := s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.OpenEvent(eid); err != nil {
			return err
		}
		existing, err := tx.ImportProfiles(eid, ids)
		if err != nil {
			return err
		}
		result.Count = len(ids)
		result.Added = len(ids) - len(existing)
		for i, id := range ids {
			row := entries[id]
			profile := row.profile
			current, found := existing[id]
			switch {
			case !found:
				if profile.Name == "" || profile.Email == "" {
					return model.Invalid(fmt.Sprintf("第 %d 行学号在本场不存在，新增选手须填写姓名和邮箱", i+2))
				}
				if !options.Preview {
					err = tx.AddParticipant(eid, profile, row.pair)
				}
			case !options.Overwrite:
				return model.Invalid(fmt.Sprintf("第 %d 行学号重复，本场已有该选手", i+2))
			default:
				var changes model.ProfileChanges
				profile, changes = mergeProfile(current.Profile, profile)
				if changes.Email != nil {
					result.EmailChanges++
				}
				if changes != (model.ProfileChanges{}) {
					result.Updated++
					if !options.Preview {
						err = tx.UpdateProfile(eid, current.ID, current.Email, changes)
					}
				}
			}
			if err != nil {
				return err
			}
			if options.Preview && len(result.Rows) < 5 {
				result.Rows = append(result.Rows, profile)
			}
		}
		result.Unchanged = len(existing) - result.Updated
		if options.Preview {
			return nil
		}
		return tx.Audit("导入名单", fmt.Sprintf("赛事 #%d · 新增 %d 人，更新 %d 人，未变 %d 人", eid, result.Added, result.Updated, result.Unchanged))
	})
	if err != nil {
		return model.ImportResult{}, err
	}
	return result, nil
}

func parseHeaders(headers []string, overwrite bool) ([]string, error) {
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
	required := []string{"姓名", "学号", "邮箱"}
	if overwrite {
		required = []string{"学号"}
	}
	for _, v := range required {
		if !seen[v] {
			return nil, model.Invalid("缺少必填列：" + v)
		}
	}
	return headers, nil
}

const invalidStudentID = model.Invalid("学号须为 1 至 64 个字符，不能包含空白、控制或隐藏格式字符")

func ValidStudentID(id string) bool {
	return id != "" && utf8.RuneCountInString(id) <= 64 && strings.IndexFunc(id, func(r rune) bool {
		return unicode.IsSpace(r) || invalidNameRune(r) || r == utf8.RuneError
	}) < 0
}

func parseParticipant(headers, row []string, line int, partial bool) (model.Profile, model.LoginPair, error) {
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
		if partial && (name == "姓名" || name == "邮箱") && strings.TrimSpace(value) == "" {
			continue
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
	required := name == "姓名" || name == "学号" || name == "邮箱"
	if len(value) > 1024 || strings.ContainsRune(value, 0) || !utf8.ValidString(value) || (required && strings.TrimSpace(value) == "") {
		return "", model.Invalid(name + "为空、过长或编码错误")
	}
	if name == "账户" || name == "密码" {
		if strings.TrimFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' }) == "" {
			return "", nil
		}
		return value, nil
	}
	value = strings.TrimSpace(value)
	if name == "学号" && !ValidStudentID(value) {
		return "", invalidStudentID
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
