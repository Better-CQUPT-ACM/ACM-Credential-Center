package repository

import (
	"acm/internal/model"
	"acm/internal/secure"
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) snapshot(read func(*gorm.DB) error) error {
	return s.db.Transaction(read, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
}

func (e event) details() model.EventDetails {
	return model.EventDetails{Name: e.Name, EventGroup: e.EventGroup, Starts: time.UnixMilli(e.Starts).UTC(), Ends: time.UnixMilli(e.Ends).UTC()}
}

func (s *Store) Events() ([]model.Event, error) {
	list := []model.Event{}
	err := s.snapshot(func(db *gorm.DB) error {
		var schedules []mailSchedule
		if err := db.InnerJoins("Event").Order(descending("event_id")).Find(&schedules).Error; err != nil {
			return err
		}
		counts := make(map[int64]*model.Event, len(schedules))
		list = make([]model.Event, len(schedules))
		for i, row := range schedules {
			list[i] = model.Event{ID: row.EventID, EventDetails: row.Event.details(), MailIntervalSeconds: row.IntervalSeconds}
			counts[row.EventID] = &list[i]
		}
		var ids []int64
		if err := db.Model(&participant{}).Pluck("event_id", &ids).Error; err != nil {
			return err
		}
		for _, id := range ids {
			if e := counts[id]; e != nil {
				e.Total++
			}
		}
		claimed := db.Model(&claimToken{}).Select("person_id").Where(clause.Neq{Column: "claimed", Value: nil})
		if err := db.Model(&participant{}).Where(inQuery("id", claimed)).Pluck("event_id", &ids).Error; err != nil {
			return err
		}
		for _, id := range ids {
			if e := counts[id]; e != nil {
				e.Claimed++
			}
		}
		return nil
	})
	return list, err
}

func (t *Tx) Create(v *model.Event) error {
	e := event{Name: v.Name, EventGroup: v.EventGroup, Starts: v.Starts.UnixMilli(), Ends: v.Ends.UnixMilli()}
	if err := t.tx.Create(&e).Error; err != nil {
		return err
	}
	schedule := mailSchedule{EventID: e.ID}
	if err := t.tx.Create(&schedule).Error; err != nil {
		return err
	}
	v.ID, v.MailIntervalSeconds = e.ID, schedule.IntervalSeconds
	return nil
}

// Administrative changes take the event lock first. Claiming only locks one token.
func (t *Tx) EventForUpdate(eid int64) (model.EventDetails, error) {
	var e event
	err := t.tx.Clauses(forUpdate).Take(&e, eid).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.EventDetails{}, model.Invalid("赛事不存在")
	}
	if err != nil {
		return model.EventDetails{}, err
	}
	return e.details(), nil
}

func (t *Tx) lockEvent(eid int64) (int64, error) {
	e, err := t.EventForUpdate(eid)
	return e.Ends.UnixMilli(), err
}

func (t *Tx) UpdateEvent(eid int64, v model.EventDetails) error {
	return t.tx.Model(&event{ID: eid}).Updates(map[string]any{
		"name": v.Name, "event_group": v.EventGroup, "starts": v.Starts.UnixMilli(), "ends": v.Ends.UnixMilli(),
	}).Error
}

func (p participant) profile() model.Profile {
	return model.Profile{Name: p.Name, StudentID: p.StudentID, Email: p.Email, Category: p.Category, College: p.College, ExamRoom: p.ExamRoom}
}

