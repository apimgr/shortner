package db

import (
	"context"
	"testing"
	"time"
)

func TestSchedulerTaskLockIsExclusiveAndExpires(t *testing.T) {
	store := openTestDB(t)
	ctx := context.Background()
	if err := UpsertSchedulerTask(ctx, store, "lock_test", "Lock Test", "@hourly"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	got, err := AcquireSchedulerTaskLock(ctx, store, "lock_test", "node:first", now, time.Minute)
	if err != nil || !got {
		t.Fatalf("first acquire = (%t, %v), want (true, nil)", got, err)
	}
	got, err = AcquireSchedulerTaskLock(ctx, store, "lock_test", "node:second", now, 10*time.Minute)
	if err != nil || got {
		t.Fatalf("second acquire = (%t, %v), want (false, nil)", got, err)
	}
	if _, err := store.ExecContext(ctx, `UPDATE scheduler_tasks SET last_status='running', locked_at=? WHERE id='lock_test'`, now.Add(-time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	got, err = AcquireSchedulerTaskLock(ctx, store, "lock_test", "node:second", now, 10*time.Minute)
	if err != nil || !got {
		t.Fatalf("expired acquire = (%t, %v), want (true, nil)", got, err)
	}
	task, err := GetSchedulerTask(ctx, store, "lock_test")
	if err != nil || task.LastStatus != "interrupted" {
		t.Fatalf("expired takeover task status = (%q, %v), want interrupted", task.LastStatus, err)
	}
	finished := now.Add(time.Second)
	if err := RecordSchedulerRun(ctx, store, "lock_test", now, finished, nil, "success", ""); err != nil {
		t.Fatal(err)
	}
	var holder any
	var lockedAt any
	if err := store.QueryRowContext(ctx, `SELECT locked_by, locked_at FROM scheduler_tasks WHERE id='lock_test'`).Scan(&holder, &lockedAt); err != nil {
		t.Fatal(err)
	}
	if holder != nil || lockedAt != nil {
		t.Fatalf("recorded task lock = (%v, %v), want both NULL", holder, lockedAt)
	}
}
