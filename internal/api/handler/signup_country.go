package handler

import (
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/platform/db"
)

// requestCountry is the visitor's two-letter country from Cloudflare's CF-IPCountry header,
// upper-cased, or "" when the header is missing or carries no real country (XX unknown, T1 Tor).
func requestCountry(c *fiber.Ctx) string {
	v := strings.ToUpper(strings.TrimSpace(c.Get("CF-IPCountry")))
	if len(v) != 2 || v == "XX" || v == "T1" {
		return ""
	}
	for _, r := range v {
		if r < 'A' || r > 'Z' {
			return ""
		}
	}
	return v
}

// recordSignupCountry stamps the account with the country of its first sign-in. Best effort:
// a failure is logged and never blocks the sign-in.
func (h *authHandlers) recordSignupCountry(c *fiber.Ctx, userID int64) {
	country := requestCountry(c)
	if country == "" {
		return
	}
	if err := h.queries.SetSignupCountryIfUnset(c.Context(), db.SetSignupCountryIfUnsetParams{Country: country, ID: userID}); err != nil {
		slog.Warn("record signup country", "user_id", userID, "err", err)
	}
}
