// Package sitekey holds the model endpoints the operator sets from the admin dashboard: one
// active OpenAI-compatible endpoint that replaces the environment's credential for calls made
// while serving a request, and a count of the tokens spent on it per account.
//
// A key is write-only, as in internal/ai/byok: it is stored encrypted and only its last four
// characters are ever shown.
package sitekey

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/ai/byok"
	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/strelov1/freehire/internal/platform/tokencrypt"
)

var (
	// ErrUnavailable means the deployment has no encryption key, so nothing can be stored.
	ErrUnavailable = errors.New("saving keys needs BYOK_KEY to be set on the server")
	// ErrNotFound is returned for an id with no key.
	ErrNotFound = errors.New("no such key")
)

// recordTimeout bounds the write of one call's token count.
const recordTimeout = 5 * time.Second

// Key is one saved endpoint as the dashboard shows it.
type Key struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	BaseURL     string  `json:"base_url"`
	Model       string  `json:"model"`
	KeyHint     string  `json:"key_hint"`
	InputPrice  float64 `json:"input_price"`
	OutputPrice float64 `json:"output_price"`
	Active      bool    `json:"active"`
}

// Input is what an administrator submits. Prices are US dollars per million tokens.
type Input struct {
	Name        string  `json:"name"`
	BaseURL     string  `json:"base_url"`
	Model       string  `json:"model"`
	APIKey      string  `json:"api_key"`
	InputPrice  float64 `json:"input_price"`
	OutputPrice float64 `json:"output_price"`
}

// Spend is what one account (UserID 0: visitors who are not signed in) spent over a window.
type Spend struct {
	UserID       int64   `json:"-"`
	Email        string  `json:"-"`
	Calls        int64   `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	// Uncounted is the calls the provider reported no tokens for.
	Uncounted int64 `json:"uncounted"`
}

// Store reads and writes the site's endpoints. Every method is safe on a nil Store.
type Store struct {
	pool    *pgxpool.Pool
	cipher  *tokencrypt.Cipher
	// check validates an endpoint and proves it answers before it is saved.
	check   func(context.Context, llm.Endpoint) (string, error)
	pending sync.WaitGroup
}

// New returns nil without a database or an encryption key.
func New(pool *pgxpool.Pool, cipher *tokencrypt.Cipher) *Store {
	if pool == nil || cipher == nil {
		return nil
	}
	return &Store{pool: pool, cipher: cipher, check: verify}
}

// verify refuses a non-public address and makes one tiny call on the endpoint.
func verify(ctx context.Context, e llm.Endpoint) (string, error) {
	base, err := byok.ValidateBaseURL(ctx, e.BaseURL)
	if err != nil {
		return "", err
	}
	e.BaseURL = base
	return base, byok.Verify(ctx, e)
}

// Add tests the endpoint and saves it. The first one saved is switched on. A refusal of what
// was typed wraps byok.ErrInvalid, whose message is safe to show.
func (s *Store) Add(ctx context.Context, in Input) error {
	if s == nil {
		return ErrUnavailable
	}
	name, model, key := strings.TrimSpace(in.Name), strings.TrimSpace(in.Model), strings.TrimSpace(in.APIKey)
	switch {
	case name == "" || len(name) > 60:
		return fmt.Errorf("%w: give the key a name of up to 60 characters", byok.ErrInvalid)
	case model == "" || len(model) > 120 || strings.ContainsAny(model, " \t\r\n"):
		return fmt.Errorf("%w: the model name is missing or malformed", byok.ErrInvalid)
	case len(key) < 8 || len(key) > 512 || strings.ContainsAny(key, " \t\r\n"):
		return fmt.Errorf("%w: the API key looks malformed", byok.ErrInvalid)
	case in.InputPrice < 0 || in.OutputPrice < 0:
		return fmt.Errorf("%w: a price cannot be negative", byok.ErrInvalid)
	}
	base, err := s.check(ctx, llm.Endpoint{BaseURL: in.BaseURL, APIKey: key, Model: model})
	if err != nil {
		return err
	}
	enc, err := s.cipher.Encrypt(key)
	if err != nil {
		return fmt.Errorf("encrypt key: %w", err)
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO site_ai_keys
			(name, base_url, model, api_key_enc, key_hint, input_price, output_price, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NOT EXISTS (SELECT 1 FROM site_ai_keys WHERE active))`,
		name, base, model, enc, key[len(key)-4:], in.InputPrice, in.OutputPrice)
	return err
}

