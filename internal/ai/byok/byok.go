// Package byok is bring-your-own-key: an account's own OpenAI-compatible endpoint (base URL,
// model, API key), stored encrypted and used for that account's AI calls instead of the
// operator's credential.
//
// The key is write-only. Status reports that one is set and its last four characters; nothing
// returns it. A call made on it travels only to the endpoint the person typed, over an
// address check that refuses private and loopback ranges (llm.ownTransport).
package byok

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/strelov1/freehire/internal/platform/tokencrypt"
)

// Queries is the slice of the generated query surface the store needs.
type Queries interface {
	GetUserBYOKLLM(ctx context.Context, userID int64) (db.GetUserBYOKLLMRow, error)
	UpsertUserBYOKLLM(ctx context.Context, arg db.UpsertUserBYOKLLMParams) error
	DeleteUserBYOKLLM(ctx context.Context, userID int64) error
}

// ErrInvalid wraps every refusal of what a person typed; its message is safe to show them.
var ErrInvalid = errors.New("invalid endpoint settings")

// ErrUnavailable means the deployment cannot store keys (no encryption key configured).
var ErrUnavailable = errors.New("bring-your-own-key is not available on this deployment")

// Input is what a person submits.
type Input struct {
	BaseURL string
	Model   string
	APIKey  string
}

// Status is what the settings page may know: never the key itself.
type Status struct {
	Configured bool      `json:"configured"`
	BaseURL    string    `json:"base_url,omitempty"`
	Model      string    `json:"model,omitempty"`
	KeyHint    string    `json:"key_hint,omitempty"`
	UpdatedAt  time.Time `json:"updated_at,omitempty"`
}

// Store reads and writes accounts' own endpoints. Every method is safe on a nil Store, which
// reports "no endpoint": a deployment without the encryption key simply has no BYOK.
type Store struct {
	q      Queries
	cipher *tokencrypt.Cipher
}

// NewStore wires the store. A nil cipher yields a store that stores nothing.
func NewStore(q Queries, cipher *tokencrypt.Cipher) *Store {
	if q == nil || cipher == nil {
		return nil
	}
	return &Store{q: q, cipher: cipher}
}

// Endpoint returns the account's own endpoint with the key decrypted, for one call. ok is false
// when there is none, or when it cannot be read: a person with no usable key is treated as
// having none, never as an invitation to spend the operator's.
func (s *Store) Endpoint(ctx context.Context, userID int64) (llm.Endpoint, bool) {
	if s == nil {
		return llm.Endpoint{}, false
	}
	row, err := s.q.GetUserBYOKLLM(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return llm.Endpoint{}, false
	}
	if err != nil {
		log.Printf("byok: read endpoint for user %d: %v", userID, err)
		return llm.Endpoint{}, false
	}
	key, err := s.cipher.Decrypt(row.ApiKeyEnc)
	if err != nil {
		log.Printf("byok: decrypt key for user %d: %v", userID, err)
		return llm.Endpoint{}, false
	}
	return llm.Endpoint{BaseURL: row.BaseUrl, APIKey: key, Model: row.Model}, true
}

// Has reports whether the account has an endpoint of its own. Nil-safe.
func (s *Store) Has(ctx context.Context, userID int64) bool {
	_, ok := s.Endpoint(ctx, userID)
	return ok
}

// Status reports what the page may show.
func (s *Store) Status(ctx context.Context, userID int64) (Status, error) {
	if s == nil {
		return Status{}, ErrUnavailable
	}
	row, err := s.q.GetUserBYOKLLM(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Status{}, nil
	}
	if err != nil {
		return Status{}, err
	}
	return Status{
		Configured: true,
		BaseURL:    row.BaseUrl,
		Model:      row.Model,
		KeyHint:    row.KeyHint,
		UpdatedAt:  row.UpdatedAt.Time,
	}, nil
}

