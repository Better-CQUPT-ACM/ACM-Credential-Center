package repository

import (
	"acm/internal/model"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const mailLookback = int64(30 * 24 * time.Hour / time.Millisecond)
const mailChanged = model.Invalid("所选记录不符合条件或状态已变化，请刷新后重试")
const queueChanged = model.Invalid("邮件队列已变化，请刷新后重试")

var mailSkip = clause.Locking{Strength: clause.LockingStrengthUpdate, Options: clause.LockingOptionsSkipLocked}

func eventParticipants(db *gorm.DB, eid int64) *gorm.DB {
	return db.Model(&participant{}).Where(&participant{EventID: eid})
}

func eventTokens(db *gorm.DB, eid int64) *gorm.DB {
	return db.Model(&claimToken{}).Where(inQuery("person_id", eventParticipants(db, eid).Select("id")))
}

func eligibleTokens(db *gorm.DB, eid int64) *gorm.DB {
	people := eventParticipants(db, eid).Select("id").Not(map[string]any{"student_id": ""})
	return db.Model(&claimToken{}).Where(inQuery("person_id", people)).
		Where(map[string]any{"claimed": nil, "revoked": nil}).Not(map[string]any{"sealed_code": nil})
}

func eventJobs(db *gorm.DB, eid int64, status string) *gorm.DB {
	return db.Model(&mailJob{}).Where(&mailJob{Status: status}).
		Where(inQuery("person_id", eventParticipants(db, eid).Select("id")))
}

// Exclude historical codes after rotation, while keeping tokenless notices.
func currentDelivery(db *gorm.DB) clause.Expression {
	active := db.Model(&claimToken{}).Select("id").Where(map[string]any{"revoked": nil})
	return clause.Or(clause.Eq{Column: "token_id", Value: nil}, inQuery("token_id", active))
}

func currentJobs(db *gorm.DB, eid int64, kind string) *gorm.DB {
	if kind == model.MailClaim {
		return eventJobs(db, eid, "").Where(&mailJob{Kind: kind}).Where(currentDelivery(db))
	}
	return db.Model(&mailJob{}).Where(&mailJob{Kind: kind}).
		Where(inQuery("person_id", mailEntries(db, eid, kind).Select("person_id")))
}

// A token may have been revoked or its participant deleted after enqueueing.
// Count only jobs still pending, retaining completed attempts across resends.
func readQueue(db *gorm.DB, eid int64) (model.MailQueue, mailSchedule, error) {
	var q model.MailQueue
	var schedule mailSchedule
	err := db.InnerJoins("Event").Where(&mailSchedule{EventID: eid}).Take(&schedule).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return q, schedule, model.Invalid("赛事不存在")
	}
	if err != nil {
		return q, schedule, err
	}
	q.ID, q.Total, q.Processed = schedule.QueueID, schedule.QueueTotal, schedule.Processed
	var queued, sending int64
	if err := eventJobs(db, eid, model.MailQueued).Count(&queued).Error; err != nil {
		return q, schedule, err
	}
	if err := eventJobs(db, eid, model.MailSending).Count(&sending).Error; err != nil {
		return q, schedule, err
	}
	q.Queued, q.Sending = int(queued), int(sending)
	q.Paused = schedule.Paused && q.Queued > 0
	q.Cancelled = q.Total - q.Processed - q.Queued - q.Sending
	return q, schedule, nil
}

func (s *Store) MailProgress(eid int64) (model.MailQueue, error) {
	var q model.MailQueue
	err := s.snapshot(func(db *gorm.DB) error {
		var err error
		q, _, err = readQueue(db, eid)
		return err
	})
	return q, err
}

// Administrative callers hold the event lock before changing membership or control state.
func (t *Tx) saveQueue(eid int64, q model.MailQueue) error {
	version, err := nextQueueID(t.tx)
	if err != nil {
		return err
	}
	return t.tx.Model(&mailSchedule{EventID: eid}).Updates(map[string]any{
		"queue_id": version, "queue_total": q.Total, "processed": q.Processed, "paused": q.Paused,
	}).Error
}