func (t *Tx) ProfilesForCopy(source, dest int64, kind string, ids, entries []int64) ([]model.Profile, error) {
	// 双向复制按相同顺序锁定两场赛事。来源允许已截止。
	for _, id := range []int64{min(source, dest), max(source, dest)} {
		if id == dest {
			if err := t.OpenEvent(id); err != nil {
				return nil, err
			}
		} else if _, err := t.lockEvent(id); err != nil {
			return nil, err
		}
	}
	if kind != "" {
		if _, err := t.selectedEntries(source, kind, model.MailRequest{IDs: ids, EntryIDs: entries}); err != nil {
			return nil, err
		}
	}
	var profiles []model.Profile
	from := eventParticipants(t.tx, source).Where(clause.Eq{Column: "id", Value: ids}).Session(&gorm.Session{})
	if err := from.Order("id").Find(&profiles).Error; err != nil {
		return nil, err
	}
	if len(profiles) != len(ids) {
		return nil, model.Invalid("选手编号重复或不属于本场赛事，请刷新名单")
	}
	// 一次查出已报名的学号，保留目标赛事的原资料和领取状态。
	var existing []string
	if err := eventParticipants(t.tx, dest).Where(inQuery("student_id", from.Select("student_id"))).
		Not(map[string]any{"student_id": ""}).Pluck("student_id", &existing).Error; err != nil {
		return nil, err
	}
	taken := make(map[string]bool, len(existing))
	for _, id := range existing {
		taken[id] = true
	}
	return slices.DeleteFunc(profiles, func(p model.Profile) bool { return taken[p.StudentID] }), nil
}

func (s *Store) Participants(eid int64) ([]model.Participant, error) {
	list := []model.Participant{}
	err := s.snapshot(func(db *gorm.DB) error {
		var people []participant
		if err := db.Where(clause.Eq{Column: "event_id", Value: eid}).Order("id").Find(&people).Error; err != nil {
			return err
		}
		if len(people) == 0 {
			return nil
		}
		var e event
		if err := db.Select("ends").Take(&e, eid).Error; err != nil {
			return err
		}
		rows := make(map[int64]*model.Participant, len(people))
		list = make([]model.Participant, len(people))
		expired := now() >= e.Ends
		for i, p := range people {
			list[i] = model.Participant{ID: p.ID, Profile: p.profile(), Status: "pending"}
			if expired {
				list[i].Status = "expired"
			}
			rows[p.ID] = &list[i]
		}
		var creds []credential
		if err := db.Select("person_id", "account_tag", "has_password", "revision").Where(clause.Eq{Column: "event_id", Value: eid}).Find(&creds).Error; err != nil {
			return err
		}
		for _, c := range creds {
			row := rows[c.PersonID]
			row.HasAccount, row.HasPassword, row.CredentialVersion = c.AccountTag != nil, c.HasPassword, c.Revision
		}
		// Process the newest token first, including a revoked last issue.
		var tokens []claimToken
		if err := eventTokens(db, eid).Select("person_id", "claimed", "revoked").Order(descending("id")).Find(&tokens).Error; err != nil {
			return err
		}
		for _, token := range tokens {
			row := rows[token.PersonID]
			if row == nil {
				continue
			}
			delete(rows, token.PersonID)
			switch {
			case token.Claimed != nil:
				stamp := timestamp(*token.Claimed)
				row.ClaimedAt = &stamp
				row.Status = "claimed"
			case expired:
				row.Status = "expired"
			case token.Revoked != nil:
				row.Status = "revoked"
			default:
				row.Status = "issued"
			}
		}
		return nil
	})
	return list, err
}

func (s *Store) Audits(from, to *int64) ([]model.Audit, error) {
	query := s.db.Order(descending("id")).Limit(200)
	if from != nil {
		query = query.Where(clause.Gte{Column: "created", Value: *from})
	}
	if to != nil {
		query = query.Where(clause.Lt{Column: "created", Value: *to})
	}
	var rows []auditLog
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	list := make([]model.Audit, len(rows))
	for i, r := range rows {
		list[i] = model.Audit{ID: r.ID, Action: r.Action, Target: r.Target, Result: r.Result, Created: timestamp(r.Created)}
	}
	return list, nil
}

func (t *Tx) DeleteAudits(ids []int64) error {
	// Take overlapping batches in the same order before deleting them.
	var locked []int64
	if err := t.tx.Model(&auditLog{}).Clauses(forUpdate).Where(clause.Eq{Column: "id", Value: ids}).Order("id").Pluck("id", &locked).Error; err != nil {
		return err
	}
	if len(locked) != len(ids) {
		return model.Invalid("日志编号重复或记录已不存在")
	}
	if err := t.tx.Where(clause.Eq{Column: "id", Value: locked}).Delete(&auditLog{}).Error; err != nil {
		return err
	}
	return t.Audit("删除日志", fmt.Sprintf("%d 条", len(ids)))
}

