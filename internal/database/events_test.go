package database

import (
	"path/filepath"
	"testing"
)

func TestIngestEventCreatesJobsForMatchingActiveProjectEndpoints(t *testing.T) {
	db, err := Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, _, err := CreateProject(db, "Billing", "")
	if err != nil {
		t.Fatal(err)
	}
	otherProject, _, err := CreateProject(db, "Other", "")
	if err != nil {
		t.Fatal(err)
	}

	exact, _, err := CreateEndpoint(db, project.ID, "https://billing.example/hook", `["payment.succeeded"]`)
	if err != nil {
		t.Fatal(err)
	}
	wildcard, _, err := CreateEndpoint(db, project.ID, "https://all.example/hook", `["*"]`)
	if err != nil {
		t.Fatal(err)
	}
	nonMatching, _, err := CreateEndpoint(db, project.ID, "https://failure.example/hook", `["payment.failed"]`)
	if err != nil {
		t.Fatal(err)
	}
	inactive, _, err := CreateEndpoint(db, project.ID, "https://inactive.example/hook", `["payment.succeeded"]`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE endpoints SET is_active = 0 WHERE id = ?`, inactive.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CreateEndpoint(db, otherProject.ID, "https://other.example/hook", `["*"]`); err != nil {
		t.Fatal(err)
	}

	payload := `{"amount": 12, "nested": {"ok": true}}`
	event, jobCount, err := IngestEvent(db, project.ID, "payment.succeeded", payload)
	if err != nil {
		t.Fatal(err)
	}
	if jobCount != 2 {
		t.Fatalf("created %d jobs, want 2", jobCount)
	}
	if event.Payload != payload {
		t.Fatalf("stored payload = %q, want exact raw payload %q", event.Payload, payload)
	}

	jobs, err := GetProjectJobs(db, project.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Fatalf("got %d jobs, want 2", len(jobs))
	}
	gotEndpointIDs := map[string]bool{}
	for _, job := range jobs {
		gotEndpointIDs[job.EndpointID] = true
		if job.Status != "pending" {
			t.Errorf("job status = %q, want pending", job.Status)
		}
		if job.EventID != event.ID {
			t.Errorf("job event ID = %q, want %q", job.EventID, event.ID)
		}
	}
	if !gotEndpointIDs[exact.ID] || !gotEndpointIDs[wildcard.ID] {
		t.Fatalf("jobs were not created for exact and wildcard endpoints: %#v", gotEndpointIDs)
	}
	if gotEndpointIDs[nonMatching.ID] || gotEndpointIDs[inactive.ID] {
		t.Fatalf("job created for nonmatching or inactive endpoint: %#v", gotEndpointIDs)
	}

	projectEvents, err := GetProjectEvents(db, project.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	otherEvents, err := GetProjectEvents(db, otherProject.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(projectEvents) != 1 || len(otherEvents) != 0 {
		t.Fatalf("project event isolation failed: project=%d other=%d", len(projectEvents), len(otherEvents))
	}
}

func TestIngestEventRollsBackWhenEndpointConfigurationIsInvalid(t *testing.T) {
	db, err := Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, _, err := CreateProject(db, "Test", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO endpoints (id, project_id, target_url, secret_key, event_types)
		 VALUES ('ep_bad', ?, 'https://example.com', 'secret', 'not-json')`,
		project.ID,
	); err != nil {
		t.Fatal(err)
	}
	if _, _, err := IngestEvent(db, project.ID, "event.test", `{}`); err == nil {
		t.Fatal("expected invalid endpoint configuration error")
	}
	var eventCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM events WHERE project_id = ?`, project.ID).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount != 0 {
		t.Fatalf("failed ingest persisted %d event(s)", eventCount)
	}
}
