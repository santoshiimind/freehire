package handler

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/identity/razorpay"
)

// fakeRazorpayKeys answers every call with err.
type fakeRazorpayKeys struct{ err error }

func (f fakeRazorpayKeys) Status(context.Context) (razorpay.Status, error) {
	return razorpay.Status{Active: razorpay.ModeServer}, f.err
}

func (f fakeRazorpayKeys) SaveKeys(context.Context, string, razorpay.KeyInput, int64) error {
	return f.err
}

func (f fakeRazorpayKeys) Switch(context.Context, string) error {
	return f.err
}

func TestAdminRazorpayRoutes(t *testing.T) {
	calls := []struct {
		method, path, body string
		ok                 int
	}{
		{http.MethodGet, "/admin/razorpay/keys", "", http.StatusOK},
		{http.MethodPut, "/admin/razorpay/keys/test", `{"key_id":"rzp_test_a"}`, http.StatusNoContent},
		{http.MethodPost, "/admin/razorpay/mode", `{"mode":"live"}`, http.StatusNoContent},
	}
	for _, tc := range []struct {
		err  error
		want int
	}{
		{nil, 0},
		{razorpay.InputError("no"), http.StatusBadRequest},
		{razorpay.ErrCannotStore, http.StatusServiceUnavailable},
		{errors.New("broken"), http.StatusInternalServerError},
	} {
		app := fiber.New()
		signedIn := func(c *fiber.Ctx) error { c.Locals(auth.LocalsUserID, int64(7)); return c.Next() }
		pass := func(c *fiber.Ctx) error { return c.Next() }
		(&adminRazorpayHandlers{keys: fakeRazorpayKeys{tc.err}}).register(app, middleware{cookie: signedIn, admin: pass})
		for _, call := range calls {
			want := tc.want
			if want == 0 {
				want = call.ok
			}
			if got, body := adminAICall(t, app, call.method, call.path, call.body); got != want {
				t.Errorf("%s %s with %v: status %d %s, want %d", call.method, call.path, tc.err, got, body, want)
			}
		}
	}
}
