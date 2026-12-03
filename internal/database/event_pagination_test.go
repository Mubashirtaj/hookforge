package database

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestProjectEventPagesUseStableCreatedAtAndIDCursor(t *testing.T) {
	db, err := Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, _, err := CreateProject(db, "Test", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"evt_01", "evt_02", "evt_03"} {
		if _, err := db.Exec(
			`INSERT INTO events (id, project_id, event_type, payload, created_at)
			 VALUES (?, ?, 'test.event', '{}', '2026-12-03 12:00:00')`,
			id, project.ID,
		); err != nil {
			t.Fatal(err)
		}
	}

	var gotIDs []string
	cursor := ""
	for pageNumber := 0; pageNumber < 4; pageNumber++ {
		page, err := GetProjectEventsPage(db, project.ID, 1, cursor)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Events) == 0 {
			if cursor != "" {
				t.Fatal("pagination ended before all events were returned")
			}
			break
		}
		gotIDs = append(gotIDs, page.Events[0].ID)
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
	}
	if len(gotIDs) != 3 || gotIDs[0] != "evt_03" || gotIDs[1] != "evt_02" || gotIDs[2] != "evt_01" {
		t.Fatalf("unexpected cursor page ordering: %#v", gotIDs)
	}
}

func TestProjectEventPageRejectsMalformedCursor(t *testing.T) {
	db, err := Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := GetProjectEventsPage(db, "proj_test", 25, "not-a-valid-cursor"); !errors.Is(err, ErrInvalidEventCursor) {
		t.Fatalf("error = %v, want invalid event cursor", err)
	}
}
