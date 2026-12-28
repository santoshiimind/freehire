package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/strelov1/freehire/internal/ai/plan"
)

type tiersByUser map[int64]plan.Tier

func (t tiersByUser) Tier(_ context.Context, userID int64) (plan.Tier, error) {
	tier, ok := t[userID]
	if !ok {
		return "", errors.New("unreadable")
	}
	return tier, nil
}

func TestAccountBudgetFollowsThePlan(t *testing.T) {
	b := newAccountBudget(tiersByUser{1: plan.TierFree, 2: plan.TierPro}, 1, 2)

	for _, tc := range []struct {
		userID int64
		calls  int
	}{{1, 1}, {2, 2}, {3, 1}} {
		got := 0
		for range 5 {
			if b.allow(context.Background(), tc.userID) {
				got++
			}
		}
		if got != tc.calls {
			t.Errorf("user %d: %d calls allowed, want %d", tc.userID, got, tc.calls)
		}
	}
	var none *accountBudget
	if !none.allow(context.Background(), 1) {
		t.Error("no budget refused a call")
	}
}
