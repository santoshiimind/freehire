package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/strelov1/freehire/internal/ai/plan"
)

type freePlan struct{}

func (freePlan) RequirePaid(context.Context, int64) (plan.Tier, error) {
	return plan.TierFree, plan.ErrPaymentRequired
}
func (freePlan) Standing(context.Context, int64, plan.Feature) (plan.Standing, error) {
	return plan.Standing{}, nil
}
func (freePlan) RecordPaywallHit(context.Context, int64, string, plan.PaywallJob) error { return nil }

// When the deployment requires bringing a key, the paid plan is neither needed nor enough:
// an account with no key of its own is refused with the settings prompt, not an upgrade.
func TestBYOKEntitlementRequireRefusesAccountWithoutKey(t *testing.T) {
	e := withBYOK(freePlan{}, nil, true)
	if _, err := e.RequirePaid(context.Background(), 1); !errors.Is(err, errOwnKeyNeeded) {
		t.Fatalf("err = %v, want errOwnKeyNeeded", err)
	}
}

// Not required and no store: the wrapper steps aside and the plan decides as before.
func TestBYOKEntitlementOffChangesNothing(t *testing.T) {
	inner := freePlan{}
	if got := withBYOK(inner, nil, false); got != paidEntitlement(inner) {
		t.Fatal("wrapper installed although bring-your-own-key is off")
	}
	if _, err := withBYOK(inner, nil, false).RequirePaid(context.Background(), 1); !errors.Is(err, plan.ErrPaymentRequired) {
		t.Fatalf("err = %v, want the plan's own refusal", err)
	}
}
