package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	api "webhook-engine/internal/api"
	"webhook-engine/internal/database"
)

func TestEventIngestionAuthenticatesQueuesAndRateLimits(t *testing.T) {
	db, err := database.Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, key, err := database.CreateProject(db, "Orders", "")
	if err != nil {
		t.Fatal(err)
	}
	endpoint, _, err := database.CreateEndpoint(db, project.ID, "https://example.com/hook", `["payment.succeeded"]`)
	if err != nil {
		t.Fatal(err)
	}

	eventHandler := NewEventHandler(db, nil)
	limiter := api.NewProjectRateLimiter(1, time.Hour, 1)
	handler := api.APIKeyAuthMiddleware(
		db,
		api.ProjectRateLimitMiddleware(limiter, http.HandlerFunc(eventHandler.Ingest)),
	)

	newRequest := func(token, body string) *http.Request {
		request := httptest.NewRequest(http.MethodPost, "/v1/events", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		return request
	}

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, newRequest("invalid", `{"event_type":"payment.succeeded","payload":{}}`))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("invalid key status = %d, want %d", unauthorized.Code, http.StatusUnauthorized)
	}

	body := `{"event_type":"payment.succeeded","payload":{"order_id":"ord_1"}}`
	accepted := httptest.NewRecorder()
	handler.ServeHTTP(accepted, newRequest(key, body))
	if accepted.Code != http.StatusAccepted {
		t.Fatalf("ingest status = %d, want %d: %s", accepted.Code, http.StatusAccepted, accepted.Body)
	}
	var response struct {
		EventID string `json:"event_id"`
		Status  string `json:"status"`
		Jobs    int    `json:"delivery_jobs_created"`
	}
	if err := json.Unmarshal(accepted.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.EventID == "" || response.Status != "accepted" || response.Jobs != 1 {
		t.Fatalf("unexpected ingest response: %#v", response)
	}

	limited := httptest.NewRecorder()
	handler.ServeHTTP(limited, newRequest(key, body))
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("rate-limited status = %d, want %d", limited.Code, http.StatusTooManyRequests)
	}
	if limited.Header().Get("Retry-After") == "" {
		t.Fatal("rate-limited response has no Retry-After header")
	}

	events, err := database.GetProjectEvents(db, project.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := database.GetProjectJobs(db, project.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || len(jobs) != 1 || jobs[0].EndpointID != endpoint.ID {
		t.Fatalf("unexpected persisted data: events=%d jobs=%#v", len(events), jobs)
	}
}
