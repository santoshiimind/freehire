// Package adminstore reads the figures and accounts the admin dashboard shows. It only reads:
// banning and unbanning stay with the moderation queries in platform/db.
//
// The statements are written by hand, so adminstore_integration_test.go runs each of them
// against the migrated schema; a renamed column fails there.
package adminstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrUserNotFound is returned by Detail for an id with no account.
var ErrUserNotFound = errors.New("adminstore: user not found")

// Store runs the dashboard's reads.
type Store struct{ pool *pgxpool.Pool }

// New returns a Store reading from pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Day is the number of accounts created on one date.
type Day struct {
	Day     string `json:"day"`
	Signups int64  `json:"signups"`
}

// Overview is the dashboard's headline figures and the last 30 days of sign-ups.
type Overview struct {
	Users        int64 `json:"users"`
	WithCV       int64 `json:"with_cv"`
	Verified     int64 `json:"verified"`
	Banned       int64 `json:"banned"`
	Paid         int64 `json:"paid"`
	Signups7     int64 `json:"signups_7d"`
	Signups30    int64 `json:"signups_30d"`
	Payments     int64 `json:"payments"`
	RevenuePaise int64 `json:"revenue_paise"`
	Daily        []Day `json:"daily"`
}

// User is one row of the account list.
type User struct {
	ID            int64      `json:"id"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	EmailVerified bool       `json:"email_verified"`
	CreatedAt     time.Time  `json:"created_at"`
	Plan          string     `json:"plan"`
	ProUntil      *time.Time `json:"pro_until"`
	Banned        bool       `json:"banned"`
	// CVUploadedAt is when the user last uploaded their CV; nil means none on file.
	CVUploadedAt *time.Time `json:"cv_uploaded_at"`
}

// Payment is one Razorpay order with the account that made it.
type Payment struct {
	OrderID     string     `json:"order_id"`
	Email       string     `json:"email"`
	Interval    string     `json:"plan_interval"`
	AmountPaise int64      `json:"amount_paise"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	PaidAt      *time.Time `json:"paid_at"`
}

// UserDetail is one account with its ban note and its Razorpay payments.
type UserDetail struct {
	User
	Username     *string    `json:"username"`
	LastActiveAt *time.Time `json:"last_active_at"`
	UltraUntil   *time.Time `json:"ultra_until"`
	BannedAt     *time.Time `json:"banned_at"`
	BanReason    *string    `json:"ban_reason"`
	BannedBy     *string    `json:"banned_by"`
	Payments     []Payment  `json:"payments"`
	// CVCountries is read off the user's CV; the app records no sign-up country.
	SignupCountry *string  `json:"signup_country"`
	CVCountries   []string `json:"cv_countries"`
	// BuilderCVs counts the CVs the user made in the CV builder.
	BuilderCVs int64 `json:"builder_cvs"`
}

