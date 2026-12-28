package handler

import (
	"context"
	"math"
	"strconv"

	"github.com/strelov1/freehire/internal/ai/plan"
)

// The daily free model calls one signed-in account may make, on a free plan and a paid one.
// Support messages have their own allowance (plan.ConsumeSupport).
const (
	accountCVFree     = 10
	accountCVPaid     = 50
	accountSearchFree = 50
	accountSearchPaid = 200
)

type tierReader interface {
	Tier(ctx context.Context, userID int64) (plan.Tier, error)
}

// accountBudget bounds one signed-in account's free model calls per UTC day, held in memory
// like guestBudget. There is no all-accounts limit. A nil budget allows everything.
type accountBudget struct {
	used       *guestBudget
	tiers      tierReader
	free, paid int
}

func newAccountBudget(tiers tierReader, free, paid int) *accountBudget {
	return &accountBudget{used: newGuestBudget(free, math.MaxInt), tiers: tiers, free: free, paid: paid}
}

// allow counts one call by userID and reports whether their plan still covers it. A plan that
// cannot be read gets the free limit.
func (b *accountBudget) allow(ctx context.Context, userID int64) bool {
	if b == nil {
		return true
	}
	limit := b.free
	if b.tiers != nil {
		if tier, err := b.tiers.Tier(ctx, userID); err == nil && tier.Paid() {
			limit = b.paid
		}
	}
	return b.used.allowUpTo(strconv.FormatInt(userID, 10), limit)
}
