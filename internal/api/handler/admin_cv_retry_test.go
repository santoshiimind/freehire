package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/candidate/resume"
)

func TestCVRetryReadsTheFailedOnesUpToTheLimit(t *testing.T) {
	read := make(chan int64, 10)
	h := &cvRetryHandlers{
		failed: func(_ context.Context, limit int) ([]int64, int, error) {
			ids := []int64{7, 8, 9}
			return ids[:min(limit, len(ids))], len(ids), nil
		},
		read: func(_ context.Context, id int64) error { read <- id; return nil },
	}
	app := fiber.New()
	app.Post("/", h.retry)

	resp, err := app.Test(httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/?limit=2", nil))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != fiber.StatusAccepted {
		t.Fatalf("status = %d, want 202", resp.StatusCode)
	}
	for _, want := range []int64{7, 8} {
		select {
		case got := <-read:
			if got != want {
				t.Errorf("read user %d, want %d", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("user %d was not read", want)
		}
	}
	select {
	case got := <-read:
		t.Errorf("read user %d past the limit", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestCVRetryRoutesReportTheCountAndFailures(t *testing.T) {
	var broken error
	h := &cvRetryHandlers{failed: func(context.Context, int) ([]int64, int, error) { return nil, 3, broken }}
	pass := func(c *fiber.Ctx) error { return c.Next() }
	app := fiber.New()
	h.register(app, middleware{cookie: pass, admin: pass})

	call := func(method string) (int, string) {
		resp, err := app.Test(httptest.NewRequestWithContext(context.Background(), method, "/admin/ai/cv-retry", nil))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}

	if status, body := call(http.MethodGet); status != fiber.StatusOK || !strings.Contains(body, `"failed":3`) {
		t.Errorf("count = %d %s, want 200 with 3 failed", status, body)
	}
	broken = errors.New("database down")
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if status, _ := call(method); status != fiber.StatusInternalServerError {
			t.Errorf("%s with a broken store = %d, want 500", method, status)
		}
	}
}

func TestRereadCVSettlesTheOutcomeOnTheAccount(t *testing.T) {
	repo := &fakeResumeRepo{}
	h := &resumeHandlers{resume: resume.New(newFakeResumeBlobs(), repo)}
	if err := h.rereadCV(context.Background(), 1); err == nil {
		t.Error("an account with no CV was read")
	}
	if _, err := h.resume.Put(context.Background(), 1, "text/plain; charset=utf-8", []byte(addCVText)); err != nil {
		t.Fatal(err)
	}

	// No extractor is configured, so the read ends as failed again rather than staying pending.
	if err := h.rereadCV(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if repo.extractStatus != resume.ExtractStatusFailed {
		t.Errorf("status = %q, want %q", repo.extractStatus, resume.ExtractStatusFailed)
	}
}

func TestCVRetryRefusesASecondBatchWhileOneRuns(t *testing.T) {
	release := make(chan struct{})
	h := &cvRetryHandlers{
		failed: func(context.Context, int) ([]int64, int, error) { return []int64{1}, 1, nil },
		read:   func(context.Context, int64) error { <-release; return nil },
	}
	app := fiber.New()
	app.Post("/", h.retry)
	post := func() int {
		resp, err := app.Test(httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", nil))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	if got := post(); got != fiber.StatusAccepted {
		t.Fatalf("first batch = %d, want 202", got)
	}
	if got := post(); got != fiber.StatusConflict {
		t.Errorf("second batch = %d, want 409", got)
	}
	close(release)
	for deadline := time.Now().Add(time.Second); h.running.Load(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the finished batch still counts as running")
		}
	}
	if got := post(); got != fiber.StatusAccepted {
		t.Errorf("batch after the first ended = %d, want 202", got)
	}
}
