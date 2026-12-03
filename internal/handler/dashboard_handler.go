package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"webhook-engine/internal/database"
)

type DashboardHandler struct {
	db       *sql.DB
	notifier EventNotifier
}

func NewDashboardHandler(db *sql.DB, notifier EventNotifier) *DashboardHandler {
	return &DashboardHandler{db: db, notifier: notifier}
}

func (h *DashboardHandler) GetProjects(w http.ResponseWriter, r *http.Request) {

	projects, err := database.GetAllProjects(h.db)
	if err != nil {
		log.Printf("load dashboard projects: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not load projects")
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (h *DashboardHandler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON data")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "project name is required")
		return
	}
	project, apiKey, err := database.CreateProject(h.db, req.Name, strings.TrimSpace(req.Description))
	if err != nil {
		log.Printf("create dashboard project: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not create project")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"project": project, "api_key": apiKey})
}

func (h *DashboardHandler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	deleted, err := database.DeleteProject(h.db, r.PathValue("id"))
	if err != nil {
		log.Printf("delete dashboard project: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not delete project")
		return
	}
	if !deleted {
		writeJSONError(w, http.StatusNotFound, "project not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DashboardHandler) GetEndpoints(w http.ResponseWriter, r *http.Request) {
	endpoints, err := database.GetProjectEndpoints(h.db, r.PathValue("id"))
	if err != nil {
		log.Printf("load project endpoints: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not load endpoints")
		return
	}
	writeJSON(w, http.StatusOK, endpoints)
}

func (h *DashboardHandler) GetEvents(w http.ResponseWriter, r *http.Request) {
	limit := 25
	if queryLimit := r.URL.Query().Get("limit"); queryLimit != "" {
		parsedLimit, err := strconv.Atoi(queryLimit)
		if err != nil || parsedLimit < 1 {
			writeJSONError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		limit = parsedLimit
	}
	page, err := database.GetProjectEventsPage(
		h.db, r.PathValue("id"), limit, r.URL.Query().Get("cursor"),
	)
	if err != nil {
		if errors.Is(err, database.ErrInvalidEventCursor) {
			writeJSONError(w, http.StatusBadRequest, "invalid event cursor")
			return
		}
		log.Printf("load project events: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not load events")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *DashboardHandler) GetJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := database.GetProjectJobs(h.db, r.PathValue("id"), 100)
	if err != nil {
		log.Printf("load project delivery jobs: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not load delivery jobs")
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (h *DashboardHandler) CreateEndpoint(w http.ResponseWriter, r *http.Request) {
	targetURL, eventTypes, ok := decodeEndpointInput(w, r)
	if !ok {
		return
	}
	endpoint, secret, err := database.CreateEndpoint(h.db, r.PathValue("id"), targetURL, eventTypes)
	if err == sql.ErrNoRows {
		writeJSONError(w, http.StatusNotFound, "project not found")
		return
	}
	if err != nil {
		log.Printf("create project endpoint: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not create endpoint")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"endpoint": endpoint, "secret_key": secret})
}

func (h *DashboardHandler) UpdateEndpoint(w http.ResponseWriter, r *http.Request) {
	targetURL, eventTypes, ok := decodeEndpointInput(w, r)
	if !ok {
		return
	}
	endpoint, err := database.UpdateEndpoint(
		h.db, r.PathValue("id"), r.PathValue("endpoint_id"), targetURL, eventTypes,
	)
	if errors.Is(err, database.ErrEndpointNotFound) {
		writeJSONError(w, http.StatusNotFound, "endpoint not found")
		return
	}
	if err != nil {
		log.Printf("update project endpoint: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not update endpoint")
		return
	}
	writeJSON(w, http.StatusOK, endpoint)
}

func (h *DashboardHandler) DeleteEndpoint(w http.ResponseWriter, r *http.Request) {
	err := database.DeleteEndpoint(h.db, r.PathValue("id"), r.PathValue("endpoint_id"))
	if errors.Is(err, database.ErrEndpointNotFound) {
		writeJSONError(w, http.StatusNotFound, "endpoint not found")
		return
	}
	if errors.Is(err, database.ErrEndpointProcessing) {
		writeJSONError(w, http.StatusConflict, "endpoint has a delivery in progress")
		return
	}
	if err != nil {
		log.Printf("delete project endpoint: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not delete endpoint")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DashboardHandler) SendJobNow(w http.ResponseWriter, r *http.Request) {
	err := database.RetryDeliveryJobNow(h.db, r.PathValue("id"), r.PathValue("job_id"))
	if errors.Is(err, database.ErrDeliveryJobNotFound) {
		writeJSONError(w, http.StatusNotFound, "delivery job not found")
		return
	}
	if errors.Is(err, database.ErrDeliveryJobProcessing) {
		writeJSONError(w, http.StatusConflict, "delivery job is already processing")
		return
	}
	if err != nil {
		log.Printf("queue delivery job for immediate retry: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not queue delivery job")
		return
	}
	if h.notifier != nil {
		h.notifier.Notify()
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

func decodeEndpointInput(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	var req struct {
		TargetURL  string   `json:"target_url"`
		EventTypes []string `json:"event_types"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON data")
		return "", "", false
	}
	targetURL := strings.TrimSpace(req.TargetURL)
	parsedURL, err := url.ParseRequestURI(targetURL)
	if err != nil || (parsedURL.Scheme != "https" && parsedURL.Scheme != "http") || parsedURL.Host == "" || parsedURL.User != nil {
		writeJSONError(w, http.StatusBadRequest, "target_url must be a valid HTTP or HTTPS URL without user info")
		return "", "", false
	}
	if len(req.EventTypes) == 0 {
		req.EventTypes = []string{"*"}
	}
	for i := range req.EventTypes {
		req.EventTypes[i] = strings.TrimSpace(req.EventTypes[i])
		if req.EventTypes[i] == "" {
			writeJSONError(w, http.StatusBadRequest, "event types cannot be empty")
			return "", "", false
		}
	}
	eventTypes, err := json.Marshal(req.EventTypes)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "could not encode event types")
		return "", "", false
	}
	return targetURL, string(eventTypes), true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
