package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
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
