package repository

import (
	"acm/internal/model"
	"acm/internal/secure"
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *Store) Events() ([]model.Event, error) {
	rows, err := s.db.Query(`SELECT e.id,e.name,e.event_group,e.starts,e.ends,count(p.id),count(t.claimed),s.interval_seconds
 FROM events e JOIN mail_schedules s ON s.event_id=e.id LEFT JOIN participants p ON p.event_id=e.id
 LEFT JOIN claim_tokens t ON t.person_id=p.id AND t.revoked IS NULL
 GROUP BY e.id,s.event_id ORDER BY e.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []model.Event{}
	for rows.Next() {
		var v model.Event
		var start, end int64
		if err = rows.Scan(&v.ID, &v.Name, &v.EventGroup, &start, &end, &v.Total, &v.Claimed, &v.MailIntervalSeconds); err != nil {
			return nil, err
		}
		v.Starts = time.UnixMilli(start).UTC()
		v.Ends = time.UnixMilli(end).UTC()
		list = append(list, v)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (t *Tx) Create(v *model.Event) error {
	return t.tx.QueryRow(`WITH added AS (
		INSERT INTO events(name,event_group,starts,ends) VALUES($1,$2,$3,$4) RETURNING id
	) INSERT INTO mail_schedules(event_id) SELECT id FROM added RETURNING event_id,interval_seconds`,
		v.Name, v.EventGroup, v.Starts.UnixMilli(), v.Ends.UnixMilli()).Scan(&v.ID, &v.MailIntervalSeconds)
}

func (t *Tx) EventForUpdate(eid int64) (model.EventDetails, error) {
	var v model.EventDetails
	var start, end int64
	err := t.tx.QueryRow(`SELECT name,event_group,starts,ends FROM events WHERE id=$1 FOR UPDATE`, eid).
		Scan(&v.Name, &v.EventGroup, &start, &end)
	if err == sql.ErrNoRows {
		return v, model.Invalid("赛事不存在")
	}
	if err != nil {
		return v, err
	}
	v.Starts = time.UnixMilli(start).UTC()
	v.Ends = time.UnixMilli(end).UTC()
	return v, nil
}

func (t *Tx) UpdateEvent(eid int64, v model.EventDetails) error {
	_, err := t.tx.Exec(`UPDATE events SET name=$1,event_group=$2,starts=$3,ends=$4 WHERE id=$5`,
		v.Name, v.EventGroup, v.Starts.UnixMilli(), v.Ends.UnixMilli(), eid)
	return err
}

func (s *Store) Participants(eid int64) ([]model.Participant, error) {
	rows, err := s.db.Query(`SELECT p.id,p.name,p.student_id,p.email,p.category,p.college,p.exam_room,t.claimed,
        CASE WHEN t.claimed IS NOT NULL THEN 'claimed'
             WHEN e.ends<=$1 THEN 'expired'
             WHEN t.revoked IS NOT NULL THEN 'revoked'
             WHEN t.id IS NULL THEN 'pending'
             ELSE 'issued' END
        FROM participants p JOIN events e ON e.id=p.event_id
        LEFT JOIN claim_tokens t ON t.id=(SELECT max(id) FROM claim_tokens WHERE person_id=p.id)
        WHERE e.id=$2 ORDER BY p.id`, now(), eid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []model.Participant{}
	for rows.Next() {
		var p model.Participant
		var claimed sql.NullInt64
		if err = rows.Scan(&p.ID, &p.Name, &p.StudentID, &p.Email, &p.Category, &p.College, &p.ExamRoom, &claimed, &p.Status); err != nil {
			return nil, err
		}
		if claimed.Valid {
			s := timestamp(claimed.Int64)
			p.ClaimedAt = &s
		}
		list = append(list, p)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) Audits(from, to *int64) ([]model.Audit, error) {
	query := "SELECT id,action,target,result,created FROM audit_logs"
	var conditions []string
	var args []any
	if from != nil {
		conditions = append(conditions, "created>=$1")
		args = append(args, *from)
	}
	if to != nil {
		conditions = append(conditions, fmt.Sprintf("created<$%d", len(args)+1))
		args = append(args, *to)
	}
	if len(conditions) != 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	rows, err := s.db.Query(query+" ORDER BY id DESC LIMIT 200", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []model.Audit{}
	for rows.Next() {
		var id, t int64
		var action, who, result string
		if err = rows.Scan(&id, &action, &who, &result, &t); err != nil {
			return nil, err
		}
		list = append(list, model.Audit{ID: id, Action: action, Target: who, Result: result, Created: timestamp(t)})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}
func (t *Tx) DeleteAudits(ids []int64) error {
	// Acquire overlapping batches in a stable order. Any missing or repeated
	// ID makes the affected count differ and the caller rolls back the batch.
	result, err := t.tx.Exec(`WITH selected AS (
		SELECT id FROM audit_logs WHERE id=ANY($1::bigint[]) ORDER BY id FOR UPDATE
	) DELETE FROM audit_logs a USING selected s WHERE a.id=s.id`, ids)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count != int64(len(ids)) {
		return model.Invalid("日志编号重复或记录已不存在")
	}
	return t.Audit("删除日志", fmt.Sprintf("%d 条", len(ids)))
}

// All administrative changes for an event acquire its row first. Claims
// operate on just one token and do not need to lock the entire event.
func (t *Tx) lockEvent(eid int64) (int64, error) {
	var end int64
	err := t.tx.QueryRow("SELECT ends FROM events WHERE id=$1 FOR UPDATE", eid).Scan(&end)
	if err == sql.ErrNoRows {
		return 0, model.Invalid("赛事不存在")
	}
	return end, err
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

// All roster writes hold the event lock. Check duplicates before writing so
// normal validation failures do not put the conflicting value in database logs.
const profileDuplicates = `EXISTS(SELECT 1 FROM participants WHERE event_id=$1 AND lower(email)=lower($2) AND id<>$4),
  EXISTS(SELECT 1 FROM participants WHERE event_id=$1 AND student_id<>'' AND student_id=$3 AND id<>$4)`

func (t *Tx) Duplicates(eid int64, profile model.Profile, username string) (bool, bool, bool, error) {
	var email, student, account bool
	err := t.tx.QueryRow(`SELECT `+profileDuplicates+`,
  EXISTS(SELECT 1 FROM credentials WHERE event_id=$1 AND account_tag=$5)`,
		eid, profile.Email, profile.StudentID, 0, t.accountTag(eid, username)).Scan(&email, &student, &account)
	return email, student, account, err
}
func (t *Tx) FillStudentID(eid, pid int64, studentID string) error {
	if _, err := t.lockEvent(eid); err != nil {
		return err
	}
	result, err := t.tx.Exec(`UPDATE participants SET student_id=$1 WHERE id=$2 AND event_id=$3 AND student_id=''
	AND NOT EXISTS(SELECT 1 FROM claim_tokens WHERE person_id=$2 AND claimed IS NOT NULL)
	AND NOT EXISTS(SELECT 1 FROM participants WHERE event_id=$3 AND student_id<>'' AND student_id=$1)`, studentID, pid, eid)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return model.Invalid("仅可为本场未领取且学号为空的选手补录，学号不得重复")
	}
	return t.Audit("补录学号", fmt.Sprintf("赛事 #%d · 选手 #%d", eid, pid))
}

func (t *Tx) EditParticipant(eid, pid int64, changes model.ProfileChanges) error {
	if _, err := t.lockEvent(eid); err != nil {
		return err
	}
	var emailTaken, studentTaken, emailChanged bool
	err := t.tx.QueryRow(`SELECT `+profileDuplicates+`,coalesce(lower(email)<>lower($2),false)
		FROM participants WHERE event_id=$1 AND id=$4`, eid, changes.Email, changes.StudentID, pid).
		Scan(&emailTaken, &studentTaken, &emailChanged)
	if err == sql.ErrNoRows {
		return model.Invalid("所选记录不属于本场赛事")
	}
	if err != nil {
		return err
	}
	if emailTaken {
		return model.Invalid("邮箱重复")
	}
	if studentTaken {
		return model.Invalid("学号重复")
	}
	_, err = t.tx.Exec(`UPDATE participants SET
		name=coalesce($3,name),student_id=coalesce($4,student_id),email=coalesce($5,email),
		category=coalesce($6,category),college=coalesce($7,college),exam_room=coalesce($8,exam_room)
		WHERE event_id=$1 AND id=$2`, eid, pid, changes.Name, changes.StudentID, changes.Email,
		changes.Category, changes.College, changes.ExamRoom)
	if err != nil {
		return err
	}
	if emailChanged {
		if err := t.changeRecipient(eid, pid); err != nil {
			return err
		}
	}
	return t.Audit("修改选手信息", fmt.Sprintf("赛事 #%d · 选手 #%d", eid, pid))
}

func (t *Tx) accountTag(eid int64, username string) []byte {
	return secure.MAC(t.store.tagKey, fmt.Sprintf("%d/%s", eid, username))
}
func binding(eid, pid int64) []byte { return []byte(fmt.Sprintf("%d/%d", eid, pid)) }

func (t *Tx) AddParticipant(eid int64, profile model.Profile, pair model.LoginPair) error {
	var pid int64
	if err := t.tx.QueryRow(`INSERT INTO participants(event_id,name,student_id,email,category,college,exam_room)
	 VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`, eid, profile.Name, profile.StudentID, profile.Email, profile.Category, profile.College, profile.ExamRoom).Scan(&pid); err != nil {
		return err
	}
	clear, err := json.Marshal(pair)
	if err != nil {
		return err
	}
	sealed := t.store.seal.Seal(nil, nil, clear, binding(eid, pid))
	_, err = t.tx.Exec("INSERT INTO credentials(person_id,event_id,account_tag,sealed) VALUES($1,$2,$3,$4)", pid, eid, t.accountTag(eid, pair.Username), sealed)
	return err
}
func (t *Tx) Recipient(eid, pid int64) (string, string, error) {
	var email, studentID string
	err := t.tx.QueryRow("SELECT email,student_id FROM participants WHERE id=$1 AND event_id=$2", pid, eid).Scan(&email, &studentID)
	if err == sql.ErrNoRows {
		return "", "", model.Invalid("所选记录不属于本场赛事")
	}
	return email, studentID, err
}
func (t *Tx) Revoke(pid int64) error {
	result, err := t.tx.Exec("UPDATE claim_tokens SET revoked=$1,sealed_code=NULL WHERE person_id=$2 AND revoked IS NULL AND claimed IS NULL", now(), pid)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return model.Invalid("仅可撤销或重发已签发且未领取的码")
	}
	return nil
}
func codeAAD(eid, pid int64, digest []byte) []byte {
	return []byte(fmt.Sprintf("code/%d/%d/%x", eid, pid, digest))
}

func (t *Tx) Issue(eid, pid int64, code string) error {
	digest := secure.Digest(code)
	sealed := t.store.codeSeal.Seal(nil, nil, []byte(code), codeAAD(eid, pid, digest))
	result, err := t.tx.Exec("INSERT INTO claim_tokens(person_id,digest,issued,sealed_code) VALUES($1,$2,$3,$4) ON CONFLICT(person_id) WHERE revoked IS NULL DO NOTHING", pid, digest, now(), sealed)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return model.Invalid("只能为待发或已撤销的选手签发新码")
	}
	return nil
}
func (s *Store) Claim(studentID string, tag []byte) (model.ClaimResult, error) {
	var result model.ClaimResult
	err := s.Transaction(func(unit *Tx) error {
		tx := unit.tx
		var pid, eid int64
		var encrypted []byte
		t := now()
		err := tx.QueryRow(`UPDATE claim_tokens t SET claimed=$1,sealed_code=NULL
			FROM participants p JOIN events e ON e.id=p.event_id
			JOIN credentials c ON c.person_id=p.id AND c.event_id=e.id
			WHERE t.digest=$2 AND t.claimed IS NULL AND t.revoked IS NULL AND t.person_id=p.id
			AND p.student_id<>'' AND p.student_id=$3 AND e.starts<=$1 AND e.ends>$1
			RETURNING p.id,e.id,c.sealed,p.name,e.name,e.event_group,p.exam_room`, t, tag, studentID).
			Scan(&pid, &eid, &encrypted, &result.Name, &result.EventName, &result.EventGroup, &result.Room)
		if err == sql.ErrNoRows {
			return model.InvalidClaim
		}
		if err != nil {
			return err
		}
		clear, err := s.seal.Open(nil, nil, encrypted, binding(eid, pid))
		if err != nil {
			return err
		}
		if err = json.Unmarshal(clear, &result.LoginPair); err != nil {
			return err
		}
		return audit(tx, "领取凭据", fmt.Sprintf("赛事 #%d · 选手 #%d", eid, pid), "成功")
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
	result, err := t.tx.Exec("DELETE FROM participants WHERE event_id=$1 AND id=$2", eid, pid)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return model.Invalid("所选记录不属于本场赛事")
	}
	return nil
}

func (t *Tx) Export(eid, pid int64) (string, error) {
	var digest, sealed []byte
	err := t.tx.QueryRow(`SELECT t.digest,t.sealed_code FROM claim_tokens t
 JOIN participants p ON p.id=t.person_id JOIN events e ON p.event_id=e.id
 WHERE t.person_id=$1 AND e.id=$2 AND t.claimed IS NULL AND t.revoked IS NULL AND e.ends>$3 FOR UPDATE OF t`, pid, eid, now()).Scan(&digest, &sealed)
	if err == sql.ErrNoRows {
		return "", model.Invalid("仅能导出本场次未领取、未撤销且未过期的已签发码")
	}
	if err != nil {
		return "", err
	}
	if sealed == nil {
		return "", model.Invalid("旧版兑换码仅保存摘要，无法重新导出，请先手动换码")
	}
	return t.store.openCode(eid, pid, digest, sealed)
}
func (s *Store) openCode(eid, pid int64, digest, sealed []byte) (string, error) {
	clear, err := s.codeSeal.Open(nil, nil, sealed, codeAAD(eid, pid, digest))
	if err != nil || !bytes.Equal(secure.Digest(string(clear)), digest) {
		return "", errors.New("兑换码密文校验失败")
	}
	return string(clear), nil
}
func (t *Tx) DeleteEvent(eid int64, name string) error {
	result, err := t.tx.Exec("DELETE FROM events WHERE id=$1 AND name=$2", eid, name)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return model.Invalid("赛事不存在或名称不匹配")
	}
	return t.Audit("删除赛事", fmt.Sprintf("赛事 #%d", eid))
}
