package midddleware

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

type projectIDContextKey struct{}

func APIKeyAuthMiddleware(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			writeAPIError(w, http.StatusUnauthorized, "missing or invalid bearer token")
			return
		}

		hash := sha256.Sum256([]byte(parts[1]))
		var projectID string
		err := db.QueryRow(
			`SELECT id FROM projects WHERE api_key_hash = ?`,
			hex.EncodeToString(hash[:]),
		).Scan(&projectID)
		if err == sql.ErrNoRows {
			writeAPIError(w, http.StatusUnauthorized, "invalid API key")
			return
		}
		if err != nil {
			log.Printf("authenticate project API key: %v", err)
			writeAPIError(w, http.StatusInternalServerError, "could not authenticate API key")
			return
		}

		ctx := context.WithValue(r.Context(), projectIDContextKey{}, projectID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func ProjectIDFromContext(ctx context.Context) string {
	projectID, _ := ctx.Value(projectIDContextKey{}).(string)
	return projectID
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
