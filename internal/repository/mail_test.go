package repository

import (
	"acm/internal/testdb"
	"path/filepath"
	"testing"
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
	if _, err := db.Exec(`INSERT INTO events(name,starts,ends) VALUES('legacy',0,9999999999999);
		INSERT INTO participants(event_id,email,student_id) VALUES(1,'a@example.org','01'),(1,'b@example.org','02');
		INSERT INTO credentials(person_id,event_id,account_tag,sealed) SELECT id,event_id,int8send(id),int8send(id) FROM participants;
		INSERT INTO claim_tokens(person_id,digest,issued,sealed_code) SELECT id,int8send(id),1,int8send(id) FROM participants;
		INSERT INTO mail_jobs(token_id,status,updated,sent) VALUES(1,'accepted',1234,1234),(2,'queued',1234,NULL)`); err != nil {
		t.Fatal(err)
	}
	store := open()
	var last int64
	if err := db.QueryRow("SELECT last_attempt FROM mail_schedules WHERE event_id=1 AND interval_seconds=3").Scan(&last); err != nil || last != 1234 {
		t.Fatal("previous attempt not migrated")
	}
	if _, err := db.Exec("UPDATE mail_schedules SET interval_seconds=3600,last_attempt=$1", now()); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store = open()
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
	if _, err := db.Exec("UPDATE mail_schedules SET last_attempt=0"); err != nil {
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
	result, err := store.MailStatuses(1)
	if err != nil || len(result.Rows) != 2 || result.Rows[1].Status != "unknown" || result.Queue.Cancelled != 1 {
		t.Fatal("ambiguous legacy job treated as a first send")
	}
}
