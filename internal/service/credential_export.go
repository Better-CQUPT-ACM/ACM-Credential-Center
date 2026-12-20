package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
)

func (s *Service) ExportCredentials(session model.Session, eid int64, ids []int64, all bool) ([]byte, error) {
	if all && ids != nil || !all && len(ids) == 0 {
		return nil, model.Invalid("请明确选择本场全部或指定选手")
	}
	var data []byte
	err := s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if _, err := tx.EventForUpdate(eid); err != nil {
			return err
		}
		rows, err := tx.Credentials(eid, ids)
		if err != nil {
			return err
		}
		rows = slices.DeleteFunc(rows, func(row repository.Credential) bool { return !row.Complete() })
		if len(rows) == 0 {
			return model.Invalid("所选范围内没有账号密码齐全的选手")
		}
		data, err = credentialWorkbook(rows)
		if err != nil {
			return err
		}
		return tx.Audit("导出账号密码", target(eid, len(rows)))
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Store all five columns as text. Neither formulas nor inferred numbers are
// appropriate for imported credentials, especially those with leading zeros.
func credentialWorkbook(rows []repository.Credential) ([]byte, error) {
	var data bytes.Buffer
	book := zip.NewWriter(&data)
	for _, file := range []struct{ name, body string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`},
		{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets><sheet name="选手账号密码" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`},
	} {
		w, err := book.Create(file.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(w, file.body); err != nil {
			return nil, err
		}
	}
	w, err := book.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	// bufio retains any write error until Flush, before the archive is returned.
	sheet := bufio.NewWriter(w)
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	values := [5]string{"姓名", "学号", "邮箱", "账户", "密码"}
	for i := 0; i <= len(rows); i++ {
		if i > 0 {
			row := rows[i-1]
			values = [5]string{row.Name, row.StudentID, row.Email, row.Username, row.Password}
		}
		fmt.Fprintf(sheet, `<row r="%d">`, i+1)
		for j, value := range values {
			// EscapeText would silently replace characters XML 1.0 cannot encode.
			if strings.IndexFunc(value, func(r rune) bool {
				return r < ' ' && r != '\t' && r != '\n' && r != '\r' || r == 0xfffe || r == 0xffff
			}) >= 0 {
				return nil, model.Invalid(fmt.Sprintf("第 %d 行第 %d 列含 XLSX 无法保存的字符", i+1, j+1))
			}
			fmt.Fprintf(sheet, `<c r="%c%d" t="inlineStr"><is><t xml:space="preserve">`, 'A'+j, i+1)
			if err := xml.EscapeText(sheet, []byte(value)); err != nil {
				return nil, err
			}
			sheet.WriteString(`</t></is></c>`)
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	if err := sheet.Flush(); err != nil {
		return nil, err
	}
	if err := book.Close(); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}
