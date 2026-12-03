package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"webhook-engine/internal/database"
)

func TestCreateProjectReturnsOneTimeAPIKey(t *testing.T) {
	db, err := database.Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	h := NewDashboardHandler(db, nil)
	createRequest := httptest.NewRequest(http.MethodPost, "/admin/api/projects", strings.NewReader(
		`{"name":"Orders","description":"Order webhooks"}`,
	))
	createResponse := httptest.NewRecorder()
	h.CreateProject(createResponse, createRequest)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d: %s", createResponse.Code, http.StatusCreated, createResponse.Body)
	}
	var created struct {
		APIKey string `json:"api_key"`
	}
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.APIKey, "wh_live_") {
		t.Fatalf("API key was not returned: %q", created.APIKey)
	}

	listRequest := httptest.NewRequest(http.MethodGet, "/admin/api/projects", nil)
	listResponse := httptest.NewRecorder()
	h.GetProjects(listResponse, listRequest)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d", listResponse.Code, http.StatusOK)
	}
	if strings.Contains(listResponse.Body.String(), created.APIKey) || strings.Contains(listResponse.Body.String(), "api_key_hash") {
		t.Fatalf("project list exposed key material: %s", listResponse.Body)
	}
}
