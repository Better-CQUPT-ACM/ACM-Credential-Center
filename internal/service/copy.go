package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"fmt"
)

type CopyRequest struct {
	IDs           []int64             `json:"ids"`
	Kind          string              `json:"kind"`
	EntryIDs      []int64             `json:"entryIds"`
	TargetEventID int64               `json:"targetEventId"`
	NewEvent      *model.EventDetails `json:"newEvent"`
}

type CopyResult struct {
	TargetEventID int64 `json:"targetEventId"`
	Copied        int   `json:"copied"`
	Skipped       int   `json:"skipped"`
}

func (s *Service) CopyParticipants(session model.Session, source int64, req CopyRequest) (CopyResult, error) {
	var result CopyResult
	if len(req.IDs) == 0 || len(req.IDs) > maxRows {
		return result, model.Invalid("每次请选择 1 至 5000 位选手")
	}
	switch req.Kind {
	case "":
		if req.EntryIDs != nil {
			return result, model.Invalid("请指定名单类型")
		}
	case model.MailPromotion, model.MailAward:
		if len(req.EntryIDs) != len(req.IDs) {
			return result, model.Invalid("名单记录不完整，请刷新后重试")
		}
	default:
		return result, model.Invalid("名单类型无效")
	}
	if req.NewEvent != nil {
		if req.TargetEventID != 0 {
			return result, model.Invalid("只能选择一个目标赛事")
		}
		if err := normalizeEvent(req.NewEvent); err != nil {
			return result, err
		}
	} else if req.TargetEventID <= 0 || req.TargetEventID == source {
		return result, model.Invalid("请选择其他赛事")
	}
	err := s.store.AdminWrite(session.Key, func(tx *repository.Tx) error {
		dest := req.TargetEventID
		action := "复制选手"
		if req.NewEvent != nil {
			event := model.Event{EventDetails: *req.NewEvent}
			if err := tx.Create(&event); err != nil {
				return err
			}
			dest, action = event.ID, "新建赛事并复制选手"
		}
		profiles, err := tx.ProfilesForCopy(source, dest, req.Kind, req.IDs, req.EntryIDs)
		if err != nil {
			return err
		}
		result.TargetEventID = dest
		result.Skipped = len(req.IDs) - len(profiles)
		for i, profile := range profiles {
			p, _, err := parseParticipant(participantHeaders, participantRow(profile, model.LoginPair{}), i+1, false)
			if err != nil {
				return err
			}
			if err := tx.AddParticipant(dest, p, model.LoginPair{}); err != nil {
				return err
			}
			result.Copied++
		}
		return tx.Audit(action, fmt.Sprintf("赛事 #%d → #%d · 复制 %d 人，跳过 %d 人", source, dest, result.Copied, result.Skipped))
	})
	if err != nil {
		return CopyResult{}, err
	}
	return result, nil
}
