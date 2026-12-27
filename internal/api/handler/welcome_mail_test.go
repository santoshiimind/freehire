package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/strelov1/freehire/internal/engage/emailprefs"
	"github.com/strelov1/freehire/internal/engage/onboarding"
	"github.com/strelov1/freehire/internal/identity/accounts"
	"github.com/strelov1/freehire/internal/platform/db"
)

// welcomeStore answers only the one query a single greeting starts with.
type welcomeStore struct {
	onboarding.Store
	asked  []int64
	panics bool
}

func (s *welcomeStore) GetWelcomeCandidate(_ context.Context, arg db.GetWelcomeCandidateParams) (db.GetWelcomeCandidateRow, error) {
	s.asked = append(s.asked, arg.UserID)
	if s.panics {
		panic("boom")
	}
	return db.GetWelcomeCandidateRow{}, errors.New("database is away")
}

// A greeting runs off the request, so neither a failure nor a panic may escape it.
func TestSendWelcomeContainsFailures(t *testing.T) {
	for _, panics := range []bool{false, true} {
		store := &welcomeStore{panics: panics}
		sendWelcome(onboarding.New(store, nil, onboarding.DefaultConfig()), 7)
		if len(store.asked) != 1 || store.asked[0] != 7 {
			t.Errorf("panics=%v: asked about %v, want user 7 once", panics, store.asked)
		}
	}
}

func TestWireWelcomeNeedsAnInboxAndAnOrigin(t *testing.T) {
	links := emailprefs.NewLinks("welcome-test-secret-padded-to-32b", "https://example.test")
	for name, tc := range map[string]struct {
		cfg  Config
		want bool
	}{
		"both set":  {Config{OnboardingReplyTo: "a@example.test", FrontendOrigin: "https://example.test"}, true},
		"no inbox":  {Config{FrontendOrigin: "https://example.test"}, false},
		"no origin": {Config{OnboardingReplyTo: "a@example.test"}, false},
	} {
		if got := wireWelcome(tc.cfg, db.New(nil), accounts.New(nil, nil), nil, links); got != tc.want {
			t.Errorf("%s: wired = %v, want %v", name, got, tc.want)
		}
	}
}
