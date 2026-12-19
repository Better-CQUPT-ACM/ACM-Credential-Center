package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"acm/internal/secure"
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"unicode"
)

const maxRows = 5000

func target(id int64, count int) string { return fmt.Sprintf("赛事 #%d · %d 人", id, count) }

func invalidNameRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

func normalizeEventGroup(group string) (string, error) {
	if strings.IndexFunc(group, invalidNameRune) >= 0 {
		return "", model.Invalid("赛事群不能包含换行、控制字符或隐藏格式字符")
	}
	group = strings.TrimSpace(group)
	if len([]rune(group)) > 256 {
		return "", model.Invalid("赛事群不能超过 256 个字符")
	}
	return group, nil
}

func (s *Service) Create(session model.Session, v *model.Event) error {
	if strings.IndexFunc(v.Name, invalidNameRune) >= 0 {
		return model.Invalid("赛事名称不能包含换行、控制字符或隐藏格式字符")
	}
	v.Name = strings.TrimSpace(v.Name)
	v.Total, v.Claimed = 0, 0
	if v.Name == "" || len([]rune(v.Name)) > 100 || v.Starts.IsZero() || v.Ends.UnixMilli() <= v.Starts.UnixMilli() {
		return model.Invalid("请填写赛事名称和有效的领取时段")
	}
	group, err := normalizeEventGroup(v.EventGroup)
	if err != nil {
		return err
	}
	v.EventGroup = group

	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.Create(v); err != nil {
			return err
		}
		return tx.Audit("创建赛事", fmt.Sprintf("赛事 #%d", v.ID))
	})
}

func (s *Service) SetEventGroup(session model.Session, eid int64, value string) (string, error) {
	group, err := normalizeEventGroup(value)
	if err != nil {
		return "", err
	}
	err = s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		return tx.SetEventGroup(eid, group)
	})
	return group, err
}

func (s *Service) Batch(session model.Session, eid int64, op string, ids []int64) ([]byte, error) {
	action := map[string]string{"issue": "签发兑换码", "reissue": "重发兑换码", "revoke": "撤销兑换码", "export": "导出兑换码"}[op]
	if action == "" && op != "delete" {
		return nil, model.Forbidden
	}
	if len(ids) == 0 || len(ids) > maxRows {
		return nil, model.Invalid("请明确选择操作对象")
	}
	if op == "delete" {
		return nil, s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
			for _, pid := range ids {
				if err := tx.DeleteParticipant(eid, pid); err != nil {
					return err
				}
			}
			return tx.Audit("删除选手", target(eid, len(ids)))
		})
	}
	var output bytes.Buffer
	out := csv.NewWriter(&output)
	out.UseCRLF = true
	out.Write([]string{"email", "code"})
	err := s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.OpenEvent(eid); err != nil {
			return err
		}
		seen := make(map[int64]bool)
		for _, pid := range ids {
			if seen[pid] {
				return model.Invalid("所选记录重复")
			}
			seen[pid] = true
			email, studentID, err := tx.Recipient(eid, pid)
			if err != nil {
				return err
			}
			if op != "revoke" && studentID == "" {
				return model.Invalid("请先为所选选手补录学号")
			}
			var code string
			if op == "export" {
				code, err = tx.Export(eid, pid)
				if err != nil {
					return err
				}
			} else {
				if op != "issue" {
					if err = tx.Revoke(pid); err != nil {
						return err
					}
					if op == "revoke" {
						continue
					}
				}
				code = "C" + secure.Token()
				if err = tx.Issue(eid, pid, code); err != nil {
					return err
				}
			}
			if err = out.Write([]string{email, code}); err != nil {
				return err
			}
		}
		out.Flush()
		if err := out.Error(); err != nil {
			return err
		}
		return tx.Audit(action, target(eid, len(ids)))
	})
	if err != nil || op == "revoke" {
		return nil, err
	}
	return output.Bytes(), nil
}
func (s *Service) FillStudentID(session model.Session, eid, pid int64, studentID string) error {
	if !validStudentID(studentID) {
		return invalidStudentID
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		return tx.FillStudentID(eid, pid, studentID)
	})
}
func (s *Service) Claim(studentID, code string) (model.ClaimResult, error) {
	if len(code) != 44 || code[0] != 'C' || !validStudentID(studentID) {
		return model.ClaimResult{}, model.InvalidClaim
	}
	return s.store.Claim(studentID, secure.Digest(code))
}
func (s *Service) Events() ([]model.Event, error) { return s.store.Events() }
func (s *Service) Participants(id int64) ([]model.Participant, error) {
	return s.store.Participants(id)
}
func (s *Service) Audits(from, to *int64) ([]model.Audit, error) {
	if from != nil && to != nil && *from >= *to {
		return nil, model.Invalid("日志起始时间必须早于结束时间")
	}
	return s.store.Audits(from, to)
}
func (s *Service) DeleteAudits(session model.Session, ids []int64) error {
	if len(ids) == 0 || len(ids) > 200 {
		return model.Invalid("每次请选择 1 至 200 条日志")
	}
	for _, id := range ids {
		if id <= 0 {
			return model.Invalid("日志编号无效")
		}
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		return tx.DeleteAudits(ids)
	})
}

func (s *Service) DeleteEvent(session model.Session, eid int64, name string) error {
	if strings.TrimSpace(name) == "" {
		return model.Invalid("请填写完整赛事名称")
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error { return tx.DeleteEvent(eid, name) })
}
