package handler

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/pgconv"
)

// adminHandlers serves the admin dashboard: read-only overview figures, a searchable user list
// and the Razorpay payments. Plain Fiber routes outside the generated contract (private to the
// /admin page), cookie-authenticated and gated on the admin role, which the moderator gate does
// not admit.
type adminHandlers struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func newAdminHandlers(pool *pgxpool.Pool, queries *db.Queries) *adminHandlers {
	return &adminHandlers{pool: pool, queries: queries}
}

func (h *adminHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/admin/overview", mw.cookie, mw.admin, h.overview)
	api.Get("/admin/users", mw.cookie, mw.admin, h.users)
	api.Get("/admin/payments", mw.cookie, mw.admin, h.payments)
	api.Get("/admin/users/:id", mw.cookie, mw.admin, h.userDetail)
	api.Post("/admin/users/:id/ban", mw.cookie, mw.admin, h.ban)
	api.Post("/admin/users/:id/unban", mw.cookie, mw.admin, h.unban)
}

type adminDay struct {
	Day     string `json:"day"`
	Signups int64  `json:"signups"`
}

func (h *adminHandlers) overview(c *fiber.Ctx) error {
	ctx := c.UserContext()
	var o struct {
		Users        int64      `json:"users"`
		WithCV       int64      `json:"with_cv"`
		Verified     int64      `json:"verified"`
		Banned       int64      `json:"banned"`
		Paid         int64      `json:"paid"`
		Signups7     int64      `json:"signups_7d"`
		Signups30    int64      `json:"signups_30d"`
		Payments     int64      `json:"payments"`
		RevenuePaise int64      `json:"revenue_paise"`
		Daily        []adminDay `json:"daily"`
	}
	err := h.pool.QueryRow(ctx, `
SELECT count(*),
       count(resume_uploaded_at),
       count(*) FILTER (WHERE email_verified),
       count(*) FILTER (WHERE banned_at IS NOT NULL),
       count(*) FILTER (WHERE pro_until > now() OR ultra_until > now()),
       count(*) FILTER (WHERE created_at > now() - interval '7 days'),
       count(*) FILTER (WHERE created_at > now() - interval '30 days')
FROM users`).Scan(&o.Users, &o.WithCV, &o.Verified, &o.Banned, &o.Paid, &o.Signups7, &o.Signups30)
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
	// CVUploadedAt is when the user last uploaded their CV; nil means none on file.
	CVUploadedAt *time.Time `json:"cv_uploaded_at"`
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
	// cv narrows the list: "yes" keeps users with a CV on file, "no" those without; anything
	// else keeps everyone.
	cv := c.Query("cv")
	var total int64
	if err := h.pool.QueryRow(c.UserContext(), `
SELECT count(*) FROM users WHERE email ILIKE $1
  AND ($2 = '' OR ($2 = 'yes') = (resume_uploaded_at IS NOT NULL))`, q, cvFilter(cv)).Scan(&total); err != nil {
		return err
	}
	rows, err := h.pool.Query(c.UserContext(), `
SELECT id, email, role, email_verified, created_at,
       CASE WHEN ultra_until > now() THEN 'ultra' WHEN pro_until > now() THEN 'pro' ELSE 'free' END,
       pro_until, banned_at IS NOT NULL, resume_uploaded_at
FROM users WHERE email ILIKE $1
  AND ($4 = '' OR ($4 = 'yes') = (resume_uploaded_at IS NOT NULL))
ORDER BY created_at DESC LIMIT $2 OFFSET $3`, q, limit, offset, cvFilter(cv))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []adminUser{}
	for rows.Next() {
		var u adminUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.EmailVerified, &u.CreatedAt, &u.Plan, &u.ProUntil, &u.Banned, &u.CVUploadedAt); err != nil {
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

// cvFilter normalises the cv query value to "yes", "no" or "" (no filter).
func cvFilter(v string) string {
	if v == "yes" || v == "no" {
		return v
	}
	return ""
}

type adminPayment struct {
	OrderID     string     `json:"order_id"`
	Email       string     `json:"email"`
	Interval    string     `json:"plan_interval"`
	AmountPaise int64      `json:"amount_paise"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	PaidAt      *time.Time `json:"paid_at"`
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

type adminUserDetail struct {
	adminUser
	Username     *string        `json:"username"`
	LastActiveAt *time.Time     `json:"last_active_at"`
	UltraUntil   *time.Time     `json:"ultra_until"`
	BannedAt     *time.Time     `json:"banned_at"`
	BanReason    *string        `json:"ban_reason"`
	BannedBy     *string        `json:"banned_by"`
	Payments     []adminPayment `json:"payments"`
	// CVCountries is read off the user's CV; the app records no sign-up country.
	SignupCountry *string  `json:"signup_country"`
	CVCountries   []string `json:"cv_countries"`
	// BuilderCVs counts the CVs the user made in the CV builder.
	BuilderCVs int64 `json:"builder_cvs"`
}

// maxAdminBanReason bounds the note left with a ban; only admins and moderators ever see it.
const maxAdminBanReason = 500

func adminUserID(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid user id")
	}
	return id, nil
}

// loadDetail is one account with its ban note and its Razorpay payments.
func (h *adminHandlers) loadDetail(c *fiber.Ctx, id int64) (adminUserDetail, error) {
	var u adminUserDetail
	err := h.pool.QueryRow(c.UserContext(), `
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
		return u, fiber.NewError(fiber.StatusNotFound, "user not found")
	}
	if err != nil {
		return u, err
	}
	rows, err := h.pool.Query(c.UserContext(), `
SELECT p.order_id, u.email, p.plan_interval, p.amount_paise, p.status, p.created_at, p.paid_at
FROM razorpay_payments p JOIN users u ON u.id = p.user_id
WHERE p.user_id = $1 ORDER BY p.created_at DESC LIMIT 50`, id)
	if err != nil {
		return u, err
	}
	defer rows.Close()
	if u.CVCountries == nil {
		u.CVCountries = []string{}
	}
	u.Payments = []adminPayment{}
	for rows.Next() {
		var p adminPayment
		if err := rows.Scan(&p.OrderID, &p.Email, &p.Interval, &p.AmountPaise, &p.Status, &p.CreatedAt, &p.PaidAt); err != nil {
			return u, err
		}
		u.Payments = append(u.Payments, p)
	}
	return u, rows.Err()
}

func (h *adminHandlers) userDetail(c *fiber.Ctx) error {
	id, err := adminUserID(c)
	if err != nil {
		return err
	}
	u, err := h.loadDetail(c, id)
	if err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": u})
}

// ban suspends an account the same way the moderator tool does: sessions, keys and grants stop
// working at once. The SQL refuses an admin target and the caller's own account.
func (h *adminHandlers) ban(c *fiber.Ctx) error {
	actor, err := requireUserID(c)
	if err != nil {
		return err
	}
	id, err := adminUserID(c)
	if err != nil {
		return err
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxAdminBanReason {
		return fiber.NewError(fiber.StatusBadRequest, "a reason of 1 to 500 characters is required")
	}
	if id == actor {
		return fiber.NewError(fiber.StatusForbidden, "you cannot ban yourself")
	}
	target, err := h.loadDetail(c, id)
	if err != nil {
		return err
	}
	if target.Role == "admin" {
		return fiber.NewError(fiber.StatusForbidden, "an admin cannot be banned")
	}
	_, err = h.queries.BanUser(c.UserContext(), db.BanUserParams{
		ID: id, Reason: pgconv.TextValid(reason), ActorID: pgtype.Int8{Int64: actor, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusConflict, "user is already banned")
	}
	if err != nil {
		return err
	}
	return h.userDetail(c)
}

func (h *adminHandlers) unban(c *fiber.Ctx) error {
	id, err := adminUserID(c)
	if err != nil {
		return err
	}
	n, err := h.queries.UnbanUser(c.UserContext(), id)
	if err != nil {
		return err
	}
	if n == 0 {
		return fiber.NewError(fiber.StatusNotFound, "user not found or not banned")
	}
	return h.userDetail(c)
}
