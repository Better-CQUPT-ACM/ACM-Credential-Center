package repository

import (
	"acm/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type session struct {
	Digest  []byte `gorm:"primaryKey"`
	CSRF    string `gorm:"not null"`
	Created int64  `gorm:"not null"`
	Seen    int64  `gorm:"not null"` // Older databases require this column. Expiry uses Created only.
}

type event struct {
	ID         int64  `gorm:"primaryKey"`
	Name       string `gorm:"type:text COLLATE \"C\";not null"`
	Starts     int64  `gorm:"not null"`
	Ends       int64  `gorm:"not null;check:events_check,ends > starts"`
	EventGroup string `gorm:"not null;default:''"`
}

type participant struct {
	ID        int64  `gorm:"primaryKey;uniqueIndex:participants_id_event_id_key"`
	EventID   int64  `gorm:"not null;uniqueIndex:participants_id_event_id_key;uniqueIndex:one_student_per_event,where:student_id <> ''"`
	Email     string `gorm:"not null"`
	Name      string `gorm:"not null;default:''"`
	StudentID string `gorm:"type:text COLLATE \"C\";not null;default:'';uniqueIndex:one_student_per_event"`
	Category  string `gorm:"not null;default:''"`
	College   string `gorm:"not null;default:''"`
	ExamRoom  string `gorm:"not null;default:''"`
	Event     *event `gorm:"constraint:participants_event_id_fkey,OnDelete:CASCADE"`
}

type credential struct {
	PersonID    int64        `gorm:"primaryKey;autoIncrement:false"`
	EventID     int64        `gorm:"not null;index:credential_accounts,where:account_tag IS NOT NULL"`
	AccountTag  []byte       `gorm:"index:credential_accounts"`
	Sealed      []byte       `gorm:"not null"`
	HasPassword bool         `gorm:"not null;default:true"`
	Revision    int          `gorm:"size:32;not null;default:1"`
	Participant *participant `gorm:"foreignKey:PersonID,EventID;references:ID,EventID;constraint:credentials_person_id_event_id_fkey,OnDelete:CASCADE"`
}

type claimToken struct {
	ID         int64  `gorm:"primaryKey;index:person_tokens,priority:2,sort:desc"`
	PersonID   int64  `gorm:"not null;uniqueIndex:one_token,where:revoked IS NULL;index:person_tokens,priority:1"`
	Digest     []byte `gorm:"not null;unique"`
	SealedCode []byte
	Issued     int64 `gorm:"not null"`
	Claimed    *int64
	Revoked    *int64      `gorm:"check:claim_tokens_check,claimed IS NULL OR revoked IS NULL"`
	Credential *credential `gorm:"belongsTo:Credential;foreignKey:PersonID;references:PersonID;constraint:claim_tokens_person_id_fkey,OnDelete:CASCADE"`
}

type mailSettings struct {
	ID                  int16 `gorm:"primaryKey;autoIncrement:false;check:mail_settings_singleton,id=1"`
	model.MailTemplates `gorm:"embedded"`
}

type mailEntry struct {
	ID       int64        `gorm:"primaryKey"`
	PersonID int64        `gorm:"not null;uniqueIndex:one_mail_entry"`
	Kind     string       `gorm:"not null;uniqueIndex:one_mail_entry;check:mail_entry_kind,kind IN ('promotion','award')"`
	Detail   string       `gorm:"not null"`
	Person   *participant `gorm:"constraint:OnDelete:CASCADE"`
}

type mailJob struct {
	ID                int64  `gorm:"primaryKey;index:mail_pending,where:status='queued';index:mail_check,priority:2"`
	PersonID          int64  `gorm:"not null;index;uniqueIndex:one_result_mail,where:token_id IS NULL"`
	TokenID           *int64 `gorm:"unique"`
	Kind              string `gorm:"not null;default:'claim';uniqueIndex:one_result_mail;check:mail_jobs_kind_check,(kind='claim' AND token_id IS NOT NULL AND detail='') OR (kind IN ('promotion','award') AND token_id IS NULL AND detail<>'')"`
	Detail            string `gorm:"not null;default:''"`
	PreviousDetail    *string
	Status            string `gorm:"not null;check:mail_jobs_status_check,status IN ('queued','sending','accepted','delivered','failed','unknown','cancelled')"`
	Updated           int64  `gorm:"not null"`
	Sent              *int64
	MessageID         *string
	NextCheck         *int64 `gorm:"index:mail_check,priority:1,where:status='accepted' AND next_check IS NOT NULL"`
	Checks            int    `gorm:"size:32;not null;default:0"`
	PreviousStatus    *string
	PreviousUpdated   *int64
	PreviousRecipient bool         `gorm:"not null;default:false"`
	Person            *participant `gorm:"constraint:mail_jobs_person_id_fkey,OnDelete:CASCADE"`
	Token             *claimToken  `gorm:"constraint:mail_jobs_token_id_fkey,OnDelete:CASCADE"`
}

type mailSchedule struct {
	EventID         int64  `gorm:"primaryKey;autoIncrement:false"`
	IntervalSeconds int    `gorm:"size:32;not null;default:3;check:mail_schedules_interval_seconds_check,interval_seconds BETWEEN 1 AND 3600"`
	LastAttempt     int64  `gorm:"not null;default:0"`
	QueueID         int64  `gorm:"not null;default:0"`
	QueueTotal      int    `gorm:"not null;default:0"`
	Processed       int    `gorm:"not null;default:0"`
	Paused          bool   `gorm:"not null;default:false"`
	Event           *event `gorm:"constraint:mail_schedules_event_id_fkey,OnDelete:CASCADE"`
}

