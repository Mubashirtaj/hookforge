package worker

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"webhook-engine/internal/database"
)

func TestRunnerDispatchesNotifiedDueJob(t *testing.T) {
	db, err := database.Connect(filepath.Join(t.TempDir(), "webhooks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	project, _, err := database.CreateProject(db, "Test", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := database.CreateEndpoint(db, project.ID, "https://hooks.example.test/event", `["*"]`); err != nil {
		t.Fatal(err)
	}

	runner := NewRunner(db, 2, 100)
	runner.client = &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNoContent,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})}
	ctx, cancel := context.WithCancel(context.Background())
	if err := runner.Start(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}

	event, _, err := database.IngestEvent(db, project.ID, "test.event", `{"value":1}`)
	if err != nil {
		cancel()
		runner.Wait()
		t.Fatal(err)
	}
	runner.Notify()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		jobs, err := database.GetProjectJobs(db, project.ID, 10)
		if err != nil {
			cancel()
			runner.Wait()
			t.Fatal(err)
		}
		if len(jobs) == 1 && jobs[0].EventID == event.ID && jobs[0].Status == "success" {
			cancel()
			runner.Wait()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	runner.Wait()
	t.Fatal("delivery job did not reach success")
}
