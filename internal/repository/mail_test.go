package repository

import (
	"acm/internal/model"
	"acm/internal/testdb"
	"path/filepath"
	"testing"

	"gorm.io/gorm/clause"
)

func TestMailScheduleUpgrade(t *testing.T) {
	dsn, db := testdb.New(t)
	key := filepath.Join(t.TempDir(), "master.key")
	open := func() *Store {
		t.Helper()
		store, err := Open(dsn, key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		return store
	}
	open().Close()
	// Simulate an event with a previous send and a pending job but no schedule.
	create := func(value any) {
		t.Helper()
		if err := db.Omit(clause.Associations).Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(&event{Name: "legacy", Ends: 9999999999999})
	people := []participant{
		{EventID: 1, Email: "a@example.org", StudentID: "01"},
		{EventID: 1, Email: "b@example.org", StudentID: "02"},
	}
	create(&people)
	for _, p := range people {
		tag := []byte(p.StudentID)
		create(&credential{PersonID: p.ID, EventID: p.EventID, AccountTag: tag, Sealed: tag})
		create(&claimToken{PersonID: p.ID, Digest: tag, Issued: 1, SealedCode: tag})
	}
	// Match the original schema: a required token, no participant or kind.
	for _, column := range []string{"PersonID", "Kind", "Detail", "PreviousDetail"} {
		if err := db.Migrator().DropColumn(&mailJob{}, column); err != nil {
			t.Fatal(err)
		}
	}
	type legacyJob struct {
		TokenID int64 `gorm:"not null;unique"`
		Status  string
		Updated int64
		Sent    *int64
	}
	if err := db.Table("mail_jobs").Migrator().AlterColumn(&legacyJob{}, "TokenID"); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("mail_jobs").Create(&[]legacyJob{
		{TokenID: 1, Status: model.MailAccepted, Updated: 1234, Sent: new(int64(1234))},
		{TokenID: 2, Status: model.MailQueued, Updated: 1234},
	}).Error; err != nil {
		t.Fatal(err)
	}
	store := open()
	create(&mailJob{PersonID: 2, Kind: model.MailAward, Detail: "优秀奖", Status: model.MailDelivered, Updated: 1234})
	if err := db.Migrator().DropTable(&mailEntry{}); err != nil {
		t.Fatal(err)
	}
	var schedule mailSchedule
	if err := db.Take(&schedule, 1).Error; err != nil || schedule.IntervalSeconds != 3 || schedule.LastAttempt != 1234 {
		t.Fatal("previous attempt not migrated")
	}
	if err := db.Model(&schedule).Updates(mailSchedule{IntervalSeconds: 3600, LastAttempt: now()}).Error; err != nil {
		t.Fatal(err)
	}
	store.Close()
	store = open()
	awards, err := store.MailStatuses(1, model.MailAward)
	if err != nil || len(awards.Rows) != 1 || awards.Rows[0].EntryID == nil || awards.Rows[0].Detail != "优秀奖" || awards.Rows[0].Status != model.MailDelivered {
		t.Fatal("legacy delivery not restored in award list")
	}
	events, err := store.Events()
	if err != nil || len(events) != 1 || events[0].MailIntervalSeconds != 3600 {
		t.Fatal("restart reset interval")
	}
	if job, err := store.TakeMail(); err != nil || job != 0 {
		t.Fatal("restart bypassed pending cooldown")
	}
	q, err := store.MailProgress(1)
	if err != nil || q.ID == 0 || q.Total != 1 || q.Queued != 1 {
		t.Fatal("legacy queue included earlier deliveries")
	}
	if err := store.Transaction(func(tx *Tx) error { _, err := tx.ControlMail(1, q.ID, "pause"); return err }); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&schedule).Update("last_attempt", 0).Error; err != nil {
		t.Fatal(err)
	}
	store.Close()
	store = open()
	paused, err := store.MailProgress(1)
	if err != nil || !paused.Paused || paused.ID == q.ID {
		t.Fatal("pause lost after restart")
	}
	if job, err := store.TakeMail(); err != nil || job != 0 {
		t.Fatal("paused queue sent mail after restart")
	}
	if err := store.Transaction(func(tx *Tx) error { _, err := tx.ControlMail(1, paused.ID, "cancel"); return err }); err != nil {
		t.Fatal(err)
	}
	result, err := store.MailStatuses(1, model.MailClaim)
	if err != nil || len(result.Rows) != 2 || result.Rows[1].Status != "unknown" || result.Queue.Cancelled != 1 {
		t.Fatal("ambiguous legacy job treated as a first send")
	}
}
