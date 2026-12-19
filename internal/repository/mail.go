package repository

import (
	"acm/internal/model"
	"database/sql"
	"time"
)

const mailLookback = int64(30 * 24 * time.Hour / time.Millisecond)

// Total and processed count attempts, even if a later resend supersedes a
// result. Derive cancellations from the remaining jobs so expiry, rotation
// and cascading participant deletes never leave phantom work in the queue.
const mailProgress = `SELECT s.queue_id,s.queue_total,s.processed,
 s.paused AND pending.queued>0 AS paused,pending.queued,pending.sending,
 s.queue_total-s.processed-pending.queued-pending.sending AS cancelled
 FROM mail_schedules s CROSS JOIN LATERAL (
   SELECT count(*) FILTER(WHERE j.status='queued') AS queued,
          count(*) FILTER(WHERE j.status='sending') AS sending
   FROM participants p JOIN claim_tokens c ON c.person_id=p.id
   JOIN mail_jobs j ON j.token_id=c.id
   WHERE p.event_id=s.event_id AND j.status IN ('queued','sending')
 ) pending WHERE s.event_id=$1`

func readQueue(row *sql.Row) (model.MailQueue, error) {
	var q model.MailQueue
	err := row.Scan(&q.ID, &q.Total, &q.Processed, &q.Paused, &q.Queued, &q.Sending, &q.Cancelled)
	if err == sql.ErrNoRows {
		return q, model.Invalid("赛事不存在")
	}
	return q, err
}

func (s *Store) MailProgress(eid int64) (model.MailQueue, error) {
	return readQueue(s.db.QueryRow(mailProgress, eid))
}

// Called under the event lock. Changing the membership or pausing/resuming
// invalidates prior confirmations, while normal delivery keeps the version.
func (t *Tx) saveQueue(eid int64, q model.MailQueue) error {
	_, err := t.tx.Exec(`UPDATE mail_schedules SET queue_id=nextval('mail_queue_version'),
		queue_total=$1,processed=$2,paused=$3 WHERE event_id=$4`, q.Total, q.Processed, q.Paused, eid)
	return err
}

func (t *Tx) ControlMail(eid, version int64, action string) (int, error) {
	if _, err := t.lockEvent(eid); err != nil {
		return 0, err
	}
	q, err := readQueue(t.tx.QueryRow(mailProgress, eid))
	if err != nil {
		return 0, err
	}
	if version != q.ID || q.Queued == 0 || action == "pause" && q.Paused || action == "resume" && !q.Paused {
		return 0, model.Invalid("邮件队列已变化，请刷新后重试")
	}
	if action == "cancel" {
		// Unsent first notices can be selected again. A cancelled resend keeps
		// the earlier receipt but its new job ID prevents replaying an old request.
		_, err = t.tx.Exec(`WITH pending AS (
			SELECT j.id,j.previous_status FROM participants p JOIN claim_tokens c ON c.person_id=p.id
			JOIN mail_jobs j ON j.token_id=c.id WHERE p.event_id=$1 AND j.status='queued' FOR UPDATE OF j
		), removed AS (
			DELETE FROM mail_jobs j USING pending p WHERE j.id=p.id AND p.previous_status='unsent'
		) UPDATE mail_jobs j SET status=coalesce(p.previous_status,'unknown'),
			updated=coalesce(j.previous_updated,$2),previous_status=NULL,previous_updated=NULL
			FROM pending p WHERE j.id=p.id AND p.previous_status IS DISTINCT FROM 'unsent'`, eid, now())
		if err != nil {
			return 0, err
		}
	}
	q.Paused = action == "pause"
	return q.Queued, t.saveQueue(eid, q)
}

func (t *Tx) SetMailInterval(eid int64, seconds int) error {
	result, err := t.tx.Exec("UPDATE mail_schedules SET interval_seconds=$1 WHERE event_id=$2", seconds, eid)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return model.Invalid("赛事不存在")
	}
	return nil
}