func (t *Tx) OpenEvent(eid int64) error {
	end, err := t.lockEvent(eid)
	if err != nil {
		return err
	}
	if now() >= end {
		return model.Invalid("领取已截止")
	}
	return nil
}

// Roster writes hold the event lock, so the validation and write are serialized.
func (t *Tx) ImportProfiles(eid int64, studentIDs []string) (map[string]model.Participant, error) {
	var people []participant
	if err := eventParticipants(t.tx, eid).Where(clause.Eq{Column: "student_id", Value: studentIDs}).Find(&people).Error; err != nil {
		return nil, err
	}
	existing := make(map[string]model.Participant, len(people))
	for _, p := range people {
		existing[p.StudentID] = model.Participant{ID: p.ID, Profile: p.profile()}
	}
	return existing, nil
}

func (t *Tx) StudentTaken(eid int64, studentID string) (bool, error) {
	var count int64
	err := t.tx.Model(&participant{}).Where(map[string]any{"event_id": eid, "student_id": studentID}).Count(&count).Error
	return count > 0, err
}

func (t *Tx) FillStudentID(eid, pid int64, studentID string) error {
	if _, err := t.lockEvent(eid); err != nil {
		return err
	}
	const invalid = model.Invalid("仅可为本场未领取且学号为空的选手补录，学号不得重复")
	taken, err := t.StudentTaken(eid, studentID)
	if err != nil {
		return err
	}
	if taken {
		return invalid
	}
	claimed := t.tx.Model(&claimToken{}).Select("person_id").Where(&claimToken{PersonID: pid}).Not(map[string]any{"claimed": nil})
	result := t.tx.Model(&participant{ID: pid}).Where(map[string]any{"event_id": eid, "student_id": ""}).Not(inQuery("id", claimed)).Update("student_id", studentID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return invalid
	}
	return t.Audit("补录学号", fmt.Sprintf("赛事 #%d · 选手 #%d", eid, pid))
}

func (t *Tx) EditParticipant(eid, pid int64, changes model.ProfileChanges) error {
	if _, err := t.lockEvent(eid); err != nil {
		return err
	}
	email, studentID, err := t.Recipient(eid, pid)
	if err != nil {
		return err
	}
	if changes.StudentID != nil && *changes.StudentID != studentID {
		taken, err := t.StudentTaken(eid, *changes.StudentID)
		if err != nil {
			return err
		}
		if taken {
			return model.Invalid("学号重复")
		}
	}
	if err := t.UpdateProfile(eid, pid, email, changes); err != nil {
		return err
	}
	return t.Audit("修改选手信息", fmt.Sprintf("赛事 #%d · 选手 #%d", eid, pid))
}

// The caller holds the event lock and has checked student ID uniqueness.
func (t *Tx) UpdateProfile(eid, pid int64, email string, changes model.ProfileChanges) error {
	if err := t.tx.Model(&participant{ID: pid}).Where(clause.Eq{Column: "event_id", Value: eid}).Updates(changes).Error; err != nil {
		return err
	}
	if changes.Email != nil && !strings.EqualFold(email, *changes.Email) {
		return t.changeRecipient(eid, pid)
	}
	return nil
}

func (t *Tx) accountTag(eid int64, username string) []byte {
	if username == "" {
		return nil
	}
	return secure.MAC(t.store.tagKey, fmt.Sprintf("%d/%s", eid, username))
}

func (t *Tx) AccountTaken(eid int64, username string) (bool, error) {
	var count int64
	err := t.tx.Model(&credential{}).Where(&credential{EventID: eid, AccountTag: t.accountTag(eid, username)}).Count(&count).Error
	return count > 0, err
}

func binding(eid, pid int64) []byte { return []byte(fmt.Sprintf("%d/%d", eid, pid)) }

func (t *Tx) AddParticipant(eid int64, profile model.Profile, pair model.LoginPair) error {
	p := participant{EventID: eid, Name: profile.Name, StudentID: profile.StudentID, Email: profile.Email, Category: profile.Category, College: profile.College, ExamRoom: profile.ExamRoom}
	if err := t.tx.Create(&p).Error; err != nil {
		return err
	}
	return t.SaveCredentials(eid, Credential{ID: p.ID, LoginPair: pair})
}

