package database

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrInvalidEventCursor = errors.New("invalid event cursor")

type Event struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"project_id"`
	EventType  string    `json:"event_type"`
	Payload    string    `json:"payload"`
	CreatedAt  time.Time `json:"created_at"`
	cursorTime string
}

type EventPage struct {
	Events     []Event `json:"events"`
	NextCursor string  `json:"next_cursor"`
}

type eventCursor struct {
	CreatedAt string `json:"created_at"`
	ID        string `json:"id"`
}

type DeliveryJob struct {
	ID               string    `json:"id"`
	EventID          string    `json:"event_id"`
	EventType        string    `json:"event_type"`
	EndpointID       string    `json:"endpoint_id"`
	TargetURL        string    `json:"target_url"`
	Status           string    `json:"status"`
	AttemptCount     int       `json:"attempt_count"`
	NextRetryAt      time.Time `json:"next_retry_at"`
	LastResponseCode *int      `json:"last_response_code,omitempty"`
	LastError        *string   `json:"last_error,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func IngestEvent(db *sql.DB, projectID, eventType, payload string) (Event, int, error) {
	eventID, err := randomToken("evt_", 16)
	if err != nil {
		return Event{}, 0, err
	}

	tx, err := db.Begin()
	if err != nil {
		return Event{}, 0, err
	}
	defer tx.Rollback()

	event := Event{
		ID: eventID, ProjectID: projectID, EventType: eventType,
		Payload: payload, CreatedAt: time.Now().UTC(),
	}
	if _, err := tx.Exec(
		`INSERT INTO events (id, project_id, event_type, payload) VALUES (?, ?, ?, ?)`,
		event.ID, event.ProjectID, event.EventType, event.Payload,
	); err != nil {
		return Event{}, 0, fmt.Errorf("insert event: %w", err)
	}

	rows, err := tx.Query(
		`SELECT id, event_types FROM endpoints WHERE project_id = ? AND is_active = 1`,
		projectID,
	)
	if err != nil {
		return Event{}, 0, fmt.Errorf("select project endpoints: %w", err)
	}
	type matchingEndpoint struct {
		id         string
		eventTypes string
	}
	var endpoints []matchingEndpoint
	for rows.Next() {
		var endpoint matchingEndpoint
		if err := rows.Scan(&endpoint.id, &endpoint.eventTypes); err != nil {
			rows.Close()
			return Event{}, 0, fmt.Errorf("read project endpoint: %w", err)
		}
		endpoints = append(endpoints, endpoint)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Event{}, 0, fmt.Errorf("iterate project endpoints: %w", err)
	}
	if err := rows.Close(); err != nil {
		return Event{}, 0, fmt.Errorf("close project endpoints: %w", err)
	}

	jobCount := 0
	for _, endpoint := range endpoints {
		var eventTypes []string
		if err := json.Unmarshal([]byte(endpoint.eventTypes), &eventTypes); err != nil {
			return Event{}, 0, fmt.Errorf("decode event types for endpoint %s: %w", endpoint.id, err)
		}
		if !matchesEventType(eventTypes, eventType) {
			continue
		}
		jobID, err := randomToken("job_", 16)
		if err != nil {
			return Event{}, 0, err
		}
		if _, err := tx.Exec(
			`INSERT INTO delivery_jobs (id, project_id, event_id, endpoint_id, status, next_retry_at)
			 VALUES (?, ?, ?, ?, 'pending', CURRENT_TIMESTAMP)`,
			jobID, projectID, event.ID, endpoint.id,
		); err != nil {
			return Event{}, 0, fmt.Errorf("insert delivery job: %w", err)
		}
		jobCount++
	}

	if err := tx.Commit(); err != nil {
		return Event{}, 0, fmt.Errorf("commit event transaction: %w", err)
	}
	return event, jobCount, nil
}

func GetProjectEvents(db *sql.DB, projectID string, limit int) ([]Event, error) {
	page, err := GetProjectEventsPage(db, projectID, limit, "")
	if err != nil {
		return nil, err
	}
	return page.Events, nil
}

