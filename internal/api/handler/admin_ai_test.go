package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/ai/byok"
	"github.com/strelov1/freehire/internal/ai/gatewayadmin"
	"github.com/strelov1/freehire/internal/ai/sitekey"
	"github.com/strelov1/freehire/internal/identity/adminstore"
)

// fakeSites answers every write with err and reports the given spend.
type fakeSites struct {
	err   error
	spend []sitekey.Spend
}

func (f fakeSites) List(context.Context) ([]sitekey.Key, error) {
	return []sitekey.Key{}, f.err
}

func (f fakeSites) Add(context.Context, sitekey.Input) error {
	return f.err
}

func (f fakeSites) SetActive(context.Context, int64, bool) error {
	return f.err
}

func (f fakeSites) Delete(context.Context, int64) error {
	return f.err
}

func (f fakeSites) Spend(context.Context, int) ([]sitekey.Spend, error) {
	return f.spend, f.err
}

func adminAIApp(gateway *gatewayadmin.Client, rows []adminstore.AIUse, usageErr error, sites ...fakeSites) *fiber.App {
	fake := fakeSites{}
	if len(sites) > 0 {
		fake = sites[0]
	}
	h := &adminAIHandlers{gateway: gateway, sites: fake, usage: func(context.Context, int) ([]adminstore.AIUse, error) {
		return rows, usageErr
	}}
	pass := func(c *fiber.Ctx) error { return c.Next() }
	app := fiber.New()
	h.register(app, middleware{cookie: pass, admin: pass})
	return app
}

func adminAICall(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

var adminAIRows = []adminstore.AIUse{
	{UserID: 1, Email: "a@example.test", Day: "2026-01-02", Feature: "tailor", Used: 1},
	{UserID: 2, Email: "b@example.test", KeyID: "vk-2", Day: "2026-01-01", Feature: "match", Used: 4},
}

func TestAdminAIWithoutAGatewayStillCountsActions(t *testing.T) {
	app := adminAIApp(nil, adminAIRows, nil)

	status, body := adminAICall(t, app, http.MethodGet, "/admin/ai/usage?days=500", "")
	if status != 200 || !strings.Contains(body, `"days":90`) || !strings.Contains(body, `"connected":false`) ||
		strings.Index(body, "b@example.test") > strings.Index(body, "a@example.test") {
		t.Errorf("usage = %d %s", status, body)
	}
	if status, body = adminAICall(t, app, http.MethodGet, "/admin/ai/providers", ""); status != 200 ||
		!strings.Contains(body, `"connected":false`) {
		t.Errorf("providers = %d %s", status, body)
	}
	if status, _ = adminAICall(t, app, http.MethodPost, "/admin/ai/providers/openai/keys", `{}`); status != 503 {
		t.Errorf("add without a gateway = %d, want 503", status)
	}

	failing := adminAIApp(nil, nil, errors.New("db down"))
	if status, _ = adminAICall(t, failing, http.MethodGet, "/admin/ai/usage", ""); status != 500 {
		t.Errorf("unreadable usage = %d, want 500", status)
	}
}

func TestAdminAIManagesKeysThroughTheGateway(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/providers":
			_, _ = io.WriteString(w, `{"providers":[{"name":"deepseek"}]}`)
		case "/api/logs/stats":
			_, _ = io.WriteString(w, `{"total_requests":7,"total_cost":0.5}`)
		default:
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	defer srv.Close()
	app := adminAIApp(gatewayadmin.New(srv.URL, "admin", "pw"), adminAIRows, nil)

	status, body := adminAICall(t, app, http.MethodGet, "/admin/ai/usage", "")
	if status != 200 || !strings.Contains(body, `"connected":true`) || !strings.Contains(body, `"total_cost":0.5`) {
		t.Errorf("usage = %d %s", status, body)
	}
	if status, body = adminAICall(t, app, http.MethodGet, "/admin/ai/providers", ""); status != 200 {
		t.Errorf("providers = %d %s", status, body)
	}

	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPost, "/admin/ai/providers/openai/keys", `{"name":"main","value":"sk-12345678"}`, 204},
		{http.MethodPost, "/admin/ai/providers/openai/keys", `{"name":"","value":"sk-12345678"}`, 400},
		{http.MethodPost, "/admin/ai/providers/openai/keys", `not json`, 400},
		{http.MethodPost, "/admin/ai/providers/nope/keys", `{"name":"main","value":"sk-12345678"}`, 400},
		{http.MethodPatch, "/admin/ai/providers/openai/keys/k1", `{"enabled":false}`, 204},
		{http.MethodPatch, "/admin/ai/providers/openai/keys/k1", `{}`, 400},
		{http.MethodPatch, "/admin/ai/providers/nope/keys/k1", `{"enabled":true}`, 400},
		{http.MethodDelete, "/admin/ai/providers/openai/keys/k1", "", 204},
		{http.MethodDelete, "/admin/ai/providers/nope/keys/k1", "", 400},
	} {
		if status, body := adminAICall(t, app, tc.method, tc.path, tc.body); status != tc.want {
			t.Errorf("%s %s %q = %d %s, want %d", tc.method, tc.path, tc.body, status, body, tc.want)
		}
	}

	srv.Close()
	for _, tc := range [][3]string{
		{http.MethodGet, "/admin/ai/providers", ""},
		{http.MethodPost, "/admin/ai/providers/openai/keys", `{"name":"main","value":"sk-12345678"}`},
		{http.MethodPatch, "/admin/ai/providers/openai/keys/k1", `{"enabled":true}`},
		{http.MethodDelete, "/admin/ai/providers/openai/keys/k1", ""},
	} {
		if status, _ := adminAICall(t, app, tc[0], tc[1], tc[2]); status != 502 {
			t.Errorf("%s %s with the gateway down = %d, want 502", tc[0], tc[1], status)
		}
	}
	if status, body := adminAICall(t, app, http.MethodGet, "/admin/ai/usage", ""); status != 200 ||
		!strings.Contains(body, `"connected":false`) {
		t.Errorf("usage with the gateway down = %d %s", status, body)
	}
}

