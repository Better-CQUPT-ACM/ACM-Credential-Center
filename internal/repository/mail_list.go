package repository

import (
	"acm/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) MailTemplates() (model.MailTemplates, error) {
	var row mailSettings
	err := s.db.Take(&row, 1).Error
	return row.MailTemplates, err
}

func (t *Tx) SaveMailTemplates(settings model.MailTemplates) error {
	row := mailSettings{ID: 1, MailTemplates: settings}
	result := t.tx.Model(&row).Where(map[string]any{"version": settings.Version - 1}).
		Select("claim", "promotion", "award", "version").Updates(&row)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return model.Invalid("模板配置已变更，请重新加载后再保存")
	}
	return nil
}

func mailEntries(db *gorm.DB, eid int64, kind string) *gorm.DB {
	return db.Model(&mailEntry{}).Where(&mailEntry{Kind: kind}).
		Where(inQuery("person_id", eventParticipants(db, eid).Select("id")))
}

// Entries get a new ID on edit so an old confirmation cannot send new content.
func (t *Tx) selectedEntries(eid int64, kind string, r model.MailRequest) (map[int64]mailEntry, error) {
	var rows []mailEntry
	if err := mailEntries(t.tx, eid, kind).Where(clause.Eq{Column: "id", Value: r.EntryIDs}).
		Order("id").Clauses(forUpdate).Find(&rows).Error; err != nil {
		return nil, err
	}
	entries := make(map[int64]mailEntry, len(rows))
	for _, row := range rows {
		entries[row.PersonID] = row
	}
	for i, id := range r.IDs {
		if entry, ok := entries[id]; !ok || entry.ID != r.EntryIDs[i] {
			return nil, mailChanged
		}
	}
	return entries, nil
}

func (t *Tx) ChangeMailList(eid int64, kind, action string, r model.MailRequest) error {
	if _, err := t.lockEvent(eid); err != nil {
		return err
	}
	if action == "add" {
		var count int64
		if err := eventParticipants(t.tx, eid).Where(clause.Eq{Column: "id", Value: r.IDs}).Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(r.IDs)) {
			return mailChanged
		}
	} else {
		if _, err := t.selectedEntries(eid, kind, r); err != nil {
			return err
		}
		// Keep the last delivery independent of membership, including after re-adding a person.
		jobs := currentJobs(t.tx, eid, kind).Where(clause.Eq{Column: "person_id", Value: r.IDs}).
			Where(clause.Eq{Column: "status", Value: []string{model.MailQueued, model.MailSending}})
		var count int64
		if err := jobs.Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return model.Invalid("所选通知仍在排队或发送中，请等发送结束后再操作")
		}
		if err := t.tx.Delete(&mailEntry{}, r.EntryIDs).Error; err != nil || action == "remove" {
			return err
		}
	}
	rows := make([]mailEntry, len(r.IDs))
	for i, id := range r.IDs {
		rows[i] = mailEntry{PersonID: id, Kind: kind}
		if kind == model.MailPromotion {
			rows[i].Detail = *r.NextEventName
		} else {
			rows[i].Detail = r.Awards[i]
		}
	}
	result := t.tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 500)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != int64(len(rows)) {
		return model.Invalid("所选选手中有人已在该名单内，请取消重复勾选后重试")
	}
	return nil
}