type mailQueueVersion struct {
	ID    int64 `gorm:"primaryKey;autoIncrement:false"`
	Value int64 `gorm:"not null"`
}

type auditLog struct {
	ID      int64  `gorm:"primaryKey"`
	Action  string `gorm:"not null"`
	Target  string `gorm:"not null"`
	Result  string `gorm:"not null"`
	Created int64  `gorm:"not null;index:audit_created"`
}

type keyCheck struct {
	ID     int16  `gorm:"primaryKey;size:32;autoIncrement:false;check:key_check_id_check,id=1"`
	Digest []byte `gorm:"not null"`
}

func (keyCheck) TableName() string { return "key_check" }

func migrate(db *gorm.DB) error {
	// Older jobs only reference a claim token. Populate its owner before
	// AutoMigrate adds the required participant FK and allows tokenless jobs.
	m := db.Migrator()
	if m.HasTable(&mailJob{}) && !m.HasColumn(&mailJob{}, "PersonID") {
		if err := db.Table("mail_jobs").Migrator().AddColumn(&struct{ PersonID int64 }{}, "PersonID"); err != nil {
			return err
		}
		owner := db.Model(&claimToken{}).Select("person_id").Where(clause.Eq{Column: "id", Value: clause.Column{Table: "mail_jobs", Name: "token_id"}})
		if err := db.Model(&mailJob{}).Where(map[string]any{"person_id": nil}).Update("person_id", owner).Error; err != nil {
			return err
		}
	}
	createLists := !m.HasTable(&mailEntry{})
	if err := db.AutoMigrate(&session{}, &event{}, &participant{}, &credential{}, &claimToken{},
		&mailJob{}, &mailEntry{}, &mailSettings{}, &mailSchedule{}, &mailQueueVersion{}, &auditLog{}, &keyCheck{}); err != nil {
		return err
	}

	// Only student IDs identify participants within an event. AutoMigrate
	// deliberately keeps obsolete constraints and standalone indexes.
	for _, old := range []struct {
		table any
		name  string
	}{
		{&participant{}, "one_email_per_event"},
		{&credential{}, "credentials_event_id_account_tag_key"},
	} {
		if m.HasConstraint(old.table, old.name) {
			if err := m.DropConstraint(old.table, old.name); err != nil {
				return err
			}
		} else if m.HasIndex(old.table, old.name) {
			if err := m.DropIndex(old.table, old.name); err != nil {
				return err
			}
		}
	}
	return migrateMail(db, createLists)
}

func migrateMail(db *gorm.DB, createLists bool) error {
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&mailSettings{ID: 1}).Error; err != nil {
		return err
	}
	// Preserve notices created before lists could be prepared separately.
	if createLists {
		var jobs []mailJob
		if err := db.Where(map[string]any{"token_id": nil}).FindInBatches(&jobs, 500, func(_ *gorm.DB, _ int) error {
			entries := make([]mailEntry, len(jobs))
			for i, job := range jobs {
				entries[i] = mailEntry{Kind: job.Kind, PersonID: job.PersonID, Detail: job.Detail}
			}
			return db.Create(&entries).Error
		}).Error; err != nil {
			return err
		}
	}
	// Carry the last dispatch time forward only for events without a schedule.
	var missing []int64
	scheduled := db.Model(&mailSchedule{}).Select("event_id")
	if err := db.Model(&event{}).Not(inQuery("id", scheduled)).Pluck("id", &missing).Error; err != nil {
		return err
	}
	for _, eid := range missing {
		schedule := mailSchedule{EventID: eid}
		if err := eventJobs(db, eid, "").Not(map[string]any{"sent": nil}).
			Order(descending("sent")).Limit(1).Pluck("sent", &schedule.LastAttempt).Error; err != nil {
			return err
		}
		if err := db.Create(&schedule).Error; err != nil {
			return err
		}
	}

	// Start above every existing queue and retain the counter across deletions.
	var latest int64
	if err := db.Model(&mailSchedule{}).Order(descending("queue_id")).Limit(1).Pluck("queue_id", &latest).Error; err != nil {
		return err
	}
	counter := mailQueueVersion{ID: 1, Value: latest}
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&counter).Error; err != nil {
		return err
	}

	// Upgrade only unversioned queues with active jobs, excluding past receipts.
	jobs := db.Model(&mailJob{}).Where(clause.Eq{Column: "status", Value: []string{model.MailQueued, model.MailSending}})
	unversioned := db.Model(&mailSchedule{}).Select("event_id").Where(clause.Eq{Column: "queue_id", Value: 0})
	var pending []mailJob
	if err := jobs.Select("mail_jobs.id").InnerJoins("Person", db.Select("event_id")).
		Where(inQuery("event_id", unversioned)).Find(&pending).Error; err != nil {
		return err
	}
	totals := make(map[int64]int)
	for _, job := range pending {
		totals[job.Person.EventID]++
	}
	for eid, total := range totals {
		id, err := nextQueueID(db)
		if err != nil {
			return err
		}
		if err := db.Model(&mailSchedule{EventID: eid}).Updates(mailSchedule{QueueID: id, QueueTotal: total}).Error; err != nil {
			return err
		}
	}
	return nil
}

// The caller holds a transaction through the corresponding schedule update.
func nextQueueID(db *gorm.DB) (int64, error) {
	var counter mailQueueVersion
	if err := db.Clauses(forUpdate).Take(&counter, 1).Error; err != nil {
		return 0, err
	}
	counter.Value++
	return counter.Value, db.Model(&counter).Update("value", counter.Value).Error
}