// Invalidate stale send/resend confirmations without disturbing a reserved job.
// Pending jobs read the current address at dispatch. Cancelled resends may
// restore a receipt that belongs to the previous address.
func (t *Tx) changeRecipient(eid, pid int64) error {
	_, err := t.tx.Exec(`WITH active AS (
		SELECT id FROM claim_tokens WHERE person_id=$1 AND revoked IS NULL
	), changed AS (
		UPDATE mail_schedules SET queue_id=nextval('mail_queue_version')
		WHERE event_id=$2 AND EXISTS (SELECT FROM active)
	), completed AS (
		UPDATE mail_jobs SET id=DEFAULT,previous_recipient=true,next_check=NULL
		WHERE token_id IN (SELECT id FROM active) AND status NOT IN ('queued','sending')
	) UPDATE mail_jobs SET previous_recipient=true,next_check=NULL
		WHERE token_id IN (SELECT id FROM active) AND status IN ('queued','sending')
		AND previous_status IS DISTINCT FROM 'unsent'`, pid, eid)
	return err
}

func (s *Store) MailStatuses(eid int64) (model.MailOverview, error) {
	result := model.MailOverview{Rows: []model.MailStatus{}}
	at := now()
	rows, err := s.db.Query(`WITH queue AS (`+mailProgress+`)
 SELECT queue.*,s.interval_seconds,coalesce(p.id,0),t.id,j.id,
 CASE WHEN j.previous_recipient AND j.status IN ('accepted','delivered','failed','unknown')
      THEN 'previous_address' ELSE coalesce(j.status,'unsent') END,j.updated,
 t.id IS NOT NULL AND t.claimed IS NULL AND t.sealed_code IS NOT NULL AND p.student_id<>'' AND e.ends>$2,
 coalesce(j.status='accepted' AND NOT j.previous_recipient AND j.message_id IS NOT NULL AND j.sent>$3 AND j.next_check IS DISTINCT FROM 0,false),
 coalesce(j.status='accepted' AND j.message_id IS NOT NULL AND j.sent>$3 AND j.next_check IS NOT NULL,false)
 FROM queue CROSS JOIN events e JOIN mail_schedules s ON s.event_id=e.id
 LEFT JOIN participants p ON p.event_id=e.id
 LEFT JOIN claim_tokens t ON t.person_id=p.id AND t.revoked IS NULL
 LEFT JOIN mail_jobs j ON j.token_id=t.id WHERE e.id=$1 ORDER BY p.id`, eid, at, at-mailLookback)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var row model.MailStatus
		var updated sql.NullInt64
		var pending bool
		q := &result.Queue
		if err := rows.Scan(&q.ID, &q.Total, &q.Processed, &q.Paused, &q.Queued, &q.Sending, &q.Cancelled,
			&result.MailIntervalSeconds, &row.ID, &row.TokenID, &row.JobID, &row.Status, &updated,
			&row.Eligible, &row.CanRefresh, &pending); err != nil {
			return result, err
		}
		if row.ID == 0 {
			continue
		} // Empty roster still returns the event interval.
		if updated.Valid {
			value := timestamp(updated.Int64)
			row.UpdatedAt = &value
		}
		result.PendingChecks = result.PendingChecks || pending
		result.Rows = append(result.Rows, row)
	}
	if rows.Err() == nil && result.MailIntervalSeconds == 0 {
		return result, model.Invalid("赛事不存在")
	}
	return result, rows.Err()
}