// The event lock protects the revision loaded by Credentials until this write.
func (t *Tx) SaveCredentials(eid int64, row Credential) error {
	clear, err := json.Marshal(row.LoginPair)
	if err != nil {
		return err
	}
	fields := map[string]any{
		"account_tag":  t.accountTag(eid, row.Username),
		"sealed":       t.store.seal.Seal(nil, nil, clear, binding(eid, row.ID)),
		"has_password": row.Password != "",
		"revision":     row.Revision + 1,
	}
	if row.Revision == 0 {
		fields["person_id"], fields["event_id"] = row.ID, eid
		return t.tx.Model(&credential{}).Create(fields).Error
	}
	result := t.tx.Model(&credential{PersonID: row.ID}).Where(&credential{EventID: eid, Revision: row.Revision}).Updates(fields)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return model.Invalid("账号或密码已变更，请刷新名单后重新确认")
	}
	return nil
}

func (s *Store) openCredentials(eid, pid int64, sealed []byte, pair *model.LoginPair) error {
	if len(sealed) < s.seal.Overhead() {
		return model.CorruptCredentials
	}
	clear, err := s.seal.Open(nil, nil, sealed, binding(eid, pid))
	if err != nil || json.Unmarshal(clear, pair) != nil {
		return model.CorruptCredentials
	}
	return nil
}

type Credential struct {
	model.Profile
	model.LoginPair
	Revision int
	ID       int64
	Locked   bool
}

// 调用前已锁定赛事。已领取的兑换码也占用未撤销名额，不能重设比赛凭据。
func (t *Tx) Credentials(eid int64, ids []int64) ([]Credential, error) {
	query := t.tx.InnerJoins("Participant").Where(&credential{EventID: eid})
	if ids != nil {
		query = query.Where(clause.Eq{Column: "person_id", Value: ids})
	}
	var rows []credential
	if err := query.Order("person_id").Find(&rows).Error; err != nil {
		return nil, err
	}
	if ids != nil && len(rows) != len(ids) {
		return nil, model.Invalid("选手编号重复或不属于本场赛事")
	}
	active := eventTokens(t.tx, eid).Where(clause.Eq{Column: "revoked", Value: nil})
	if ids != nil {
		active = active.Where(clause.Eq{Column: "person_id", Value: ids})
	}
	var locked []int64
	if err := active.Pluck("person_id", &locked).Error; err != nil {
		return nil, err
	}
	used := make(map[int64]bool, len(locked))
	for _, id := range locked {
		used[id] = true
	}
	list := make([]Credential, len(rows))
	for i, r := range rows {
		list[i] = Credential{ID: r.PersonID, Profile: r.Participant.profile(), Revision: r.Revision, Locked: used[r.PersonID]}
		if err := t.store.openCredentials(eid, r.PersonID, r.Sealed, &list[i].LoginPair); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (t *Tx) Recipient(eid, pid int64) (string, string, error) {
	var p participant
	err := t.tx.Select("email", "student_id").Where(clause.Eq{Column: "event_id", Value: eid}).Take(&p, pid).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", model.Invalid("所选记录不属于本场赛事")
	}
	return p.Email, p.StudentID, err
}

func (t *Tx) Revoke(pid int64) error {
	result := t.tx.Model(&claimToken{}).Where(map[string]any{"person_id": pid, "revoked": nil, "claimed": nil}).Updates(map[string]any{"revoked": now(), "sealed_code": nil})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return model.Invalid("仅可撤销或重发已签发且未领取的码")
	}
	return nil
}

func codeAAD(eid, pid int64, digest []byte) []byte {
	return []byte(fmt.Sprintf("code/%d/%d/%x", eid, pid, digest))
}

func (t *Tx) Issue(eid, pid int64, code string) error {
	active := t.tx.Model(&claimToken{}).Select("person_id").Where(map[string]any{"person_id": pid, "revoked": nil})
	var count int64
	err := t.tx.Model(&credential{}).Where(&credential{PersonID: pid, EventID: eid, HasPassword: true}).
		Not(map[string]any{"account_tag": nil}).Not(inQuery("person_id", active)).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return model.Invalid("仅可为账号密码齐全、待签发或已撤销的选手签发新码")
	}
	digest := secure.Digest(code)
	sealed := t.store.codeSeal.Seal(nil, nil, []byte(code), codeAAD(eid, pid, digest))
	return t.tx.Create(&claimToken{PersonID: pid, Digest: digest, Issued: now(), SealedCode: sealed}).Error
}

