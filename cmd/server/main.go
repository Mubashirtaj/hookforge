package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	midddleware "webhook-engine/internal/api"
	"webhook-engine/internal/auth"
	"webhook-engine/internal/database"
	"webhook-engine/internal/handler"
	"webhook-engine/internal/worker"
)

const (
	adminPasswordEnv       = "WEBHOOK_ADMIN_PASSWORD"
	minAdminPasswordLength = 16
)

func main() {
	adminPassword, generated, err := adminPasswordFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if generated {
		log.Printf("Generated temporary admin password (changes on restart): %s", adminPassword)
	}

	db, err := database.Connect("./data/webhooks.db")
	if err != nil {
		log.Fatalf("DB connection failed: %v", err)
	}
	defer db.Close()
	log.Println("SQLite connected successfully!")
	mux := http.NewServeMux()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	jobRunner := worker.NewRunner(db, 5, 100)
	if err := jobRunner.Start(ctx); err != nil {
		log.Fatalf("delivery worker startup failed: %v", err)
	}

	dashboardHandler := handler.NewDashboardHandler(db, jobRunner)
	eventHandler := handler.NewEventHandler(db, jobRunner)
	projectEventLimiter := midddleware.NewProjectRateLimiter(60, time.Minute, 20)
	mux.HandleFunc("GET /admin/getprojects", midddleware.RequireLogin(adminPassword, dashboardHandler.GetProjects))
	mux.Handle("GET /admin/api/projects", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.GetProjects)))
	mux.Handle("POST /admin/api/projects", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.CreateProject)))
	mux.Handle("DELETE /admin/api/projects/{id}", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.DeleteProject)))
	mux.Handle("GET /admin/api/projects/{id}/endpoints", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.GetEndpoints)))
	mux.Handle("POST /admin/api/projects/{id}/endpoints", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.CreateEndpoint)))
	mux.Handle("PUT /admin/api/projects/{id}/endpoints/{endpoint_id}", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.UpdateEndpoint)))
	mux.Handle("DELETE /admin/api/projects/{id}/endpoints/{endpoint_id}", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.DeleteEndpoint)))
	mux.Handle("GET /admin/api/projects/{id}/events", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.GetEvents)))
	mux.Handle("GET /admin/api/projects/{id}/jobs", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.GetJobs)))
	mux.Handle("POST /admin/api/projects/{id}/jobs/{job_id}/send", midddleware.APIAuthMiddleware(adminPassword, http.HandlerFunc(dashboardHandler.SendJobNow)))
	mux.Handle("POST /v1/events", midddleware.APIKeyAuthMiddleware(db, midddleware.ProjectRateLimitMiddleware(projectEventLimiter, http.HandlerFunc(eventHandler.Ingest))))

	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		if auth.VerifySessionCookie(r, adminPassword) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		http.ServeFile(w, r, "web/login.html")
	})

	mux.HandleFunc("POST /admin/login", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		if subtle.ConstantTimeCompare([]byte(req.Password), []byte(adminPassword)) != 1 {
			http.Error(w, "wrong password", http.StatusUnauthorized)
			return
		}

		http.SetCookie(w, auth.CreateSessionCookie(adminPassword))
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{
			Name:   auth.CookieName,
			Value:  "",
			Path:   "/",
			MaxAge: -1,
		})
		w.WriteHeader(http.StatusOK)
	})

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("web/static"))))

	mux.Handle("GET /", midddleware.RequireLogin(adminPassword, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Agar root "/" ho to index.html dikhayein, warna requested file (e.g. /projects.html)
		if r.URL.Path == "/" {
			http.ServeFile(w, r, "web/index.html")
			return
		}
		http.FileServer(http.Dir("web")).ServeHTTP(w, r)
	})))
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	serverErrors := make(chan error, 1)
	go func() {
		log.Println("Server running on http://localhost:8080")
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-serverErrors:
		if err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP server stopped: %v", err)
		}
		stop()
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful HTTP shutdown failed: %v", err)
		_ = server.Close()
	}
	jobRunner.Wait()
}

func adminPasswordFromEnv() (string, bool, error) {
	password := os.Getenv(adminPasswordEnv)
	if password == "" {
		randomPassword := make([]byte, minAdminPasswordLength)
		if _, err := rand.Read(randomPassword); err != nil {
			return "", false, fmt.Errorf("generate temporary admin password: %w", err)
		}
		return hex.EncodeToString(randomPassword), true, nil
	}
	if len(password) < minAdminPasswordLength {
		return "", false, fmt.Errorf("%s must contain at least %d bytes", adminPasswordEnv, minAdminPasswordLength)
	}
	return password, false, nil
}
