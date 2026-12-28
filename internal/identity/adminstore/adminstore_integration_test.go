//go:build integration

package adminstore_test

import (
	"context"
	"errors"
	"testing"

	"github.com/strelov1/freehire/internal/identity/adminstore"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestStoreReadsAccountsAndPayments(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	store := adminstore.New(pool)

	var withCV, withoutCV int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, resume_uploaded_at, pro_until_granted)
		VALUES ('with-cv@example.test', now(), now() + interval '1 day') RETURNING id`).Scan(&withCV); err != nil {
		t.Fatalf("insert user with a CV: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('no-cv@example.test') RETURNING id`).Scan(&withoutCV); err != nil {
		t.Fatalf("insert user without a CV: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO razorpay_payments (order_id, user_id, plan_interval, amount_paise, status, paid_at)
		VALUES ('order_paid', $1, 'month', 19900, 'paid', now()), ('order_open', $2, 'year', 199900, 'created', NULL)`,
		withCV, withoutCV); err != nil {
		t.Fatalf("insert payments: %v", err)
	}

	o, err := store.Overview(ctx)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if o.Users != 2 || o.WithCV != 1 || o.Paid != 1 || o.Signups7 != 2 {
		t.Errorf("accounts = %+v, want 2 users, 1 with a CV, 1 paid, 2 this week", o)
	}
	if o.Payments != 1 || o.RevenuePaise != 19900 {
		t.Errorf("payments = %d / %d paise, want the one paid order", o.Payments, o.RevenuePaise)
	}
	if len(o.Daily) != 30 || o.Daily[29].Signups != 2 {
		t.Errorf("daily = %+v, want 30 days ending with today's 2 sign-ups", o.Daily)
	}

	for _, tc := range []struct {
		search, cv string
		want       int64
	}{{"", "", 2}, {"", "yes", 1}, {"", "no", 1}, {"", "junk", 2}, {"with-cv", "", 1}} {
		users, total, err := store.Users(ctx, tc.search, tc.cv, 1, 0)
		if err != nil {
			t.Fatalf("Users(%q, %q): %v", tc.search, tc.cv, err)
		}
		if total != tc.want || len(users) != 1 {
			t.Errorf("Users(%q, %q) = %d rows of %d, want 1 of %d", tc.search, tc.cv, len(users), total, tc.want)
		}
	}

	payments, err := store.Payments(ctx)
	if err != nil || len(payments) != 2 {
		t.Fatalf("Payments = %v, %v, want both orders", payments, err)
	}

	u, err := store.Detail(ctx, withCV)
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if u.Email != "with-cv@example.test" || u.Plan != "pro" || u.CVCountries == nil {
		t.Errorf("Detail = %+v, want the pro account with an empty country list", u)
	}
	if len(u.Payments) != 1 || u.Payments[0].OrderID != "order_paid" {
		t.Errorf("Detail payments = %+v, want this account's order only", u.Payments)
	}

	if _, err := store.Detail(ctx, withoutCV+1000); !errors.Is(err, adminstore.ErrUserNotFound) {
		t.Errorf("Detail of no account = %v, want ErrUserNotFound", err)
	}
}

func TestStoreReadsAIUsage(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	store := adminstore.New(pool)

	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, llm_key_id) VALUES ('ai@example.test', 'vk-1') RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO usage_daily (user_id, feature, day, used)
		VALUES ($1, 'tailor', current_date, 2), ($1, 'match', current_date - 40, 5)`, id); err != nil {
		t.Fatalf("insert usage: %v", err)
	}

	got, err := store.AIUsage(ctx, 30)
	if err != nil {
		t.Fatalf("AIUsage: %v", err)
	}
	if len(got) != 1 || got[0].UserID != id || got[0].KeyID != "vk-1" || got[0].Feature != "tailor" || got[0].Used != 2 {
		t.Errorf("AIUsage = %+v, want today's two tailoring runs only", got)
	}
}

func TestStoreReadsFailedResumeUsers(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	store := adminstore.New(pool)

	var older, newer int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, resume_extract_status, resume_uploaded_at)
		VALUES ('older@example.test', 'failed', now() - interval '1 day') RETURNING id`).Scan(&older); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (email, resume_extract_status, resume_uploaded_at)
		VALUES ('newer@example.test', 'failed', now()) RETURNING id`).Scan(&newer); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (email, resume_extract_status, resume_uploaded_at)
		VALUES ('fine@example.test', 'ok', now())`); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	ids, total, err := store.FailedResumeUsers(ctx, 1)
	if err != nil {
		t.Fatalf("FailedResumeUsers: %v", err)
	}
	if total != 2 || len(ids) != 1 || ids[0] != newer {
		t.Errorf("FailedResumeUsers = %v of %d, want [%d] of 2 (older is %d)", ids, total, newer, older)
	}
}
