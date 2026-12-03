package database

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"
)

type Project struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	EndpointCount int       `json:"endpoint_count"`
	CreatedAt     time.Time `json:"created_at"`
}

type Endpoint struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"project_id"`
	TargetURL  string    `json:"target_url"`
	EventTypes string    `json:"event_types"`
	IsActive   bool      `json:"is_active"`
	CreatedAt  time.Time `json:"created_at"`
}

func GetAllProjects(db *sql.DB) ([]Project, error) {
	query := `SELECT p.id, p.name, p.description, COUNT(e.id), p.created_at
		FROM projects p LEFT JOIN endpoints e ON e.project_id = p.id
		GROUP BY p.id ORDER BY p.created_at DESC`

	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Empty slice initialize karein taake agar koi project na ho to JSON mein `[]` jaye (`null` nahi)
	projects := []Project{}

	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.EndpointCount, &p.CreatedAt); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return projects, nil
}

func CreateProject(db *sql.DB, name, description string) (Project, string, error) {
	apiKey, err := randomToken("wh_live_", 32)
	if err != nil {
		return Project{}, "", err
	}
	id, err := randomToken("proj_", 16)
	if err != nil {
		return Project{}, "", err
	}
	hash := sha256.Sum256([]byte(apiKey))
	now := time.Now().UTC()
	_, err = db.Exec(
		`INSERT INTO projects (id, name, description, api_key_hash) VALUES (?, ?, ?, ?)`,
		id, name, description, hex.EncodeToString(hash[:]),
	)
	if err != nil {
		return Project{}, "", err
	}
	return Project{ID: id, Name: name, Description: description, CreatedAt: now}, apiKey, nil
}

func DeleteProject(db *sql.DB, id string) (bool, error) {
	result, err := db.Exec(`DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func GetProjectEndpoints(db *sql.DB, projectID string) ([]Endpoint, error) {
	rows, err := db.Query(
		`SELECT id, project_id, target_url, event_types, is_active, created_at
		 FROM endpoints WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	endpoints := []Endpoint{}
	for rows.Next() {
		var endpoint Endpoint
		var active int
		if err := rows.Scan(
			&endpoint.ID, &endpoint.ProjectID, &endpoint.TargetURL,
			&endpoint.EventTypes, &active, &endpoint.CreatedAt,
		); err != nil {
			return nil, err
		}
		endpoint.IsActive = active == 1
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, rows.Err()
}

func CreateEndpoint(db *sql.DB, projectID, targetURL, eventTypes string) (Endpoint, string, error) {
	var exists int
	if err := db.QueryRow(`SELECT 1 FROM projects WHERE id = ?`, projectID).Scan(&exists); err != nil {
		return Endpoint{}, "", err
	}
	id, err := randomToken("ep_", 16)
	if err != nil {
		return Endpoint{}, "", err
	}
	secret, err := randomToken("whsec_", 32)
	if err != nil {
		return Endpoint{}, "", err
	}
	now := time.Now().UTC()
	_, err = db.Exec(
		`INSERT INTO endpoints (id, project_id, target_url, secret_key, event_types) VALUES (?, ?, ?, ?, ?)`,
		id, projectID, targetURL, secret, eventTypes,
	)
	if err != nil {
		return Endpoint{}, "", err
	}
	return Endpoint{
		ID: id, ProjectID: projectID, TargetURL: targetURL, EventTypes: eventTypes,
		IsActive: true, CreatedAt: now,
	}, secret, nil
}

func randomToken(prefix string, byteCount int) (string, error) {
	bytes := make([]byte, byteCount)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate secure token: %w", err)
	}
	return prefix + hex.EncodeToString(bytes), nil
}
