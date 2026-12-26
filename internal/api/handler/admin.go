package handler

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/identity/adminstore"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/pgconv"
)

// adminHandlers serves the admin dashboard: read-only overview figures, a searchable user list
// and the Razorpay payments. Plain Fiber routes outside the generated contract (private to the
// /admin page), cookie-authenticated and gated on the admin role, which the moderator gate does
// not admit.
type adminHandlers struct {
	store   *adminstore.Store
	queries *db.Queries
}

func newAdminHandlers(pool *pgxpool.Pool, queries *db.Queries) *adminHandlers {
	return &adminHandlers{store: adminstore.New(pool), queries: queries}
}

func (h *adminHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/admin/overview", mw.cookie, mw.admin, h.overview)
	api.Get("/admin/users", mw.cookie, mw.admin, h.users)
	api.Get("/admin/payments", mw.cookie, mw.admin, h.payments)
	api.Get("/admin/users/:id", mw.cookie, mw.admin, h.userDetail)
	api.Post("/admin/users/:id/ban", mw.cookie, mw.admin, h.ban)
	api.Post("/admin/users/:id/unban", mw.cookie, mw.admin, h.unban)
}

func (h *adminHandlers) overview(c *fiber.Ctx) error {
	o, err := h.store.Overview(c.UserContext())
	if err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": o})
}

func (h *adminHandlers) users(c *fiber.Ctx) error {
	limit, offset := pageParamsBounded(c, 50, 200)
	out, total, err := h.store.Users(c.UserContext(), c.Query("q"), c.Query("cv"), limit, offset)
	if err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": out, "meta": fiber.Map{"total": total, "limit": limit, "offset": offset}})
}

func (h *adminHandlers) payments(c *fiber.Ctx) error {
	out, err := h.store.Payments(c.UserContext())
	if err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": out})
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

// loadDetail is one account, a missing one answered as 404.
func (h *adminHandlers) loadDetail(c *fiber.Ctx, id int64) (adminstore.UserDetail, error) {
	u, err := h.store.Detail(c.UserContext(), id)
	if errors.Is(err, adminstore.ErrUserNotFound) {
		return u, fiber.NewError(fiber.StatusNotFound, "user not found")
	}
	return u, err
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