func TestAdminAISiteKeys(t *testing.T) {
	spend := []sitekey.Spend{{UserID: 1, Calls: 2, CostUSD: 0.25}, {Calls: 1, CostUSD: 0.5}}
	app := adminAIApp(nil, adminAIRows, nil, fakeSites{spend: spend})
	status, body := adminAICall(t, app, http.MethodGet, "/admin/ai/usage", "")
	if status != 200 || !strings.Contains(body, `"cost_usd":0.75`) || !strings.Contains(body, "not signed in") {
		t.Errorf("usage = %d %s", status, body)
	}

	for _, tc := range []struct {
		err                error
		method, path, body string
		want               int
	}{
		{nil, http.MethodGet, "/admin/ai/site-keys", "", 200},
		{errors.New("db"), http.MethodGet, "/admin/ai/site-keys", "", 500},
		{nil, http.MethodPost, "/admin/ai/site-keys", `{"name":"n"}`, 204},
		{nil, http.MethodPost, "/admin/ai/site-keys", `nope`, 400},
		{byok.ErrInvalid, http.MethodPost, "/admin/ai/site-keys", `{}`, 400},
		{sitekey.ErrUnavailable, http.MethodPost, "/admin/ai/site-keys", `{}`, 503},
		{nil, http.MethodPatch, "/admin/ai/site-keys/1", `{"active":true}`, 204},
		{nil, http.MethodPatch, "/admin/ai/site-keys/1", `{}`, 400},
		{nil, http.MethodPatch, "/admin/ai/site-keys/x", `{"active":true}`, 400},
		{sitekey.ErrNotFound, http.MethodPatch, "/admin/ai/site-keys/1", `{"active":true}`, 404},
		{nil, http.MethodDelete, "/admin/ai/site-keys/1", "", 204},
		{nil, http.MethodDelete, "/admin/ai/site-keys/0", "", 400},
		{sitekey.ErrNotFound, http.MethodDelete, "/admin/ai/site-keys/1", "", 404},
	} {
		app := adminAIApp(nil, nil, nil, fakeSites{err: tc.err})
		if status, body := adminAICall(t, app, tc.method, tc.path, tc.body); status != tc.want {
			t.Errorf("%s %s (%v) = %d %s, want %d", tc.method, tc.path, tc.err, status, body, tc.want)
		}
	}
}