func (t *Tx) ControlMail(eid, version int64, action string) (int, error) {
	if _, err := t.lockEvent(eid); err != nil {
		return 0, err
	}
	q, _, err := readQueue(t.tx, eid)
	if err != nil {
		return 0, err
	}
	if version != q.ID || q.Queued == 0 || action == "pause" && q.Paused || action == "resume" && !q.Paused {
		return 0, queueChanged
	}
	if action == "cancel" {
		if err := cancelJobs(t.tx, eventJobs(t.tx, eid, model.MailQueued), true); err != nil {
			return 0, err
		}
	}
	q.Paused = action == "pause"
	return q.Queued, t.saveQueue(eid, q)
}

func (t *Tx) SetMailInterval(eid int64, seconds int) error {
	result := t.tx.Model(&mailSchedule{EventID: eid}).Update("interval_seconds", seconds)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return model.Invalid("赛事不存在")
	}
	return nil
}

// Changing address invalidates outstanding send/resend confirmations. An
// already reserved job keeps its ID and reads the new recipient at dispatch.
func (t *Tx) changeRecipient(eid, pid int64) error {
	version, err := nextQueueID(t.tx)
	if err != nil {
		return err
	}
	if err = t.tx.Model(&mailSchedule{EventID: eid}).Update("queue_id", version).Error; err != nil {
		return err
	}
	var jobs []mailJob
	if err := t.tx.Clauses(forUpdate).Where(&mailJob{PersonID: pid}).Where(currentDelivery(t.tx)).Find(&jobs).Error; err != nil {
		return err
	}
	for _, job := range jobs {
		if job.PreviousStatus != nil && *job.PreviousStatus == "unsent" {
			continue
		}
		if job.Status == model.MailQueued || job.Status == model.MailSending {
			if err := t.tx.Model(&job).Updates(map[string]any{"previous_recipient": true, "next_check": nil}).Error; err != nil {
				return err
			}
			continue
		}
		if err := t.tx.Delete(&job).Error; err != nil {
			return err
		}
		job.ID, job.PreviousRecipient, job.NextCheck = 0, true, nil
		if err := t.tx.Omit(clause.Associations).Create(&job).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) MailStatuses(eid int64, kind string) (model.MailOverview, error) {
	result := model.MailOverview{Kind: kind}
	// Read queue counters and individual jobs from the same committed snapshot.
	err := s.snapshot(func(db *gorm.DB) error {
		q, schedule, err := readQueue(db, eid)
		if err != nil {
			return err
		}
		result.Queue, result.MailIntervalSeconds = q, schedule.IntervalSeconds
		var people []participant
		tokenByPerson := make(map[int64]claimToken)
		var entries []mailEntry
		if kind == model.MailClaim {
			if err := eventParticipants(db, eid).Select("id", "student_id").Order("id").Find(&people).Error; err != nil {
				return err
			}
			var tokens []claimToken
			active := eventTokens(db, eid).Where(map[string]any{"revoked": nil})
			if err := active.Select("id", "person_id", "claimed", "sealed_code").Find(&tokens).Error; err != nil {
				return err
			}
			for _, token := range tokens {
				tokenByPerson[token.PersonID] = token
			}
		} else if err := mailEntries(db, eid, kind).Order("person_id").Find(&entries).Error; err != nil {
			return err
		}
		var jobs []mailJob
		if err := currentJobs(db, eid, kind).Find(&jobs).Error; err != nil {
			return err
		}
		byRecipient := make(map[int64]mailJob, len(jobs))
		for _, job := range jobs {
			byRecipient[job.PersonID] = job
		}
		at := now()
		result.Rows = make([]model.MailStatus, 0, len(people)+len(entries))
		for _, p := range people {
			token, ok := tokenByPerson[p.ID]
			row := model.MailStatus{ID: p.ID, Eligible: ok && token.Claimed == nil && token.SealedCode != nil && p.StudentID != "" && schedule.Event.Ends > at}
			if ok {
				row.TokenID = &token.ID
			}
			result.Rows = append(result.Rows, row)
		}
		for _, entry := range entries {
			result.Rows = append(result.Rows, model.MailStatus{ID: entry.PersonID, EntryID: &entry.ID, Detail: entry.Detail, Eligible: true})
		}
		for i := range result.Rows {
			row := &result.Rows[i]
			row.Status = "unsent"
			job, ok := byRecipient[row.ID]
			if !ok {
				continue
			}
			row.JobID, row.Status, row.UpdatedAt = &job.ID, job.Status, new(timestamp(job.Updated))
			if job.Detail != row.Detail {
				row.SentDetail = job.Detail
			}
			if job.PreviousRecipient && resendable(job.Status) {
				row.Status = "previous_address"
			}
			if job.Status == model.MailAccepted && job.MessageID != nil && job.Sent != nil && *job.Sent > at-mailLookback {
				row.CanRefresh = !job.PreviousRecipient && (job.NextCheck == nil || *job.NextCheck != 0)
				result.PendingChecks = result.PendingChecks || job.NextCheck != nil
			}
		}
		return nil
	})
	return result, err
}

func resendable(status string) bool {
	return status == model.MailAccepted || status == model.MailFailed || status == model.MailUnknown || status == model.MailDelivered
}

// Lock in database order. Match details and confirmed versions by participant
// ID so a reordered selection never changes who receives an award.
func (t *Tx) mailRecipients(eid int64, kind string, r model.MailRequest) ([]mailJob, error) {
	recipients := make([]mailJob, 0, len(r.IDs))
	if kind == model.MailClaim {
		var tokens []claimToken
		if err := eligibleTokens(t.tx, eid).Select("id", "person_id").Where(clause.Eq{Column: "person_id", Value: r.IDs}).
			Order("id").Clauses(forUpdate).Find(&tokens).Error; err != nil {
			return nil, err
		}
		for _, token := range tokens {
			recipients = append(recipients, mailJob{PersonID: token.PersonID, TokenID: &token.ID, Kind: kind})
		}
	} else {
		entries, err := t.selectedEntries(eid, kind, r)
		if err != nil {
			return nil, err
		}
		for _, id := range r.IDs {
			recipients = append(recipients, mailJob{PersonID: id, Kind: kind, Detail: entries[id].Detail})
		}
	}
	if len(recipients) != len(r.IDs) {
		return nil, mailChanged
	}
	return recipients, nil
}

func (t *Tx) QueueMail(eid int64, kind, action string, r model.MailRequest) error {
	end, err := t.lockEvent(eid)
	if err != nil {
		return err
	}
	at := now()
	if action == "refresh" {
		result := currentJobs(t.tx, eid, kind).Where(clause.Eq{Column: "person_id", Value: r.IDs}).
			Where(map[string]any{"status": model.MailAccepted, "previous_recipient": false}).
			Not(map[string]any{"message_id": nil}).Where(clause.Gt{Column: "sent", Value: at - mailLookback}).
			Where(clause.Or(clause.Eq{Column: "next_check", Value: nil}, clause.Neq{Column: "next_check", Value: 0})).Update("next_check", 0)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != int64(len(r.IDs)) {
			return mailChanged
		}
		return nil
	}
	if kind == model.MailClaim && at >= end {
		return model.Invalid("领取已截止")
	}
	q, _, err := readQueue(t.tx, eid)
	if err != nil {
		return err
	}
	if action == "send" && r.QueueID != q.ID {
		return queueChanged
	}
	jobs, err := t.mailRecipients(eid, kind, r)
	if err != nil {
		return err
	}
	indices := make(map[int64]int, len(r.IDs))
	for i, id := range r.IDs {
		indices[id] = i
	}
	previous := make(map[int64]mailJob)
	if action == "resend" {
		var stored []mailJob
		if err := currentJobs(t.tx, eid, kind).Where(clause.Eq{Column: "id", Value: r.JobIDs}).
			Order("id").Clauses(forUpdate).Find(&stored).Error; err != nil {
			return err
		}
		for _, old := range stored {
			previous[old.PersonID] = old
		}
	}
	for i := range jobs {
		job := &jobs[i]
		pos := indices[job.PersonID]
		if action == "resend" {
			old := previous[job.PersonID]
			if old.ID != r.JobIDs[pos] || !resendable(old.Status) {
				return mailChanged
			}
			detail := job.Detail
			*job = old
			job.Detail = detail
			job.PreviousStatus, job.PreviousUpdated = new(old.Status), new(old.Updated)
			job.PreviousDetail = new(old.Detail)
		} else {
			if kind == model.MailClaim && *job.TokenID != r.TokenIDs[pos] {
				return mailChanged
			}
			job.PreviousStatus = new("unsent")
		}
		job.ID, job.Status, job.Updated = 0, model.MailQueued, at
	}
	if action == "resend" {
		if err := t.tx.Delete(&mailJob{}, r.JobIDs).Error; err != nil {
			return err
		}
	}
	result := t.tx.Omit(clause.Associations).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&jobs, 500)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != int64(len(r.IDs)) {
		return mailChanged
	}
	if q.Queued+q.Sending == 0 {
		q = model.MailQueue{}
	}
	q.Total += len(r.IDs)
	return t.saveQueue(eid, q)
}