func (s *Store) Claim(studentID string, tag []byte) (model.ClaimResult, error) {
	var result model.ClaimResult
	err := s.Transaction(func(unit *Tx) error {
		tx := unit.tx
		// Lock the token alone so competing claims and revocations serialize.
		var token claimToken
		err := tx.InnerJoins("Credential.Participant.Event").Where(clause.Eq{Column: "digest", Value: tag}).
			Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: clause.CurrentTable}}).Take(&token).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ClaimRejected("兑换码不存在")
		}
		if err != nil {
			return err
		}
		p := token.Credential.Participant
		e := p.Event
		t := now()
		switch {
		case p.StudentID != studentID:
			return model.ClaimRejected("学号与兑换码不匹配")
		case token.Claimed != nil:
			return model.ClaimRejected("兑换码已使用")
		case token.Revoked != nil:
			return model.ClaimRejected("兑换码已撤销")
		case t < e.Starts:
			return model.ClaimRejected("尚未开始领取")
		case t >= e.Ends:
			return model.ClaimRejected("领取已截止")
		}
		if err := s.openCredentials(e.ID, p.ID, token.Credential.Sealed, &result.LoginPair); err != nil {
			return err
		}
		if !result.Complete() {
			return model.ClaimRejected("账号或密码缺失")
		}
		result.Name, result.EventName, result.EventGroup, result.Room = p.Name, e.Name, e.EventGroup, p.ExamRoom
		if err := tx.Model(&claimToken{ID: token.ID}).Updates(map[string]any{"claimed": t, "sealed_code": nil}).Error; err != nil {
			return err
		}
		return audit(tx, "领取凭据", fmt.Sprintf("赛事 #%d · 选手 #%d", e.ID, p.ID), "成功")
	})
	if err != nil {
		return model.ClaimResult{}, err
	}
	return result, nil
}

func (t *Tx) DeleteParticipant(eid, pid int64) error {
	if _, err := t.lockEvent(eid); err != nil {
		return err
	}
	result := t.tx.Where(clause.Eq{Column: "event_id", Value: eid}).Delete(&participant{}, pid)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return model.Invalid("所选记录不属于本场赛事")
	}
	return nil
}

func (t *Tx) Export(eid, pid int64) (string, error) {
	var token claimToken
	eventIDs := t.tx.Model(&event{}).Select("id").Where(&event{ID: eid}).Where(clause.Gt{Column: "ends", Value: now()})
	people := t.tx.Model(&participant{}).Select("id").Where(inQuery("event_id", eventIDs))
	err := t.tx.Clauses(forUpdate).Select("digest", "sealed_code").
		Where(map[string]any{"person_id": pid, "claimed": nil, "revoked": nil}).Where(inQuery("person_id", people)).Take(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", model.Invalid("仅能导出本场次未领取、未撤销且未过期的已签发码")
	}
	if err != nil {
		return "", err
	}
	if token.SealedCode == nil {
		return "", model.Invalid("旧版兑换码仅保存摘要，无法重新导出，请先手动换码")
	}
	return t.store.openCode(eid, pid, token.Digest, token.SealedCode)
}
func (s *Store) openCode(eid, pid int64, digest, sealed []byte) (string, error) {
	clear, err := s.codeSeal.Open(nil, nil, sealed, codeAAD(eid, pid, digest))
	if err != nil || !bytes.Equal(secure.Digest(string(clear)), digest) {
		return "", model.CorruptCode
	}
	return string(clear), nil
}
func (t *Tx) DeleteEvent(eid int64, name string) error {
	result := t.tx.Where(clause.Eq{Column: "name", Value: name}).Delete(&event{}, eid)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return model.Invalid("赛事不存在或名称不匹配")
	}
	return t.Audit("删除赛事", fmt.Sprintf("赛事 #%d", eid))
}
