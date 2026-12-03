package database

import (
	"path/filepath"
	"testing"
)

func TestClaimDeliveryJobsAndMoveThroughRetrySchedule(t *testing.T) {
	db, err := Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, _, err := CreateProject(db, "Test", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := CreateEndpoint(db, project.ID, "https://example.com/hook", `["*"]`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := IngestEvent(db, project.ID, "test.event", `{}`); err != nil {
		t.Fatal(err)
	}

	jobs, err := ClaimDueJobs(db, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].AttemptCount != 0 {
		t.Fatalf("unexpected claimed jobs: %#v", jobs)
	}
	claimedAgain, err := ClaimDueJobs(db, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimedAgain) != 0 {
		t.Fatalf("claimed processing job twice: %#v", claimedAgain)
	}

	responseCode := 503
	if err := MarkJobFailed(db, jobs[0].JobID, jobs[0].AttemptCount, &responseCode, "temporary failure"); err != nil {
		t.Fatal(err)
	}
	var status string
	var attemptCount int
	var delaySeconds int
	err = db.QueryRow(
		`SELECT status, attempt_count, CAST((julianday(next_retry_at) - julianday('now')) * 86400 AS INTEGER)
		 FROM delivery_jobs WHERE id = ?`,
		jobs[0].JobID,
	).Scan(&status, &attemptCount, &delaySeconds)
	if err != nil {
		t.Fatal(err)
	}
	if status != "pending" || attemptCount != 1 || delaySeconds < 18 || delaySeconds > 20 {
		t.Fatalf("unexpected first retry state: status=%q attempts=%d delay=%d", status, attemptCount, delaySeconds)
	}

	for attempt := 2; attempt <= MaxDeliveryAttempts; attempt++ {
		if _, err := db.Exec(`UPDATE delivery_jobs SET next_retry_at = datetime('now', '-1 second') WHERE id = ?`, jobs[0].JobID); err != nil {
			t.Fatal(err)
		}
		due, err := ClaimDueJobs(db, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(due) != 1 || due[0].AttemptCount != attempt-1 {
			t.Fatalf("attempt %d claimed %#v", attempt, due)
		}
		if err := MarkJobFailed(db, due[0].JobID, due[0].AttemptCount, &responseCode, "temporary failure"); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.QueryRow(`SELECT status, attempt_count FROM delivery_jobs WHERE id = ?`, jobs[0].JobID).Scan(&status, &attemptCount); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || attemptCount != MaxDeliveryAttempts {
		t.Fatalf("final retry state = %s/%d, want dead/%d", status, attemptCount, MaxDeliveryAttempts)
	}
}
