package byok

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/tokencrypt"
)

type fakeQueries struct{ rows map[int64]db.UpsertUserBYOKLLMParams }

func (f *fakeQueries) GetUserBYOKLLM(_ context.Context, id int64) (db.GetUserBYOKLLMRow, error) {
	r, ok := f.rows[id]
	if !ok {
		return db.GetUserBYOKLLMRow{}, pgx.ErrNoRows
	}
	return db.GetUserBYOKLLMRow{UserID: id, BaseUrl: r.BaseUrl, Model: r.Model, ApiKeyEnc: r.ApiKeyEnc, KeyHint: r.KeyHint}, nil
}
func (f *fakeQueries) UpsertUserBYOKLLM(_ context.Context, a db.UpsertUserBYOKLLMParams) error {
	f.rows[a.UserID] = a
	return nil
}
func (f *fakeQueries) DeleteUserBYOKLLM(_ context.Context, id int64) error {
	delete(f.rows, id)
	return nil
}

func newTestStore(t *testing.T) (*Store, *fakeQueries) {
	t.Helper()
	cipher, err := tokencrypt.New([]byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}
	q := &fakeQueries{rows: map[int64]db.UpsertUserBYOKLLMParams{}}
	return NewStore(q, cipher), q
}

func TestSaveEncryptsAndEndpointDecrypts(t *testing.T) {
	s, q := newTestStore(t)
	ctx := context.Background()

	// 8.8.8.8 is a public literal, so no DNS lookup is needed.
	err := s.Save(ctx, 7, Input{BaseURL: "https://8.8.8.8/v1/", Model: "m1", APIKey: "sk-secret-abcd1234"})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	stored := q.rows[7]
	if strings.Contains(stored.ApiKeyEnc, "sk-secret") {
		t.Error("the key was stored in plaintext")
	}
	if stored.KeyHint != "1234" || stored.BaseUrl != "https://8.8.8.8/v1" {
		t.Errorf("hint=%q base=%q", stored.KeyHint, stored.BaseUrl)
	}
	ep, ok := s.Endpoint(ctx, 7)
	if !ok || ep.APIKey != "sk-secret-abcd1234" || ep.Model != "m1" {
		t.Errorf("endpoint = %+v ok=%v", ep, ok)
	}
	if _, ok := s.Endpoint(ctx, 8); ok {
		t.Error("another account must not see this endpoint")
	}

	// An empty key on update keeps the stored one.
	if err := s.Save(ctx, 7, Input{BaseURL: "https://8.8.8.8/v1", Model: "m2"}); err != nil {
		t.Fatalf("update without key: %v", err)
	}
	if ep, _ := s.Endpoint(ctx, 7); ep.APIKey != "sk-secret-abcd1234" || ep.Model != "m2" {
		t.Errorf("after update: %+v", ep)
	}

	if err := s.Delete(ctx, 7); err != nil || s.Has(ctx, 7) {
		t.Errorf("Delete: err=%v has=%v", err, s.Has(ctx, 7))
	}
}

func TestValidateRefusesUnsafeEndpoints(t *testing.T) {
	ctx := context.Background()
	for _, raw := range []string{
		"http://8.8.8.8/v1",             // not https
		"https://127.0.0.1/v1",          // loopback
		"https://169.254.169.254/",      // cloud metadata
		"https://10.0.0.5/v1",           // private
		"https://user:pw@8.8.8.8/v1",    // credentials in the URL
		"https://8.8.8.8/v1?x=1",        // query
		"",                              // empty
		"not a url",                     // junk
		"https://[::1]/v1",              // IPv6 loopback
	} {
		if _, err := ValidateBaseURL(ctx, raw); !errors.Is(err, ErrInvalid) {
			t.Errorf("ValidateBaseURL(%q) err = %v, want ErrInvalid", raw, err)
		}
	}
}

func TestNilStoreIsInertAndNeverServesAKey(t *testing.T) {
	var s *Store
	if s.Has(context.Background(), 1) {
		t.Error("nil store reported a key")
	}
	if err := s.Save(context.Background(), 1, Input{}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Save on nil store = %v", err)
	}
}

func TestRefusalReasonNamesTheCause(t *testing.T) {
	for code, want := range map[string]string{
		"401": "did not accept this API key",
		"402": "no credit left",
		"404": "does not know this model",
		"429": "rate limiting",
		"500": "status 500",
	} {
		got := refusalReason(errors.New("llm: generate: API returned unexpected status code: " + code + ": whatever the provider echoed"))
		if !strings.Contains(got, want) || strings.Contains(got, "echoed") {
			t.Errorf("%s -> %q, want it to say %q and not echo the provider text", code, got, want)
		}
	}
	if got := refusalReason(errors.New("dial tcp: no such host")); !strings.Contains(got, "could not be reached") {
		t.Errorf("network failure -> %q", got)
	}
}
