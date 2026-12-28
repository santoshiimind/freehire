package handler

import (
	"cmp"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/identity/auth"
)

// The daily model calls visitors who are not signed in may make, per address and all together.
const (
	guestCVPerAddress     = 3
	guestCVEveryone       = 50
	guestSearchPerAddress = 20
	guestSearchEveryone   = 300
)

// guestBudget bounds the model calls made for visitors who are not signed in, per UTC day.
// It is held in memory: one server runs the API, and a restart starting the day over is
// acceptable for a spending guard. A nil budget allows everything.
type guestBudget struct {
	perAddress, everyone int
	now                  func() time.Time

	mu    sync.Mutex
	day   string
	total int
	used  map[string]int
}

func newGuestBudget(perAddress, everyone int) *guestBudget {
	return &guestBudget{perAddress: perAddress, everyone: everyone, now: time.Now}
}

// allow counts one call from address and reports whether it is within both limits. A refused
// call is not counted, so one address at its limit cannot use up everyone's.
func (b *guestBudget) allow(address string) bool {
	if b == nil {
		return true
	}
	return b.allowUpTo(address, b.perAddress)
}

// allowUpTo is allow with the caller's own limit in place of perAddress.
func (b *guestBudget) allowUpTo(address string, limit int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if day := b.now().UTC().Format(time.DateOnly); day != b.day {
		b.day, b.total, b.used = day, 0, map[string]int{}
	}
	if b.total >= b.everyone || b.used[address] >= limit {
		return false
	}
	b.total++
	b.used[address]++
	return true
}

// guestAddress is the visitor's address. The proxies in front overwrite X-Real-IP with their
// own, so c.IP() is the same for everyone there; Cloudflare's header carries the visitor's.
// A caller reaching the server around Cloudflare can forge it, which the everyone-limit covers.
func guestAddress(c *fiber.Ctx) string {
	return cmp.Or(c.Get("CF-Connecting-IP"), c.IP())
}

// limit refuses a signed-out caller over the budget.
func (b *guestBudget) limit(c *fiber.Ctx) error {
	if _, signedIn := auth.UserID(c); !signedIn && !b.allow(guestAddress(c)) {
		return fiber.NewError(fiber.StatusTooManyRequests, "daily limit reached; sign in to keep using AI search")
	}
	return c.Next()
}