// Overview counts accounts, paid Razorpay orders and daily sign-ups.
func (s *Store) Overview(ctx context.Context) (Overview, error) {
	var o Overview
	err := s.pool.QueryRow(ctx, `
SELECT count(*),
       count(resume_uploaded_at),
       count(*) FILTER (WHERE email_verified),
       count(*) FILTER (WHERE banned_at IS NOT NULL),
       count(*) FILTER (WHERE pro_until > now() OR ultra_until > now()),
       count(*) FILTER (WHERE created_at > now() - interval '7 days'),
       count(*) FILTER (WHERE created_at > now() - interval '30 days')
FROM users`).Scan(&o.Users, &o.WithCV, &o.Verified, &o.Banned, &o.Paid, &o.Signups7, &o.Signups30)
	if err != nil {
		return o, err
	}
	if err := s.pool.QueryRow(ctx, `
SELECT count(*), COALESCE(sum(amount_paise), 0) FROM razorpay_payments WHERE status = 'paid'`).
		Scan(&o.Payments, &o.RevenuePaise); err != nil {
		return o, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT to_char(d::date, 'YYYY-MM-DD'), count(u.id)
FROM generate_series(current_date - 29, current_date, interval '1 day') AS d
LEFT JOIN users u ON u.created_at::date = d::date
GROUP BY d ORDER BY d`)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	o.Daily = []Day{}
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Day, &d.Signups); err != nil {
			return o, err
		}
		o.Daily = append(o.Daily, d)
	}
	return o, rows.Err()
}

// Users returns one page of accounts, newest first, and how many match. search matches any
// part of the email. cv narrows the list: "yes" keeps users with a CV on file, "no" those
// without; anything else keeps everyone.
func (s *Store) Users(ctx context.Context, search, cv string, limit, offset int) ([]User, int64, error) {
	if cv != "yes" && cv != "no" {
		cv = ""
	}
	q := "%" + search + "%"
	var total int64
	if err := s.pool.QueryRow(ctx, `
SELECT count(*) FROM users WHERE email ILIKE $1
  AND ($2 = '' OR ($2 = 'yes') = (resume_uploaded_at IS NOT NULL))`, q, cv).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT id, email, role, email_verified, created_at,
       CASE WHEN ultra_until > now() THEN 'ultra' WHEN pro_until > now() THEN 'pro' ELSE 'free' END,
       pro_until, banned_at IS NOT NULL, resume_uploaded_at
FROM users WHERE email ILIKE $1
  AND ($4 = '' OR ($4 = 'yes') = (resume_uploaded_at IS NOT NULL))
ORDER BY created_at DESC LIMIT $2 OFFSET $3`, q, limit, offset, cv)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.EmailVerified, &u.CreatedAt, &u.Plan, &u.ProUntil, &u.Banned, &u.CVUploadedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// Payments returns the 100 newest Razorpay orders.
func (s *Store) Payments(ctx context.Context) ([]Payment, error) {
	return s.payments(ctx, `
SELECT p.order_id, u.email, p.plan_interval, p.amount_paise, p.status, p.created_at, p.paid_at
FROM razorpay_payments p JOIN users u ON u.id = p.user_id
ORDER BY p.created_at DESC LIMIT 100`)
}

func (s *Store) payments(ctx context.Context, query string, args ...any) ([]Payment, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Payment{}
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.OrderID, &p.Email, &p.Interval, &p.AmountPaise, &p.Status, &p.CreatedAt, &p.PaidAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Detail returns one account, or ErrUserNotFound.
func (s *Store) Detail(ctx context.Context, id int64) (UserDetail, error) {
	var u UserDetail
	err := s.pool.QueryRow(ctx, `
SELECT u.id, u.email, u.role, u.email_verified, u.created_at,
       CASE WHEN u.ultra_until > now() THEN 'ultra' WHEN u.pro_until > now() THEN 'pro' ELSE 'free' END,
       u.pro_until, u.banned_at IS NOT NULL,
       u.username, u.last_active_at, u.ultra_until, u.banned_at, u.ban_reason, b.email, u.resume_countries, u.signup_country,
       u.resume_uploaded_at, (SELECT count(*) FROM cvs WHERE cvs.user_id = u.id)
FROM users u LEFT JOIN users b ON b.id = u.banned_by
WHERE u.id = $1`, id).Scan(&u.ID, &u.Email, &u.Role, &u.EmailVerified, &u.CreatedAt, &u.Plan,
		&u.ProUntil, &u.Banned, &u.Username, &u.LastActiveAt, &u.UltraUntil, &u.BannedAt, &u.BanReason, &u.BannedBy, &u.CVCountries, &u.SignupCountry,
		&u.CVUploadedAt, &u.BuilderCVs)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrUserNotFound
	}
	if err != nil {
		return u, err
	}
	if u.CVCountries == nil {
		u.CVCountries = []string{}
	}
	u.Payments, err = s.payments(ctx, `
SELECT p.order_id, u.email, p.plan_interval, p.amount_paise, p.status, p.created_at, p.paid_at
FROM razorpay_payments p JOIN users u ON u.id = p.user_id
WHERE p.user_id = $1 ORDER BY p.created_at DESC LIMIT 50`, id)
	return u, err
}
