package midddleware

import (
	"net/http"
	"webhook-engine/internal/auth"
)

// PageAuthMiddleware: HTML pages ke liye (Redirect to /login)
func PageAuthMiddleware(adminSecret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.VerifySessionCookie(r, adminSecret) {
			http.Redirect(w, r, "/login.html", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// APIAuthMiddleware: /admin/api/* routes ke liye (Return 401 JSON)
func APIAuthMiddleware(adminSecret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !auth.VerifySessionCookie(r, adminSecret) {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireLogin(secret string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.VerifySessionCookie(r, secret) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}
