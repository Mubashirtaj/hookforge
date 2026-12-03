package database

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestEditDeleteEndpointAndQueueJobNow(t *testing.T) {
	db, err := Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, _, err := CreateProject(db, "Test", "")
	if err != nil {
		t.Fatal(err)
	}
	endpoint, _, err := CreateEndpoint(db, project.ID, "https://old.example/hook", `["old.event"]`)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := UpdateEndpoint(db, project.ID, endpoint.ID, "https://new.example/hook", `["new.event"]`)
	if err != nil {
		t.Fatal(err)
	}
	if updated.TargetURL != "https://new.example/hook" || updated.EventTypes != `["new.event"]` {
		t.Fatalf("endpoint was not updated: %#v", updated)
	}

	if _, count, err := IngestEvent(db, project.ID, "new.event", `{}`); err != nil || count != 1 {
		t.Fatalf("ingest matching event: jobs=%d err=%v", count, err)
	}
	jobs, err := ClaimDueJobs(db, 1)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("claim delivery job: jobs=%d err=%v", len(jobs), err)
	}
	if err := RetryDeliveryJobNow(db, project.ID, jobs[0].JobID); !errors.Is(err, ErrDeliveryJobProcessing) {
		t.Fatalf("retry processing job error = %v, want ErrDeliveryJobProcessing", err)
	}
	if err := DeleteEndpoint(db, project.ID, endpoint.ID); !errors.Is(err, ErrEndpointProcessing) {
		t.Fatalf("delete endpoint with processing job error = %v, want ErrEndpointProcessing", err)
	}

	if err := MarkJobSucceeded(db, jobs[0].JobID, 204); err != nil {
		t.Fatal(err)
	}
	if err := RetryDeliveryJobNow(db, project.ID, jobs[0].JobID); err != nil {
		t.Fatal(err)
	}
	var status string
	var attempts int
	if err := db.QueryRow(
		`SELECT status, attempt_count FROM delivery_jobs WHERE id = ?`, jobs[0].JobID,
	).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || attempts != 0 {
		t.Fatalf("manual send state = %s/%d, want pending/0", status, attempts)
	}

	if err := DeleteEndpoint(db, project.ID, endpoint.ID); err != nil {
		t.Fatal(err)
	}
	if err := RetryDeliveryJobNow(db, project.ID, jobs[0].JobID); !errors.Is(err, ErrDeliveryJobNotFound) {
		t.Fatalf("retry deleted job error = %v, want ErrDeliveryJobNotFound", err)
	}
}
