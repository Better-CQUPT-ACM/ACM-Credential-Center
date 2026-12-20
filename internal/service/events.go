package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"acm/internal/secure"
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"time"
	"unicode"
)

const maxRows = 5000

func target(id int64, count int) string { return fmt.Sprintf("赛事 #%d · %d 人", id, count) }

func invalidNameRune(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

func normalizeEvent(v *model.EventDetails) error {
	if strings.IndexFunc(v.Name, invalidNameRune) >= 0 {
		return model.Invalid("赛事名称不能包含换行、控制字符或隐藏格式字符")
	}
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" || len([]rune(v.Name)) > 100 {
		return model.Invalid("赛事名称须为 1 至 100 个字符")
	}
	if strings.IndexFunc(v.EventGroup, invalidNameRune) >= 0 {
		return model.Invalid("赛事群不能包含换行、控制字符或隐藏格式字符")
	}
	v.EventGroup = strings.TrimSpace(v.EventGroup)
	if len([]rune(v.EventGroup)) > 256 {
		return model.Invalid("赛事群不能超过 256 个字符")
	}
	if v.Starts.IsZero() || v.Ends.IsZero() || v.Ends.UnixMilli() <= v.Starts.UnixMilli() {
		return model.Invalid("请填写领取时段，截止时间须晚于开始时间")
	}
	v.Starts = v.Starts.UTC().Truncate(time.Millisecond)
	v.Ends = v.Ends.UTC().Truncate(time.Millisecond)
	return nil
}

func (s *Service) Create(session model.Session, v *model.Event) error {
	if err := normalizeEvent(&v.EventDetails); err != nil {
		return err
	}
	v.Total, v.Claimed = 0, 0

	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		if err := tx.Create(v); err != nil {
			return err
		}
		return tx.Audit("创建赛事", fmt.Sprintf("赛事 #%d", v.ID))
	})
}

func (s *Service) EditEvent(session model.Session, eid int64, changes model.EventChanges) (model.EventDetails, error) {
	var v model.EventDetails
	if changes == (model.EventChanges{}) {
		return v, model.Invalid("请提供要修改的赛事信息")
	}
	err := s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		var err error
		v, err = tx.EventForUpdate(eid)
		if err != nil {
			return err
		}
		if changes.Name != nil {
			v.Name = *changes.Name
		}
		if changes.EventGroup != nil {
			v.EventGroup = *changes.EventGroup
		}
		if changes.Starts != nil {
			v.Starts = *changes.Starts
		}
		if changes.Ends != nil {
			v.Ends = *changes.Ends
		}
		if err := normalizeEvent(&v); err != nil {
			return err
		}
		if err := tx.UpdateEvent(eid, v); err != nil {
			return err
		}
		action := "修改赛事"
		if changes.Name == nil && changes.Starts == nil && changes.Ends == nil {
			action = "修改赛事群"
		}
		return tx.Audit(action, fmt.Sprintf("赛事 #%d", eid))
	})
	return v, err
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
	studentID = strings.TrimSpace(studentID)
	if !ValidStudentID(studentID) {
		return invalidStudentID
	}
	return s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		return tx.FillStudentID(eid, pid, studentID)
	})
}
func LooksLikeCode(value string) bool { return len(value) == 44 && value[0] == 'C' }

func (s *Service) Claim(studentID, code string) (model.ClaimResult, error) {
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