func GetProjectEventsPage(db *sql.DB, projectID string, limit int, cursor string) (EventPage, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	queryLimit := limit + 1
	var rows *sql.Rows
	var err error
	if cursor == "" {
		rows, err = db.Query(
			`SELECT id, project_id, event_type, payload, created_at, CAST(created_at AS TEXT)
			 FROM events WHERE project_id = ?
			 ORDER BY created_at DESC, id DESC LIMIT ?`,
			projectID, queryLimit,
		)
	} else {
		decoded, decodeErr := decodeEventCursor(cursor)
		if decodeErr != nil {
			return EventPage{}, decodeErr
		}
		rows, err = db.Query(
			`SELECT id, project_id, event_type, payload, created_at, CAST(created_at AS TEXT)
			 FROM events
			 WHERE project_id = ?
			   AND (created_at < ? OR (created_at = ? AND id < ?))
			 ORDER BY created_at DESC, id DESC LIMIT ?`,
			projectID, decoded.CreatedAt, decoded.CreatedAt, decoded.ID, queryLimit,
		)
	}
	if err != nil {
		return EventPage{}, err
	}
	defer rows.Close()

	events := make([]Event, 0, queryLimit)
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.ProjectID, &event.EventType, &event.Payload, &event.CreatedAt, &event.cursorTime); err != nil {
			return EventPage{}, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return EventPage{}, err
	}

	page := EventPage{Events: events}
	if len(events) > limit {
		page.Events = events[:limit]
		last := page.Events[len(page.Events)-1]
		page.NextCursor = encodeEventCursor(eventCursor{CreatedAt: last.cursorTime, ID: last.ID})
	}
	return page, nil
}

func encodeEventCursor(cursor eventCursor) string {
	payload, _ := json.Marshal(cursor)
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeEventCursor(encoded string) (eventCursor, error) {
	if len(encoded) > 512 {
		return eventCursor{}, ErrInvalidEventCursor
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return eventCursor{}, ErrInvalidEventCursor
	}
	var cursor eventCursor
	if err := json.Unmarshal(payload, &cursor); err != nil {
		return eventCursor{}, ErrInvalidEventCursor
	}
	if cursor.ID == "" || len(cursor.ID) > 100 || !strings.HasPrefix(cursor.ID, "evt_") || len(cursor.CreatedAt) > 64 {
		return eventCursor{}, ErrInvalidEventCursor
	}
	if _, err := time.Parse("2006-01-02 15:04:05", cursor.CreatedAt); err != nil {
		if _, rfcErr := time.Parse(time.RFC3339Nano, cursor.CreatedAt); rfcErr != nil {
			return eventCursor{}, ErrInvalidEventCursor
		}
	}
	return cursor, nil
}

func GetProjectJobs(db *sql.DB, projectID string, limit int) ([]DeliveryJob, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := db.Query(
		`SELECT j.id, j.event_id, e.event_type, j.endpoint_id, ep.target_url,
		        j.status, j.attempt_count, j.next_retry_at, j.last_response_code,
		        j.last_error, j.created_at, j.updated_at
		 FROM delivery_jobs j
		 JOIN events e ON e.id = j.event_id
		 JOIN endpoints ep ON ep.id = j.endpoint_id
		 WHERE j.project_id = ? ORDER BY j.created_at DESC LIMIT ?`,
		projectID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	jobs := []DeliveryJob{}
	for rows.Next() {
		var job DeliveryJob
		if err := rows.Scan(
			&job.ID, &job.EventID, &job.EventType, &job.EndpointID, &job.TargetURL,
			&job.Status, &job.AttemptCount, &job.NextRetryAt, &job.LastResponseCode,
			&job.LastError, &job.CreatedAt, &job.UpdatedAt,
		); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func matchesEventType(eventTypes []string, eventType string) bool {
	for _, candidate := range eventTypes {
		if candidate == "*" || candidate == eventType {
			return true
		}
	}
	return false
}