// Preserve the earlier receipt on a cancelled resend. A manual cancellation
// removes first notices so that the administrator can select them again.
func cancelJobs(db, scope *gorm.DB, manual bool) error {
	var jobs []mailJob
	at := now()
	return scope.Select("id", "previous_status", "previous_updated").Clauses(forUpdate).FindInBatches(&jobs, 500, func(_ *gorm.DB, _ int) error {
		type outcome struct {
			status      string
			restoreTime bool
		}
		groups := make(map[outcome][]int64)
		var remove []int64
		for _, j := range jobs {
			status := model.MailCancelled
			switch {
			case j.PreviousStatus == nil && manual:
				// Pre-upgrade jobs have no record of the prior delivery.
				status = model.MailUnknown
			case j.PreviousStatus != nil && *j.PreviousStatus != "unsent":
				status = *j.PreviousStatus
			case manual:
				remove = append(remove, j.ID)
				continue
			}
			key := outcome{status, j.PreviousUpdated != nil}
			groups[key] = append(groups[key], j.ID)
		}
		if len(remove) > 0 {
			if err := db.Delete(&mailJob{}, remove).Error; err != nil {
				return err
			}
		}
		for key, ids := range groups {
			var updated any = at
			if key.restoreTime {
				updated = clause.Column{Name: "previous_updated"}
			}
			if err := db.Model(&mailJob{}).Where(clause.Eq{Column: "id", Value: ids}).Updates(map[string]any{
				"status": key.status, "updated": updated, "previous_status": nil, "previous_updated": nil,
				"detail": gorm.Expr("COALESCE(previous_detail, detail)"), "previous_detail": nil,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	}).Error
}

func jobEventIDs(db, jobs *gorm.DB) *gorm.DB {
	return db.Model(&participant{}).Select("event_id").Where(inQuery("id", jobs.Select("person_id")))
}

func jobSchedules(db, jobs *gorm.DB) *gorm.DB {
	return db.Model(&mailSchedule{}).InnerJoins("Event").Where(inQuery("event_id", jobEventIDs(db, jobs)))
}

// Reserve one slot from the least recently served eligible event, breaking
// ties in FIFO order. Remove stale jobs even when an event is cooling down.
func (s *Store) TakeMail(kinds ...string) (int64, error) {
	var id int64
	err := s.db.Transaction(func(db *gorm.DB) error {
		at := now()
		var schedules []mailSchedule
		queued := db.Model(&mailJob{}).Where(&mailJob{Status: model.MailQueued})
		if len(kinds) > 0 {
			queued = queued.Where(clause.Eq{Column: "kind", Value: kinds})
		}
		if err := jobSchedules(db, queued).Clauses(mailSkip).Order("last_attempt").Order("event_id").Find(&schedules).Error; err != nil {
			return err
		}
		var chosen mailSchedule
		for _, schedule := range schedules {
			eid := schedule.EventID
			stale := eventJobs(db, eid, model.MailQueued).Where(&mailJob{Kind: model.MailClaim})
			if schedule.Event.Ends > at {
				stale = stale.Not(inQuery("token_id", eligibleTokens(db, eid).Select("id")))
			}
			if err := cancelJobs(db, stale, false); err != nil {
				return err
			}
			if schedule.Paused || schedule.LastAttempt+int64(schedule.IntervalSeconds)*1000 > at ||
				id != 0 && schedule.LastAttempt > chosen.LastAttempt {
				continue
			}
			var job mailJob
			err := queued.Session(&gorm.Session{}).Select("id").
				Where(inQuery("person_id", eventParticipants(db, eid).Select("id"))).
				Clauses(mailSkip).Order("id").Limit(1).Find(&job).Error
			if err != nil {
				return err
			}
			if job.ID != 0 && (id == 0 || job.ID < id) {
				id, chosen = job.ID, schedule
			}
		}
		if id == 0 {
			return nil
		}
		if err := db.Model(&mailSchedule{EventID: chosen.EventID}).Update("last_attempt", at).Error; err != nil {
			return err
		}
		return db.Model(&mailJob{ID: id}).Updates(map[string]any{"status": model.MailSending, "updated": at}).Error
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func sendingSchedule(db *gorm.DB, id int64) (mailSchedule, error) {
	// Match the lock order used by queue controls and recipient changes.
	jobs := db.Model(&mailJob{}).Where(&mailJob{ID: id, Status: model.MailSending})
	var e event
	if err := db.Clauses(forUpdate).Where(inQuery("id", jobEventIDs(db, jobs))).Take(&e).Error; err != nil {
		return mailSchedule{}, err
	}
	var schedule mailSchedule
	err := db.Clauses(forUpdate).Take(&schedule, e.ID).Error
	schedule.Event = &e
	return schedule, err
}

func (t *Tx) MailMessage(id int64) (model.Notification, error) {
	var m model.Notification
	schedule, err := sendingSchedule(t.tx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return m, model.InvalidClaim
	}
	if err != nil {
		return m, err
	}
	var job mailJob
	err = t.tx.InnerJoins("Person").Clauses(forUpdate).
		Where(&mailJob{ID: id, Status: model.MailSending}).Take(&job).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return m, model.InvalidClaim
	}
	if err != nil {
		return m, err
	}
	p, e := job.Person, schedule.Event
	m.Name, m.To, m.Event = p.Name, p.Email, e.Name
	m.Kind, m.Detail = job.Kind, job.Detail
	if job.Kind != model.MailClaim {
		return m, nil
	}
	var token claimToken
	err = t.tx.Clauses(forUpdate).Where(&claimToken{ID: *job.TokenID, PersonID: p.ID}).Take(&token).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return m, model.InvalidClaim
	}
	if err != nil {
		return m, err
	}
	if token.Revoked != nil || token.Claimed != nil || token.SealedCode == nil || p.StudentID == "" || e.Ends <= now() {
		return m, model.InvalidClaim
	}
	m.Starts, m.Ends = time.UnixMilli(e.Starts), time.UnixMilli(e.Ends)
	m.Code, err = t.store.openCode(e.ID, p.ID, token.Digest, token.SealedCode)
	return m, err
}

func (t *Tx) FinishMail(id int64, status, messageID string, sent int64) error {
	jobs := t.tx.Model(&mailJob{}).Where(&mailJob{ID: id, Status: model.MailSending})
	if status == model.MailCancelled {
		return cancelJobs(t.tx, jobs, false)
	}
	// Count the actual start time, including rejected and ambiguous requests.
	schedule, err := sendingSchedule(t.tx, id)
	if err != nil {
		return err
	}
	if err = t.tx.Model(&mailSchedule{EventID: schedule.EventID}).Updates(map[string]any{
		"last_attempt": max(schedule.LastAttempt, sent), "processed": schedule.Processed + 1,
	}).Error; err != nil {
		return err
	}
	var next *int64
	at := now()
	if status == model.MailAccepted {
		next = new(at + 30000)
	}
	var receipt *string
	if messageID != "" {
		receipt = &messageID
	}
	result := jobs.Updates(map[string]any{
		"status": status, "message_id": receipt, "sent": sent, "updated": at, "next_check": next,
		"previous_status": nil, "previous_updated": nil, "previous_detail": nil, "previous_recipient": false, "checks": 0,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// An interrupted provider request has an unknown result. Reserve one full
// interval on recovery and never requeue a possibly delivered notification.
func recoverMail(db *gorm.DB, cutoff int64) error {
	at := now()
	interrupted := func(query *gorm.DB) *gorm.DB {
		if cutoff != 0 {
			query = query.Where(clause.Lt{Column: "updated", Value: cutoff})
		}
		return query
	}
	jobs := interrupted(db.Model(&mailJob{}).Where(&mailJob{Status: model.MailSending}))
	var schedules []mailSchedule
	if err := jobSchedules(db, jobs).Clauses(mailSkip).Order("event_id").Find(&schedules).Error; err != nil {
		return err
	}
	for _, schedule := range schedules {
		result := interrupted(eventJobs(db, schedule.EventID, model.MailSending)).Updates(map[string]any{
			"status": model.MailUnknown, "updated": at, "previous_status": nil, "previous_updated": nil, "previous_detail": nil,
			"sent": nil, "message_id": nil, "next_check": nil, "checks": 0,
		})
		if result.Error != nil {
			return result.Error
		}
		if err := db.Model(&mailSchedule{EventID: schedule.EventID}).Updates(map[string]any{
			"last_attempt": at, "processed": schedule.Processed + int(result.RowsAffected),
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) RecoverMail() error {
	return s.db.Transaction(func(db *gorm.DB) error { return recoverMail(db, now()-60000) })
}

type MailCheck struct {
	ID, Sent         int64
	MessageID, Email string
	Checks           int
}

func (s *Store) NextMailCheck() (MailCheck, error) {
	var job mailJob
	at := now()
	result := s.db.InnerJoins("Person", s.db.Select("id", "email")).
		Where(&mailJob{Status: model.MailAccepted}).Where(clause.Lte{Column: "next_check", Value: at}).Where(clause.Gt{Column: "sent", Value: at - mailLookback}).
		Not(map[string]any{"message_id": nil}).Where(currentDelivery(s.db)).
		Order("next_check").Order("mail_jobs.id").Limit(1).Find(&job)
	if result.Error != nil || result.RowsAffected == 0 {
		return MailCheck{}, result.Error
	}
	return MailCheck{ID: job.ID, Sent: *job.Sent, MessageID: *job.MessageID, Email: job.Person.Email, Checks: job.Checks}, nil
}

func (s *Store) ApplyMailCheck(check MailCheck, status string, next *int64) error {
	return s.db.Transaction(func(db *gorm.DB) error {
		var job mailJob
		result := db.Clauses(forUpdate).Select("id", "checks").
			Where(&mailJob{ID: check.ID, Status: model.MailAccepted, MessageID: &check.MessageID}).Find(&job)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		return db.Model(&job).Updates(map[string]any{
			"status": status, "updated": now(), "next_check": next, "checks": job.Checks + 1,
		}).Error
	})
}
