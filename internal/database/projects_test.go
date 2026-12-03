package database

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectKeyHashAndEndpointCascade(t *testing.T) {
	db, err := Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, key, err := CreateProject(db, "Test project", "Test description")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(key, "wh_live_") {
		t.Fatalf("unexpected API key format: %q", key)
	}
	hash := sha256.Sum256([]byte(key))
	var storedHash string
	if err := db.QueryRow(`SELECT api_key_hash FROM projects WHERE id = ?`, project.ID).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash != hex.EncodeToString(hash[:]) {
		t.Fatal("project API key was not stored as its SHA-256 hash")
	}

	endpoint, secret, err := CreateEndpoint(db, project.ID, "https://example.com/hook", `["*"]`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("unexpected endpoint secret format: %q", secret)
	}
	endpoints, err := GetProjectEndpoints(db, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(endpoints) != 1 || endpoints[0].ID != endpoint.ID {
		t.Fatalf("unexpected endpoints: %#v", endpoints)
	}

	projects, err := GetAllProjects(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].EndpointCount != 1 {
		t.Fatalf("unexpected projects: %#v", projects)
	}

	deleted, err := DeleteProject(db, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("expected project to be deleted")
	}
	var endpointCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM endpoints WHERE project_id = ?`, project.ID).Scan(&endpointCount); err != nil {
		t.Fatal(err)
	}
	if endpointCount != 0 {
		t.Fatalf("project deletion left %d endpoint(s)", endpointCount)
	}
}

func TestConnectMigratesProjectDescription(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacyDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacyDB.Exec(`CREATE TABLE projects (
		id TEXT PRIMARY KEY, name TEXT NOT NULL, api_key_hash TEXT NOT NULL UNIQUE,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		legacyDB.Close()
		t.Fatal(err)
	}
	if err := legacyDB.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Connect(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`INSERT INTO projects (id, name, api_key_hash) VALUES ('p1', 'Legacy', 'hash')`); err != nil {
		t.Fatal(err)
	}
	projects, err := GetAllProjects(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].Description != "" {
		t.Fatalf("unexpected migrated project: %#v", projects)
	}
}
