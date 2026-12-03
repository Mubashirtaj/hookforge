package worker

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"sync"
	"time"
	"webhook-engine/internal/database"
)

type Runner struct {
	db        *sql.DB
	jobs      chan database.DeliveryTask
	notify    chan struct{}
	workers   int
	client    *http.Client
	waitGroup sync.WaitGroup
}

func NewRunner(db *sql.DB, workerCount, queueSize int) *Runner {
	if workerCount <= 0 {
		workerCount = 5
	}
	if queueSize <= 0 {
		queueSize = 100
	}
	return &Runner{
		db:      db,
		jobs:    make(chan database.DeliveryTask, queueSize),
		notify:  make(chan struct{}, 1),
		workers: workerCount,
		client:  newSafeHTTPClient(),
	}
}

func (r *Runner) Notify() {
	select {
	case r.notify <- struct{}{}:
	default:
	}
}

func (r *Runner) Start(ctx context.Context) error {
	if err := database.ResetProcessingJobs(r.db); err != nil {
		return err
	}
	r.waitGroup.Add(1)
	go r.poll(ctx)
	for range r.workers {
		r.waitGroup.Add(1)
		go r.work(ctx)
	}
	return nil
}

func (r *Runner) Wait() {
	r.waitGroup.Wait()
	if err := database.ResetProcessingJobs(r.db); err != nil {
		log.Printf("requeue unfinished delivery jobs: %v", err)
	}
}

func (r *Runner) poll(ctx context.Context) {
	defer r.waitGroup.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	r.enqueueDue(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.enqueueDue(ctx)
		case <-r.notify:
			r.enqueueDue(ctx)
		}
	}
}

func (r *Runner) enqueueDue(ctx context.Context) {
	available := cap(r.jobs) - len(r.jobs)
	if available <= 0 {
		return
	}
	jobs, err := database.ClaimDueJobs(r.db, available)
	if err != nil {
		log.Printf("poll due delivery jobs: %v", err)
		return
	}
	for _, job := range jobs {
		select {
		case r.jobs <- job:
		case <-ctx.Done():
			return
		}
	}
}

func (r *Runner) work(ctx context.Context) {
	defer r.waitGroup.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-r.jobs:
			r.deliver(ctx, job)
		}
	}
}

func (r *Runner) deliver(ctx context.Context, job database.DeliveryTask) {
	responseCode, err := sendWebhook(ctx, r.client, job)
	if err == nil {
		if updateErr := database.MarkJobSucceeded(r.db, job.JobID, responseCode); updateErr != nil {
			log.Printf("mark delivery job %s successful: %v", job.JobID, updateErr)
		}
		return
	}
	if ctx.Err() != nil {
		return
	}
	var responseCodePtr *int
	if responseCode != 0 {
		responseCodePtr = &responseCode
	}
	if updateErr := database.MarkJobFailed(r.db, job.JobID, job.AttemptCount, responseCodePtr, err.Error()); updateErr != nil {
		log.Printf("mark delivery job %s failed: %v", job.JobID, updateErr)
		return
	}
	log.Printf("delivery job %s failed (attempt %d): %v", job.JobID, job.AttemptCount+1, err)
}