// Binding the job to a specific token prevents queued work from picking up
// a replacement code. Both initial delivery and resend compare old state.
func (t *Tx) QueueMail(eid, version int64, action string, ids, versions []int64) error {
	end, err := t.lockEvent(eid)
	if err != nil {
		return err
	}
	at := now()
	var result sql.Result
	if action == "refresh" {
		result, err = t.tx.Exec(`UPDATE mail_jobs j SET next_check=0
   FROM participants p JOIN claim_tokens c ON c.person_id=p.id
   WHERE j.token_id=c.id AND p.event_id=$1 AND p.id=ANY($2::bigint[]) AND c.revoked IS NULL
   AND j.status='accepted' AND NOT j.previous_recipient AND j.message_id IS NOT NULL AND j.sent>$3 AND j.next_check IS DISTINCT FROM 0`, eid, ids, at-mailLookback)
	} else {
		if at >= end {
			return model.Invalid("领取已截止")
		}
		q, readErr := readQueue(t.tx.QueryRow(mailProgress, eid))
		if readErr != nil {
			return readErr
		}
		if action == "send" && version != q.ID {
			return model.Invalid("邮件队列已变化，请刷新后重试")
		}
		if q.Queued+q.Sending == 0 {
			q = model.MailQueue{}
		}
		q.Total += len(ids)
		if err := t.saveQueue(eid, q); err != nil {
			return err
		}
		const selected = `WITH selected AS (
   SELECT c.id AS token_id, r.version
   FROM unnest($1::bigint[],$2::bigint[]) r(pid,version)
   JOIN participants p ON p.id=r.pid JOIN claim_tokens c ON c.person_id=p.id
   WHERE p.event_id=$3 AND p.student_id<>'' AND c.claimed IS NULL AND c.revoked IS NULL
   AND c.sealed_code IS NOT NULL ORDER BY c.id FOR UPDATE OF c
  ) `
		query := `INSERT INTO mail_jobs(token_id,status,updated,previous_status)
   SELECT token_id,'queued',$4,'unsent' FROM selected WHERE token_id=version ON CONFLICT(token_id) DO NOTHING`
		if action == "resend" {
			query = `UPDATE mail_jobs j SET id=DEFAULT,status='queued',updated=$4,previous_status=j.status,previous_updated=j.updated
    FROM selected s WHERE j.token_id=s.token_id AND j.id=s.version
    AND j.status IN ('accepted','failed','unknown','delivered')`
		}
		result, err = t.tx.Exec(selected+query, ids, versions, eid, at)
	}
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != int64(len(ids)) {
		return model.Invalid("所选记录不符合条件或状态已变化，请刷新后重试")
	}
	return nil
}

// Restore a previous receipt even if a queued resend became ineligible
// between reservation and dispatch.
const cancelIneligible = `SET status=coalesce(nullif(previous_status,'unsent'),'cancelled'),
  updated=coalesce(previous_updated,$1),previous_status=NULL,previous_updated=NULL `

