package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

func TestGuestBudgetBoundsEachAddressAndEveryone(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	b := newGuestBudget(2, 3)
	b.now = func() time.Time { return now }

	for i, tc := range []struct {
		address string
		want    bool
	}{{"a", true}, {"a", true}, {"a", false}, {"b", true}, {"c", false}} {
		if got := b.allow(tc.address); got != tc.want {
			t.Errorf("call %d from %s: allowed = %v, want %v", i, tc.address, got, tc.want)
		}
	}
	now = now.Add(24 * time.Hour)
	if !b.allow("a") {
		t.Error("the next day did not start over")
	}
	var none *guestBudget
	if !none.allow("a") {
		t.Error("no budget refused a call")
	}
}

func TestGuestBudgetRefusesByCloudflareAddress(t *testing.T) {
	app := fiber.New()
	app.Get("/", newGuestBudget(1, 10).limit, func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	for _, tc := range []struct {
		address string
		want    int
	}{{"1.1.1.1", 200}, {"1.1.1.1", 429}, {"2.2.2.2", 200}} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		req.Header.Set("CF-Connecting-IP", tc.address)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.address, resp.StatusCode, tc.want)
		}
	}
}
