//go:build integration

package razorpay

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/strelov1/freehire/internal/platform/testdb"
	"github.com/strelov1/freehire/internal/platform/tokencrypt"
)

// Made-up values; nothing outside the test server sees them.
const (
	testSecret = "made-up-test-secret" //nolint:gosec // not a credential
	liveSecret = "made-up-live-secret" //nolint:gosec // not a credential
)

func TestDashboardKeysSwitchBetweenTestAndLive(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	cipher, err := tokencrypt.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, secret, _ := r.BasicAuth(); secret == "refused-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"id":"order_1"}`))
	}))
	defer api.Close()

	s := New(Config{MonthlyPaise: 49900, AnnualPaise: 399900}, pool, cipher)
	s.base = api.URL

	var admin int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('boss@example.test') RETURNING id`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	if s.Public(ctx).Enabled {
		t.Fatal("enabled with no keys anywhere")
	}
	var refused InputError
	for name, err := range map[string]error{
		"wrong prefix":  s.SaveKeys(ctx, ModeLive, KeyInput{KeyID: "rzp_test_a", KeySecret: testSecret}, admin),
		"bad pair":      s.SaveKeys(ctx, ModeTest, KeyInput{KeyID: "rzp_test_a", KeySecret: "refused-secret"}, admin),
		"nothing saved": s.Switch(ctx, ModeLive),
		"bad mode":      s.Switch(ctx, "other"),
	} {
		if !errors.As(err, &refused) {
			t.Errorf("%s: got %v, want a refusal", name, err)
		}
	}

	if err := s.SaveKeys(ctx, ModeTest, KeyInput{KeyID: "rzp_test_a", KeySecret: testSecret, WebhookSecret: "hook-t"}, admin); err != nil {
		t.Fatalf("save test: %v", err)
	}
	if err := s.SaveKeys(ctx, ModeLive, KeyInput{KeyID: "rzp_live_b", KeySecret: liveSecret, WebhookSecret: "hook-l"}, admin); err != nil {
		t.Fatalf("save live: %v", err)
	}
	// Saving again without a webhook secret keeps the saved one.
	if err := s.SaveKeys(ctx, ModeLive, KeyInput{KeyID: "rzp_live_c", KeySecret: liveSecret}, admin); err != nil {
		t.Fatalf("replace live: %v", err)
	}

	if err := s.Switch(ctx, ModeTest); err != nil {
		t.Fatal(err)
	}
	order, err := s.CreateOrder(ctx, admin, IntervalMonth)
	if err != nil || order.KeyID != "rzp_test_a" {
		t.Fatalf("CreateOrder = %+v, %v, want the test key", order, err)
	}
	// In test mode a live payment still in flight is accepted too.
	body := []byte(`{"event":"other"}`)
	for _, secret := range []string{"hook-t", "hook-l"} {
		if err := s.HandleWebhook(ctx, body, sign(secret, string(body))); err != nil {
			t.Errorf("test mode, %s: %v", secret, err)
		}
	}

	if err := s.Switch(ctx, ModeLive); err != nil {
		t.Fatal(err)
	}
	if got := s.Public(ctx); got.KeyID != "rzp_live_c" {
		t.Fatalf("Public = %+v, want the live key", got)
	}
	// Once live, a test payment buys nothing.
	if _, err := s.Verify(ctx, admin, "order_1", "pay_1", sign(testSecret, "order_1|pay_1")); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("test signature in live mode: %v", err)
	}
	if err := s.HandleWebhook(ctx, body, sign("hook-t", string(body))); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("test webhook in live mode: %v", err)
	}
	if _, err := s.Verify(ctx, admin, "order_1", "pay_1", sign(liveSecret, "order_1|pay_1")); err != nil {
		t.Fatalf("live signature: %v", err)
	}

	st, err := s.Status(ctx)
	if err != nil || st.Active != ModeLive || !st.CanStore || !st.Keys[0].Saved || !st.Keys[1].HasWebhookSecret {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	if err := s.Switch(ctx, ModeServer); err != nil {
		t.Fatal(err)
	}
	if s.Public(ctx).Enabled {
		t.Fatal("server position with no environment keys must be off")
	}
}
