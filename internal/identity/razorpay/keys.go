package razorpay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The modes a set of keys can be saved under. ModeServer is the switch position that uses the
// environment's keys.
const (
	ModeTest   = "test"
	ModeLive   = "live"
	ModeServer = "server"
)

// ErrCannotStore means the deployment has no encryption key, so no secret can be saved.
var ErrCannotStore = errors.New("saving keys needs BYOK_KEY to be set on the server")

// InputError is a refusal of what an administrator submitted; its text is safe to show.
type InputError string

func (e InputError) Error() string { return string(e) }

// KeyInput is what an administrator submits for one mode. A blank WebhookSecret keeps the one
// already saved.
type KeyInput struct {
	KeyID         string `json:"key_id"`
	KeySecret     string `json:"key_secret"`
	WebhookSecret string `json:"webhook_secret"`
}

// KeyStatus is one mode as the dashboard shows it. Secrets are never returned.
type KeyStatus struct {
	Mode             string     `json:"mode"`
	Saved            bool       `json:"saved"`
	KeyID            string     `json:"key_id"`
	HasWebhookSecret bool       `json:"has_webhook_secret"`
	UpdatedAt        *time.Time `json:"updated_at"`
}

// Status is the whole key setup. Active is the switch position; ServerMode is the mode of the
// environment's keys, empty when there are none.
type Status struct {
	CanStore   bool        `json:"can_store"`
	Active     string      `json:"active"`
	ServerMode string      `json:"server_mode"`
	Keys       []KeyStatus `json:"keys"`
}

type credentials struct {
	mode, keyID, secret, webhook string
}

func (c credentials) usable() bool { return c.keyID != "" && c.secret != "" }

func modeOf(keyID string) string {
	switch {
	case keyID == "":
		return ""
	case strings.HasPrefix(keyID, "rzp_live_"):
		return ModeLive
	}
	return ModeTest
}

func (s *Service) envCredentials() credentials {
	return credentials{mode: modeOf(s.cfg.KeyID), keyID: s.cfg.KeyID, secret: s.cfg.KeySecret, webhook: s.cfg.WebhookSecret}
}