// Save validates and stores the endpoint, replacing any previous one. An empty APIKey keeps the
// stored key, so the page can change the model without asking for the key again.
func (s *Store) Save(ctx context.Context, userID int64, in Input) error {
	if s == nil {
		return ErrUnavailable
	}
	base, err := ValidateBaseURL(ctx, in.BaseURL)
	if err != nil {
		return err
	}
	model := strings.TrimSpace(in.Model)
	if model == "" || len(model) > 120 || strings.ContainsAny(model, " \t\r\n") {
		return fmt.Errorf("%w: the model name is missing or malformed", ErrInvalid)
	}

	key := strings.TrimSpace(in.APIKey)
	if key == "" {
		existing, ok := s.Endpoint(ctx, userID)
		if !ok {
			return fmt.Errorf("%w: an API key is required", ErrInvalid)
		}
		key = existing.APIKey
	}
	if len(key) < 8 || len(key) > 512 || strings.ContainsAny(key, " \t\r\n") {
		return fmt.Errorf("%w: the API key looks malformed", ErrInvalid)
	}

	enc, err := s.cipher.Encrypt(key)
	if err != nil {
		return fmt.Errorf("encrypt key: %w", err)
	}
	return s.q.UpsertUserBYOKLLM(ctx, db.UpsertUserBYOKLLMParams{
		UserID:    userID,
		BaseUrl:   base,
		Model:     model,
		ApiKeyEnc: enc,
		KeyHint:   key[len(key)-4:],
	})
}

// Delete removes the account's endpoint and key.
func (s *Store) Delete(ctx context.Context, userID int64) error {
	if s == nil {
		return ErrUnavailable
	}
	return s.q.DeleteUserBYOKLLM(ctx, userID)
}

// ValidateBaseURL returns the endpoint URL normalised (no trailing slash), or ErrInvalid. It
// requires https and a host that resolves only to public addresses. The same check runs again
// at connect time (llm.ownTransport), so this is for a readable error, not the only defence.
func ValidateBaseURL(ctx context.Context, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%w: the base URL is not valid", ErrInvalid)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("%w: the base URL must start with https://", ErrInvalid)
	}
	if len(raw) > 300 {
		return "", fmt.Errorf("%w: the base URL is too long", ErrInvalid)
	}

	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		if !llm.IsPublicIP(ip) {
			return "", fmt.Errorf("%w: the base URL must point at a public address", ErrInvalid)
		}
	} else {
		lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupNetIP(lookupCtx, "ip", host)
		if err != nil || len(addrs) == 0 {
			return "", fmt.Errorf("%w: the host %q could not be found", ErrInvalid, host)
		}
		for _, a := range addrs {
			if !llm.IsPublicIP(a) {
				return "", fmt.Errorf("%w: the base URL must point at a public address", ErrInvalid)
			}
		}
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// Verify makes one tiny call on the endpoint to prove the key works, and reports a refusal in
// words a person can act on. The provider's own error text is not passed through: it can echo
// request content.
func Verify(ctx context.Context, e llm.Endpoint) error {
	client, err := llm.NewOwnClient(e)
	if err != nil {
		return fmt.Errorf("%w: could not build a client for this endpoint", ErrInvalid)
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if _, err := client.GenerateJSON(ctx, "Reply with the JSON object {\"ok\": true}.", "ping"); err != nil {
		log.Printf("byok: verify call failed: %v", err)
		return fmt.Errorf("%w: %s", ErrInvalid, refusalReason(err))
	}
	return nil
}

var statusCode = regexp.MustCompile(`status code: (\d{3})`)

// refusalReason says what a provider's refusal means in words a person can act on. Only the
// status code is read; the provider's own text is never passed through, since it can echo
// request content.
func refusalReason(err error) string {
	m := statusCode.FindStringSubmatch(err.Error())
	if m == nil {
		return "the provider could not be reached, check the base URL"
	}
	switch m[1] {
	case "401", "403":
		return "the provider did not accept this API key"
	case "402":
		return "the key is valid but the provider says the account has no credit left; add credit and try again"
	case "404":
		return "the provider does not know this model name or this base URL"
	case "429":
		return "the provider is rate limiting this key; wait a minute and try again"
	default:
		return "the provider refused the test request (status " + m[1] + ")"
	}
}
