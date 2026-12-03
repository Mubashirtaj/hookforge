package database

import (
	"database/sql"
	"fmt"
)

const MaxDeliveryAttempts = 5

type DeliveryTask struct {
	JobID        string
	ProjectID    string
	EventID      string
	EventType    string
	Payload      string
	EndpointID   string
	TargetURL    string
	SecretKey    string
	AttemptCount int
}

func ClaimDueJobs(db *sql.DB, limit int) ([]DeliveryTask, error) {
	if limit <= 0 {
		return []DeliveryTask{}, nil
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(
		`SELECT id FROM delivery_jobs
		 WHERE status = 'pending' AND next_retry_at <= CURRENT_TIMESTAMP
		 ORDER BY next_retry_at, created_at LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("select due delivery jobs: %w", err)
	}
	var jobIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read due delivery job ID: %w", err)
		}
		jobIDs = append(jobIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate due delivery jobs: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close due delivery jobs: %w", err)
	}

	tasks := make([]DeliveryTask, 0, len(jobIDs))
	for _, id := range jobIDs {
		var task DeliveryTask
		err := tx.QueryRow(
			`SELECT j.id, j.project_id, j.event_id, e.event_type, e.payload,
			        j.endpoint_id, ep.target_url, ep.secret_key, j.attempt_count
			 FROM delivery_jobs j
			 JOIN events e ON e.id = j.event_id
			 JOIN endpoints ep ON ep.id = j.endpoint_id
			 WHERE j.id = ?`,
			id,
		).Scan(
			&task.JobID, &task.ProjectID, &task.EventID, &task.EventType, &task.Payload,
			&task.EndpointID, &task.TargetURL, &task.SecretKey, &task.AttemptCount,
		)
		if err != nil {
			return nil, fmt.Errorf("load delivery job %s: %w", id, err)
		}
		result, err := tx.Exec(
			`UPDATE delivery_jobs SET status = 'processing', updated_at = CURRENT_TIMESTAMP
			 WHERE id = ? AND status = 'pending'`,
			id,
		)
		if err != nil {
			return nil, fmt.Errorf("claim delivery job %s: %w", id, err)
		}
		claimed, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if claimed == 1 {
			tasks = append(tasks, task)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit delivery job claims: %w", err)
	}
	return tasks, nil
}

func MarkJobSucceeded(db *sql.DB, jobID string, responseCode int) error {
	result, err := db.Exec(
		`UPDATE delivery_jobs SET status = 'success', last_response_code = ?,
		 last_error = NULL, updated_at = CURRENT_TIMESTAMP WHERE id = ? AND status = 'processing'`,
		responseCode, jobID,
	)
	if err != nil {
		return err
	}
	return requireOneJobUpdated(result, jobID)
}

func MarkJobFailed(db *sql.DB, jobID string, previousAttempts int, responseCode *int, deliveryError string) error {
	attempts := previousAttempts + 1
	if len(deliveryError) > 500 {
		deliveryError = deliveryError[:500]
	}

	var result sql.Result
	var err error
	if attempts >= MaxDeliveryAttempts {
		result, err = db.Exec(
			`UPDATE delivery_jobs SET status = 'dead', attempt_count = ?,
			 last_response_code = ?, last_error = ?, updated_at = CURRENT_TIMESTAMP
			 WHERE id = ? AND status = 'processing'`,
			attempts, responseCode, deliveryError, jobID,
		)
	} else {
		delaySeconds := 10 * (1 << attempts)
		modifier := fmt.Sprintf("+%d seconds", delaySeconds)
		result, err = db.Exec(
			`UPDATE delivery_jobs SET status = 'pending', attempt_count = ?,
			 next_retry_at = datetime('now', ?), last_response_code = ?, last_error = ?,
			 updated_at = CURRENT_TIMESTAMP
			 WHERE id = ? AND status = 'processing'`,
			attempts, modifier, responseCode, deliveryError, jobID,
		)
	}
	if err != nil {
		return err
	}
	return requireOneJobUpdated(result, jobID)
}

func ResetProcessingJobs(db *sql.DB) error {
	_, err := db.Exec(
		`UPDATE delivery_jobs SET status = 'pending', updated_at = CURRENT_TIMESTAMP
		 WHERE status = 'processing'`,
	)
	return err
}

func requireOneJobUpdated(result sql.Result, jobID string) error {
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated != 1 {
		return fmt.Errorf("delivery job %s is no longer processing", jobID)
	}
	return nil
}