// List returns the saved endpoints, oldest first.
func (s *Store) List(ctx context.Context) ([]Key, error) {
	out := []Key{}
	if s == nil {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT id, name, base_url, model, key_hint, input_price, output_price, active
		FROM site_ai_keys ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k Key
		if err := rows.Scan(&k.ID, &k.Name, &k.BaseURL, &k.Model, &k.KeyHint,
			&k.InputPrice, &k.OutputPrice, &k.Active); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// SetActive switches one endpoint on, switching any other off, or switches it off.
func (s *Store) SetActive(ctx context.Context, id int64, active bool) error {
	if s == nil {
		return ErrUnavailable
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if active {
			if _, err := tx.Exec(ctx, `UPDATE site_ai_keys SET active = false WHERE active AND id <> $1`, id); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE site_ai_keys SET active = $2 WHERE id = $1`, id, active)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// Delete removes a saved endpoint. What was spent on it stays counted.
func (s *Store) Delete(ctx context.Context, id int64) error {
	if s == nil {
		return ErrUnavailable
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM site_ai_keys WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Endpoint returns the active endpoint for one call made for userID (0: nobody signed in),
// with a meter that records the call's tokens. ok is false with none active or unreadable.
func (s *Store) Endpoint(ctx context.Context, userID int64) (llm.Endpoint, bool) {
	if s == nil {
		return llm.Endpoint{}, false
	}
	var base, model, enc string
	m := meter{store: s, userID: userID}
	err := s.pool.QueryRow(ctx, `SELECT base_url, model, api_key_enc, input_price, output_price
		FROM site_ai_keys WHERE active`).Scan(&base, &model, &enc, &m.inputPrice, &m.outputPrice)
	if errors.Is(err, pgx.ErrNoRows) {
		return llm.Endpoint{}, false
	}
	if err != nil {
		log.Printf("sitekey: read active endpoint: %v", err)
		return llm.Endpoint{}, false
	}
	key, err := s.cipher.Decrypt(enc)
	if err != nil {
		log.Printf("sitekey: decrypt key: %v", err)
		return llm.Endpoint{}, false
	}
	return llm.Endpoint{BaseURL: base, APIKey: key, Model: model, Meter: m}, true
}

// Spend totals the calls of the last days days (today included) per account.
func (s *Store) Spend(ctx context.Context, days int) ([]Spend, error) {
	out := []Spend{}
	if s == nil {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT COALESCE(c.user_id, 0), COALESCE(u.email, ''), count(*),
			sum(c.input_tokens)::bigint, sum(c.output_tokens)::bigint, sum(c.cost_usd),
			count(*) FILTER (WHERE NOT c.counted)
		FROM site_ai_calls c LEFT JOIN users u ON u.id = c.user_id
		WHERE c.created_at >= date_trunc('day', now()) - make_interval(days => $1::int - 1)
		GROUP BY 1, 2 ORDER BY 6 DESC, 3 DESC, 1`, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v Spend
		if err := rows.Scan(&v.UserID, &v.Email, &v.Calls, &v.InputTokens, &v.OutputTokens,
			&v.CostUSD, &v.Uncounted); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// meter records one account's calls. It reads only the token counts, never the text.
type meter struct {
	store       *Store
	userID      int64
	inputPrice  float64
	outputPrice float64
}

// Observe writes the call's tokens without holding up the request.
func (m meter) Observe(g llm.Generation) {
	var in, out int64
	counted := g.Usage != nil
	if counted {
		in, out = int64(g.Usage.Input), int64(g.Usage.Output)
	}
	cost := (float64(in)*m.inputPrice + float64(out)*m.outputPrice) / 1e6
	m.store.pending.Add(1)
	go func() {
		defer m.store.pending.Done()
		ctx, cancel := context.WithTimeout(context.Background(), recordTimeout)
		defer cancel()
		if _, err := m.store.pool.Exec(ctx, `INSERT INTO site_ai_calls
				(user_id, input_tokens, output_tokens, cost_usd, counted)
			VALUES (NULLIF($1::bigint, 0), $2, $3, $4, $5)`, m.userID, in, out, cost, counted); err != nil {
			log.Printf("sitekey: record call: %v", err)
		}
	}()
}

// Shutdown waits for the counts still being written.
func (m meter) Shutdown(context.Context) error {
	m.store.pending.Wait()
	return nil
}