// Reserve one slot from the least recently served eligible event. Its own
// jobs stay FIFO. Neither a resend nor a restart resets the event clock.
func (s *Store) TakeMail() (int64, error) {
	var id int64
	// A large revoked batch must not cost one interval per cancelled job.
	// Both parts see the same snapshot, so filter them by opposite conditions.
	const queued = ` FROM events e JOIN mail_schedules s ON s.event_id=e.id
		JOIN participants p ON p.event_id=e.id JOIN claim_tokens c ON c.person_id=p.id
		JOIN mail_jobs j ON j.token_id=c.id WHERE j.status='queued' AND `
	const valid = `(e.ends>$1 AND p.student_id<>'' AND c.claimed IS NULL AND c.revoked IS NULL AND c.sealed_code IS NOT NULL)`
	err := s.db.QueryRow(`WITH stale AS (
		SELECT j.id`+queued+` NOT `+valid+` FOR KEY SHARE OF e SKIP LOCKED FOR UPDATE OF j SKIP LOCKED
	), cancelled AS (
		UPDATE mail_jobs j `+cancelIneligible+`FROM stale WHERE j.id=stale.id
	), ready AS (
		SELECT s.event_id,j.id`+queued+valid+` AND NOT s.paused AND s.last_attempt+s.interval_seconds*1000 <= $1
		ORDER BY s.last_attempt,j.id LIMIT 1 FOR KEY SHARE OF e SKIP LOCKED FOR UPDATE OF s,c,j SKIP LOCKED
	), reserved AS (
		UPDATE mail_schedules s SET last_attempt=$1 FROM ready r
		WHERE s.event_id=r.event_id RETURNING r.id
	) UPDATE mail_jobs j SET status='sending',updated=$1 FROM reserved r
	WHERE j.id=r.id RETURNING j.id`, now()).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func (t *Tx) MailMessage(id int64) (model.Notification, error) {
	var m model.Notification
	var eid, pid, start, end int64
	var digest, sealed []byte
	err := t.tx.QueryRow(`SELECT e.id,p.id,e.starts,e.ends,p.name,p.email,e.name,c.digest,c.sealed_code
 FROM events e JOIN mail_schedules s ON s.event_id=e.id
 JOIN participants p ON p.event_id=e.id JOIN claim_tokens c ON c.person_id=p.id
 JOIN mail_jobs j ON c.id=j.token_id
 WHERE j.id=$1 AND j.status='sending' AND c.revoked IS NULL AND c.claimed IS NULL
 AND c.sealed_code IS NOT NULL AND p.student_id<>'' FOR KEY SHARE OF e FOR SHARE OF p FOR UPDATE OF s,c,j`, id).Scan(&eid, &pid, &start, &end, &m.Name, &m.To, &m.Event, &digest, &sealed)
	if err == sql.ErrNoRows || err == nil && end <= now() {
		return m, model.InvalidClaim
	}
	if err != nil {
		return m, err
	}
	m.Starts, m.Ends = time.UnixMilli(start), time.UnixMilli(end)
	m.Code, err = t.store.openCode(eid, pid, digest, sealed)
	return m, err
}

func (t *Tx) FinishMail(id int64, status, messageID string, sent int64) error {
	if status == model.MailCancelled {
		_, err := t.tx.Exec(`UPDATE mail_jobs `+cancelIneligible+`WHERE id=$2 AND status='sending'`, now(), id)
		return err
	}
	// A reservation may have waited for a lock. Count from the actual start
	// of the provider request, including rejected and ambiguous requests.
	if _, err := t.tx.Exec(`UPDATE mail_schedules s SET last_attempt=greatest(s.last_attempt,$1),processed=s.processed+1
			FROM participants p JOIN claim_tokens c ON c.person_id=p.id JOIN mail_jobs j ON c.id=j.token_id
			WHERE j.id=$2 AND s.event_id=p.event_id`, sent, id); err != nil {
		return err
	}
	var next *int64
	if status == model.MailAccepted {
		check := now() + 30000
		next = &check
	}
	result, err := t.tx.Exec(`UPDATE mail_jobs SET status=$1,message_id=nullif($2,''),sent=$3,updated=$4,next_check=$5,
 previous_status=NULL,previous_updated=NULL,previous_recipient=false,checks=0
 WHERE id=$6 AND status='sending'`, status, messageID, sent, now(), next, id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return sql.ErrNoRows
	}
	return nil
}

// If a request was interrupted its true dispatch time is unknown. Reserve
// one full interval on recovery; never requeue an ambiguous delivery.
func recoverMail(db executor, cutoff int64) error {
	_, err := db.Exec(`WITH interrupted AS (
		SELECT s.event_id,j.id FROM events e JOIN mail_schedules s ON s.event_id=e.id
		JOIN participants p ON p.event_id=s.event_id
		JOIN claim_tokens c ON c.person_id=p.id JOIN mail_jobs j ON j.token_id=c.id
		WHERE j.status='sending' AND ($2::bigint=0 OR j.updated<$2) FOR KEY SHARE OF e SKIP LOCKED FOR UPDATE OF s,c,j SKIP LOCKED
	), reset AS (
		UPDATE mail_schedules s SET last_attempt=$1,processed=s.processed+i.n
		FROM (SELECT event_id,count(*) n FROM interrupted GROUP BY event_id) i WHERE s.event_id=i.event_id
	) UPDATE mail_jobs j SET status='unknown',updated=$1,previous_status=NULL,previous_updated=NULL,
		sent=NULL,message_id=NULL,next_check=NULL,checks=0 FROM interrupted i WHERE j.id=i.id`, now(), cutoff)
	return err
}
func (s *Store) RecoverMail() error { return recoverMail(s.db, now()-60000) }

type MailCheck struct {
	ID, Sent         int64
	MessageID, Email string
	Checks           int
}

func (s *Store) NextMailCheck() (MailCheck, error) {
	var check MailCheck
	at := now()
	err := s.db.QueryRow(`SELECT j.id,j.sent,j.message_id,p.email,j.checks FROM mail_jobs j
 JOIN claim_tokens c ON c.id=j.token_id JOIN participants p ON p.id=c.person_id
 WHERE j.status='accepted' AND j.next_check<=$1 AND j.sent>$2 AND c.revoked IS NULL
 ORDER BY j.next_check,j.id LIMIT 1`, at, at-mailLookback).Scan(&check.ID, &check.Sent, &check.MessageID, &check.Email, &check.Checks)
	if err == sql.ErrNoRows {
		return MailCheck{}, nil
	}
	return check, err
}

func (s *Store) ApplyMailCheck(check MailCheck, status string, next *int64) error {
	_, err := s.db.Exec(`UPDATE mail_jobs SET status=$1,updated=$2,next_check=$3,checks=checks+1
 WHERE id=$4 AND message_id=$5 AND status='accepted'`, status, now(), next, check.ID, check.MessageID)
	return err
}
