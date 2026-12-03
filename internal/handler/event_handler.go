package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	api "webhook-engine/internal/api"
	"webhook-engine/internal/database"
)

type EventHandler struct {
	db       *sql.DB
	notifier EventNotifier
}

type EventNotifier interface {
	Notify()
}

func NewEventHandler(db *sql.DB, notifier EventNotifier) *EventHandler {
	return &EventHandler{db: db, notifier: notifier}
}

func (h *EventHandler) Ingest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventType string          `json:"event_type"`
		Payload   json.RawMessage `json:"payload"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&req); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body exceeds 1 MiB")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "invalid JSON event")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeJSONError(w, http.StatusBadRequest, "request must contain exactly one JSON object")
		return
	}

	req.EventType = strings.TrimSpace(req.EventType)
	if req.EventType == "" || len(req.EventType) > 255 {
		writeJSONError(w, http.StatusBadRequest, "event_type must be between 1 and 255 characters")
		return
	}
	for _, char := range req.EventType {
		if char < 0x20 || char == 0x7f {
			writeJSONError(w, http.StatusBadRequest, "event_type cannot contain control characters")
			return
		}
	}
	if len(req.Payload) == 0 || !json.Valid(req.Payload) {
		writeJSONError(w, http.StatusBadRequest, "payload must be valid JSON")
		return
	}

	event, jobCount, err := database.IngestEvent(
		h.db,
		api.ProjectIDFromContext(r.Context()),
		req.EventType,
		string(req.Payload),
	)
	if err != nil {
		log.Printf("ingest event: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not ingest event")
		return
	}
	if h.notifier != nil {
		h.notifier.Notify()
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"event_id":              event.ID,
		"status":                "accepted",
		"delivery_jobs_created": jobCount,
	})
}
