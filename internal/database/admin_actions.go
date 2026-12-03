package database

import (
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrEndpointNotFound      = errors.New("endpoint not found")
	ErrEndpointProcessing    = errors.New("endpoint has a delivery in progress")
	ErrDeliveryJobNotFound   = errors.New("delivery job not found")
	ErrDeliveryJobProcessing = errors.New("delivery job is already processing")
)

func UpdateEndpoint(db *sql.DB, projectID, endpointID, targetURL, eventTypes string) (Endpoint, error) {
	result, err := db.Exec(
		`UPDATE endpoints SET target_url = ?, event_types = ?
		 WHERE id = ? AND project_id = ?`,
		targetURL, eventTypes, endpointID, projectID,
	)
	if err != nil {
		return Endpoint{}, err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return Endpoint{}, err
	}
	if updated == 0 {
		return Endpoint{}, ErrEndpointNotFound
	}

	var endpoint Endpoint
	var active int
	err = db.QueryRow(
		`SELECT id, project_id, target_url, event_types, is_active, created_at
		 FROM endpoints WHERE id = ? AND project_id = ?`,
		endpointID, projectID,
	).Scan(
		&endpoint.ID, &endpoint.ProjectID, &endpoint.TargetURL,
		&endpoint.EventTypes, &active, &endpoint.CreatedAt,
	)
	if err != nil {
		return Endpoint{}, fmt.Errorf("read updated endpoint: %w", err)
	}
	endpoint.IsActive = active == 1
	return endpoint, nil
}

func DeleteEndpoint(db *sql.DB, projectID, endpointID string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var processing int
	err = tx.QueryRow(
		`SELECT COUNT(*) FROM delivery_jobs
		 WHERE endpoint_id = ? AND project_id = ? AND status = 'processing'`,
		endpointID, projectID,
	).Scan(&processing)
	if err != nil {
		return err
	}
	if processing > 0 {
		return ErrEndpointProcessing
	}

	result, err := tx.Exec(`DELETE FROM endpoints WHERE id = ? AND project_id = ?`, endpointID, projectID)
	if err != nil {
		return err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if deleted == 0 {
		return ErrEndpointNotFound
	}
	return tx.Commit()
}

func RetryDeliveryJobNow(db *sql.DB, projectID, jobID string) error {
	result, err := db.Exec(
		`UPDATE delivery_jobs
		 SET status = 'pending', attempt_count = 0, next_retry_at = CURRENT_TIMESTAMP,
		     last_response_code = NULL, last_error = NULL, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ? AND project_id = ? AND status <> 'processing'`,
		jobID, projectID,
	)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated > 0 {
		return nil
	}

	var status string
	err = db.QueryRow(
		`SELECT status FROM delivery_jobs WHERE id = ? AND project_id = ?`,
		jobID, projectID,
	).Scan(&status)
	if err == sql.ErrNoRows {
		return ErrDeliveryJobNotFound
	}
	if err != nil {
		return err
	}
	if status == "processing" {
		return ErrDeliveryJobProcessing
	}
	return fmt.Errorf("delivery job %s could not be queued", jobID)
}
