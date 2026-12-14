package handler

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// adminHandlers serves the admin dashboard: read-only overview figures, a searchable user list
// and the Razorpay payments. Plain Fiber routes outside the generated contract (private to the
// /admin page), cookie-authenticated and gated on the admin role, which the moderator gate does
// not admit.
type adminHandlers struct{ pool *pgxpool.Pool }

func newAdminHandlers(pool *pgxpool.Pool) *adminHandlers { return &adminHandlers{pool: pool} }

func (h *adminHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/admin/overview", mw.cookie, mw.admin, h.overview)
	api.Get("/admin/users", mw.cookie, mw.admin, h.users)
	api.Get("/admin/payments", mw.cookie, mw.admin, h.payments)
}

type adminDay struct {
	Day     string `json:"day"`
	Signups int64  `json:"signups"`
}

func (h *adminHandlers) overview(c *fiber.Ctx) error {
	ctx := c.UserContext()
	var o struct {
		Users        int64 `json:"users"`
		Verified     int64 `json:"verified"`
		Banned       int64 `json:"banned"`
		Paid         int64 `json:"paid"`
		Signups7     int64 `json:"signups_7d"`
		Signups30    int64 `json:"signups_30d"`
		Payments     int64 `json:"payments"`
		RevenuePaise int64 `json:"revenue_paise"`
		Daily        []adminDay `json:"daily"`
	}
	err := h.pool.QueryRow(ctx, `
SELECT count(*),
       count(*) FILTER (WHERE email_verified),
       count(*) FILTER (WHERE banned_at IS NOT NULL),
       count(*) FILTER (WHERE pro_until > now() OR ultra_until > now()),
       count(*) FILTER (WHERE created_at > now() - interval '7 days'),
       count(*) FILTER (WHERE created_at > now() - interval '30 days')
FROM users`).Scan(&o.Users, &o.Verified, &o.Banned, &o.Paid, &o.Signups7, &o.Signups30)
	if err != nil {
		return err
	}
	if err := h.pool.QueryRow(ctx, `
SELECT count(*), COALESCE(sum(amount_paise), 0) FROM razorpay_payments WHERE status = 'paid'`).
		Scan(&o.Payments, &o.RevenuePaise); err != nil {
		return err
	}
	rows, err := h.pool.Query(ctx, `
SELECT to_char(d::date, 'YYYY-MM-DD'), count(u.id)
FROM generate_series(current_date - 29, current_date, interval '1 day') AS d
LEFT JOIN users u ON u.created_at::date = d::date
GROUP BY d ORDER BY d`)
	if err != nil {
		return err
	}
	defer rows.Close()
	o.Daily = []adminDay{}
	for rows.Next() {
		var d adminDay
		if err := rows.Scan(&d.Day, &d.Signups); err != nil {
			return err
		}
		o.Daily = append(o.Daily, d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": o})
}

type adminUser struct {
	ID            int64      `json:"id"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	EmailVerified bool       `json:"email_verified"`
	CreatedAt     time.Time  `json:"created_at"`
	Plan          string     `json:"plan"`
	ProUntil      *time.Time `json:"pro_until"`
	Banned        bool       `json:"banned"`
}

func (h *adminHandlers) users(c *fiber.Ctx) error {
	limit := c.QueryInt("limit", 50)
	if limit < 1 || limit > 200 {
		limit = 50
	}
	offset := c.QueryInt("offset", 0)
	if offset < 0 {
		offset = 0
	}
	q := "%" + c.Query("q") + "%"
	var total int64
	if err := h.pool.QueryRow(c.UserContext(), `SELECT count(*) FROM users WHERE email ILIKE $1`, q).Scan(&total); err != nil {
		return err
	}
	rows, err := h.pool.Query(c.UserContext(), `
SELECT id, email, role, email_verified, created_at,
       CASE WHEN ultra_until > now() THEN 'ultra' WHEN pro_until > now() THEN 'pro' ELSE 'free' END,
       pro_until, banned_at IS NOT NULL
FROM users WHERE email ILIKE $1
ORDER BY created_at DESC LIMIT $2 OFFSET $3`, q, limit, offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []adminUser{}
	for rows.Next() {
		var u adminUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.EmailVerified, &u.CreatedAt, &u.Plan, &u.ProUntil, &u.Banned); err != nil {
			return err
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": out, "meta": fiber.Map{"total": total, "limit": limit, "offset": offset}})
}

type adminPayment struct {
	OrderID    string     `json:"order_id"`
	Email      string     `json:"email"`
	Interval   string     `json:"plan_interval"`
	AmountPaise int64     `json:"amount_paise"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	PaidAt     *time.Time `json:"paid_at"`
}

func (h *adminHandlers) payments(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.UserContext(), `
SELECT p.order_id, u.email, p.plan_interval, p.amount_paise, p.status, p.created_at, p.paid_at
FROM razorpay_payments p JOIN users u ON u.id = p.user_id
ORDER BY p.created_at DESC LIMIT 100`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []adminPayment{}
	for rows.Next() {
		var p adminPayment
		if err := rows.Scan(&p.OrderID, &p.Email, &p.Interval, &p.AmountPaise, &p.Status, &p.CreatedAt, &p.PaidAt); err != nil {
			return err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": out})
}