// stored reads the saved sets by mode and which one is switched on ("" for none).
func (s *Service) stored(ctx context.Context) (map[string]credentials, string, error) {
	out, on := map[string]credentials{}, ""
	if s.pool == nil || s.cipher == nil {
		return out, on, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT mode, key_id, key_secret_enc, webhook_secret_enc, active FROM razorpay_keys`)
	if err != nil {
		return nil, "", fmt.Errorf("razorpay: read keys: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c credentials
		var secretEnc, webhookEnc string
		var active bool
		if err := rows.Scan(&c.mode, &c.keyID, &secretEnc, &webhookEnc, &active); err != nil {
			return nil, "", fmt.Errorf("razorpay: read keys: %w", err)
		}
		c.secret, err = s.cipher.Decrypt(secretEnc)
		if err == nil && webhookEnc != "" {
			c.webhook, err = s.cipher.Decrypt(webhookEnc)
		}
		if err != nil {
			// Never fall back to another set in place of the one switched on.
			if active {
				return nil, "", fmt.Errorf("razorpay: decrypt %s keys: %w", c.mode, err)
			}
			log.Printf("razorpay: decrypt %s keys: %v", c.mode, err)
			continue
		}
		out[c.mode] = c
		if active {
			on = c.mode
		}
	}
	return out, on, rows.Err()
}

// current returns the keys new orders are made with, and every set a payment may be signed
// with. A real payment still in flight when the switch moves to test must still be credited;
// once live keys are on, nothing else is accepted, so a test payment cannot buy Pro and a
// replaced key is revoked.
func (s *Service) current(ctx context.Context) (credentials, []credentials, error) {
	env := s.envCredentials()
	saved, on, err := s.stored(ctx)
	if err != nil {
		return credentials{}, nil, err
	}
	active := env
	if on != "" {
		active = saved[on]
	}
	if !active.usable() {
		return active, nil, nil
	}
	accepted := []credentials{active}
	if active.mode != ModeLive {
		for _, c := range []credentials{env, saved[ModeLive]} {
			if c.mode == ModeLive && c.usable() {
				accepted = append(accepted, c)
			}
		}
	}
	return active, accepted, nil
}

// Status reports the key setup for the dashboard.
func (s *Service) Status(ctx context.Context) (Status, error) {
	out := Status{
		CanStore:   s.pool != nil && s.cipher != nil,
		Active:     ModeServer,
		ServerMode: modeOf(s.cfg.KeyID),
		Keys:       []KeyStatus{{Mode: ModeTest}, {Mode: ModeLive}},
	}
	if s.pool == nil {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT mode, key_id, webhook_secret_enc <> '', active, updated_at FROM razorpay_keys`)
	if err != nil {
		return Status{}, fmt.Errorf("razorpay: read keys: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		k := KeyStatus{Saved: true}
		var active bool
		var updated time.Time
		if err := rows.Scan(&k.Mode, &k.KeyID, &k.HasWebhookSecret, &active, &updated); err != nil {
			return Status{}, fmt.Errorf("razorpay: read keys: %w", err)
		}
		k.UpdatedAt = &updated
		if active {
			out.Active = k.Mode
		}
		for i := range out.Keys {
			if out.Keys[i].Mode == k.Mode {
				out.Keys[i] = k
			}
		}
	}
	return out, rows.Err()
}

// SaveKeys checks a key id and secret against Razorpay and saves them for the mode. It does not
// move the switch.
func (s *Service) SaveKeys(ctx context.Context, mode string, in KeyInput, adminID int64) error {
	if s.pool == nil || s.cipher == nil {
		return ErrCannotStore
	}
	id, secret, webhook := strings.TrimSpace(in.KeyID), strings.TrimSpace(in.KeySecret), strings.TrimSpace(in.WebhookSecret)
	switch {
	case mode != ModeTest && mode != ModeLive:
		return InputError("choose test or live")
	case !strings.HasPrefix(id, "rzp_"+mode+"_") || len(id) > 64 || strings.ContainsAny(id, " \t\r\n"):
		return InputError("a " + mode + " key id starts with rzp_" + mode + "_")
	case len(secret) < 8 || len(secret) > 200 || strings.ContainsAny(secret, " \t\r\n"):
		return InputError("the key secret looks malformed")
	case len(webhook) > 200:
		return InputError("the webhook secret is too long")
	}
	if err := s.checkKeys(ctx, id, secret); err != nil {
		return err
	}
	secretEnc, err := s.cipher.Encrypt(secret)
	if err != nil {
		return fmt.Errorf("razorpay: encrypt key secret: %w", err)
	}
	webhookEnc := ""
	if webhook != "" {
		if webhookEnc, err = s.cipher.Encrypt(webhook); err != nil {
			return fmt.Errorf("razorpay: encrypt webhook secret: %w", err)
		}
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO razorpay_keys (mode, key_id, key_secret_enc, webhook_secret_enc, updated_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (mode) DO UPDATE SET key_id = excluded.key_id, key_secret_enc = excluded.key_secret_enc,
			webhook_secret_enc = COALESCE(NULLIF(excluded.webhook_secret_enc, ''), razorpay_keys.webhook_secret_enc),
			updated_by = excluded.updated_by, updated_at = now()`,
		mode, id, secretEnc, webhookEnc, adminID)
	if err != nil {
		return fmt.Errorf("razorpay: save keys: %w", err)
	}
	return nil
}

// checkKeys proves Razorpay accepts the pair by listing one order.
func (s *Service) checkKeys(ctx context.Context, id, secret string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/orders?count=1", nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(id, secret)
	resp, err := s.http.Do(req)
	if err != nil {
		log.Printf("razorpay: check keys: %v", err)
		return InputError("could not reach Razorpay to check the keys, try again")
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return InputError("Razorpay did not accept that key id and secret")
	case resp.StatusCode/100 != 2:
		return InputError(fmt.Sprintf("Razorpay could not check the keys (status %d), try again", resp.StatusCode))
	}
	return nil
}

// Switch moves payments to the saved test or live keys, or back to the server's own.
func (s *Service) Switch(ctx context.Context, mode string) error {
	if s.pool == nil || s.cipher == nil {
		return ErrCannotStore
	}
	if mode != ModeTest && mode != ModeLive && mode != ModeServer {
		return InputError("choose test, live or server")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE razorpay_keys SET active = false WHERE active`); err != nil {
			return err
		}
		if mode == ModeServer {
			return nil
		}
		tag, err := tx.Exec(ctx, `UPDATE razorpay_keys SET active = true WHERE mode = $1`, mode)
		if err == nil && tag.RowsAffected() == 0 {
			return InputError("save the " + mode + " keys first")
		}
		return err
	})
}
