// Package razorpay sells Pro through Razorpay Orders: one payment buys a fixed period of Pro
// (30 days or 365 days), credited to users.pro_until_granted, which no other provider sync
// touches. There is no auto-renewal; a person pays again when the period ends.
//
// The browser callback (Verify) and Razorpay's webhook both credit an order, and razorpay_payments
// makes that idempotent: only the delivery that flips the row to 'paid' extends the period.
package razorpay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/platform/tokencrypt"
)

const (
	apiBase = "https://api.razorpay.com/v1"

	IntervalMonth = "month"
	IntervalYear  = "year"
)

var (
	// ErrDisabled means the Razorpay credentials are not configured.
	ErrDisabled = errors.New("razorpay: not configured")
	// ErrBadSignature means a callback or webhook did not carry a valid signature.
	ErrBadSignature = errors.New("razorpay: invalid signature")
	// ErrUnknownOrder means the order is not one this server created.
	ErrUnknownOrder = errors.New("razorpay: unknown order")
	// ErrBadInterval is a plan interval that is not sold.
	ErrBadInterval = errors.New("razorpay: unknown plan interval")
)

// Config is everything the environment decides. Keys saved from the admin dashboard stand in
// for its three credentials.
type Config struct {
	KeyID         string // rzp_test_… or rzp_live_…; public, the checkout widget needs it
	KeySecret     string // server-side only
	WebhookSecret string // signs webhook deliveries
	MonthlyPaise  int
	AnnualPaise   int
}

// ConfigFromEnv reads the configuration; absent credentials mean the integration is off.
func ConfigFromEnv() Config {
	return Config{
		KeyID:         strings.TrimSpace(os.Getenv("RAZORPAY_KEY_ID")),
		KeySecret:     strings.TrimSpace(os.Getenv("RAZORPAY_KEY_SECRET")),
		WebhookSecret: strings.TrimSpace(os.Getenv("RAZORPAY_WEBHOOK_SECRET")),
		MonthlyPaise:  paiseFromEnv("RAZORPAY_MONTHLY_PAISE", 49900),
		AnnualPaise:   paiseFromEnv("RAZORPAY_ANNUAL_PAISE", 399900),
	}
}

func paiseFromEnv(name string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name))); err == nil && n > 0 {
		return n
	}
	return def
}

// Enabled reports whether the environment's credentials can create orders.
func (c Config) Enabled() bool { return c.KeyID != "" && c.KeySecret != "" }

// Service creates orders and credits paid ones.
type Service struct {
	cfg    Config
	pool   *pgxpool.Pool
	cipher *tokencrypt.Cipher
	http   *http.Client
	base   string
	now    func() time.Time
}

// New builds the service. A nil pool or no credentials leave it disabled; a nil cipher leaves
// only the environment's credentials, since none can be saved.
func New(cfg Config, pool *pgxpool.Pool, cipher *tokencrypt.Cipher) *Service {
	return &Service{cfg: cfg, pool: pool, cipher: cipher, http: &http.Client{Timeout: 15 * time.Second}, base: apiBase, now: time.Now}
}

// Public is what the pricing page may know.
type Public struct {
	Enabled      bool   `json:"enabled"`
	KeyID        string `json:"key_id,omitempty"`
	MonthlyPaise int    `json:"monthly_paise"`
	AnnualPaise  int    `json:"annual_paise"`
}

// Public returns the public configuration. The key id is public by design; the secret never leaves.
func (s *Service) Public(ctx context.Context) Public {
	out := Public{MonthlyPaise: s.paise(IntervalMonth), AnnualPaise: s.paise(IntervalYear)}
	if s == nil || s.pool == nil {
		return out
	}
	keys, _, err := s.current(ctx)
	if err != nil {
		log.Printf("%v", err)
		return out
	}
	if keys.usable() {
		out.Enabled, out.KeyID = true, keys.keyID
	}
	return out
}

func (s *Service) paise(interval string) int {
	if s == nil {
		if interval == IntervalYear {
			return 399900
		}
		return 49900
	}
	if interval == IntervalYear {
		return s.cfg.AnnualPaise
	}
	return s.cfg.MonthlyPaise
}

// Order is what the checkout widget needs to open.
type Order struct {
	OrderID  string `json:"order_id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
	KeyID    string `json:"key_id"`
}

// CreateOrder opens a Razorpay order for the interval and records it against the user.
func (s *Service) CreateOrder(ctx context.Context, userID int64, interval string) (Order, error) {
	if s == nil || s.pool == nil {
		return Order{}, ErrDisabled
	}
	keys, _, err := s.current(ctx)
	if err != nil {
		return Order{}, err
	}
	if !keys.usable() {
		return Order{}, ErrDisabled
	}
	if interval != IntervalMonth && interval != IntervalYear {
		return Order{}, ErrBadInterval
	}
	amount := s.paise(interval)
	body, _ := json.Marshal(map[string]any{
		"amount":   amount,
		"currency": "INR",
		"receipt":  fmt.Sprintf("u%d-%d", userID, s.now().Unix()),
		"notes":    map[string]string{"user_id": strconv.FormatInt(userID, 10), "interval": interval},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/orders", bytes.NewReader(body))
	if err != nil {
		return Order{}, err
	}
	req.SetBasicAuth(keys.keyID, keys.secret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return Order{}, fmt.Errorf("razorpay: create order: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return Order{}, fmt.Errorf("razorpay: create order: status %d: %s", resp.StatusCode, snippet(raw))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ID == "" {
		return Order{}, fmt.Errorf("razorpay: create order: unreadable response")
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO razorpay_payments (order_id, user_id, plan_interval, amount_paise) VALUES ($1, $2, $3, $4)`,
		out.ID, userID, interval, amount); err != nil {
		return Order{}, fmt.Errorf("razorpay: record order: %w", err)
	}
	return Order{OrderID: out.ID, Amount: amount, Currency: "INR", KeyID: keys.keyID}, nil
}

func snippet(b []byte) string {
	if len(b) > 200 {
		b = b[:200]
	}
	return string(b)
}

// Verify checks the signature Razorpay's checkout hands the browser (HMAC-SHA256 of
// "order_id|payment_id" with the key secret) and credits the order, which must belong to userID.
func (s *Service) Verify(ctx context.Context, userID int64, orderID, paymentID, signature string) (time.Time, error) {
	if s == nil || s.pool == nil {
		return time.Time{}, ErrDisabled
	}
	_, accepted, err := s.current(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if len(accepted) == 0 {
		return time.Time{}, ErrDisabled
	}
	msg := []byte(orderID + "|" + paymentID)
	if !slices.ContainsFunc(accepted, func(k credentials) bool { return validMAC(k.secret, msg, signature) }) {
		return time.Time{}, ErrBadSignature
	}
	return s.fulfill(ctx, orderID, paymentID, userID)
}

// HandleWebhook verifies a delivery (HMAC-SHA256 of the raw body with the webhook secret) and
// credits the order on a captured payment. Other events are acknowledged and ignored.
func (s *Service) HandleWebhook(ctx context.Context, raw []byte, signature string) error {
	if s == nil || s.pool == nil {
		return ErrDisabled
	}
	_, accepted, err := s.current(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(accepted, func(k credentials) bool { return k.webhook != "" }) {
		return ErrDisabled
	}
	if !slices.ContainsFunc(accepted, func(k credentials) bool { return k.webhook != "" && validMAC(k.webhook, raw, signature) }) {
		return ErrBadSignature
	}
	var ev struct {
		Event   string `json:"event"`
		Payload struct {
			Payment struct {
				Entity struct {
					ID      string `json:"id"`
					OrderID string `json:"order_id"`
					Status  string `json:"status"`
				} `json:"entity"`
			} `json:"payment"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &ev); err != nil {
		return fmt.Errorf("razorpay: unreadable webhook: %w", err)
	}
	if ev.Event != "payment.captured" && ev.Event != "order.paid" {
		return nil
	}
	e := ev.Payload.Payment.Entity
	if e.OrderID == "" || e.ID == "" {
		return nil
	}
	if _, err := s.fulfill(ctx, e.OrderID, e.ID, 0); err != nil && !errors.Is(err, ErrUnknownOrder) {
		return err
	}
	return nil
}

func validMAC(secret string, msg []byte, signature string) bool {
	want, err := hex.DecodeString(strings.TrimSpace(signature))
	if err != nil || len(want) == 0 {
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(msg)
	return subtle.ConstantTimeCompare(m.Sum(nil), want) == 1
}

// fulfill credits the order once. wantUser, when non-zero, must own it. It returns the user's
// resulting pro_until_granted; a repeat delivery returns the same value without extending again.
func (s *Service) fulfill(ctx context.Context, orderID, paymentID string, wantUser int64) (time.Time, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID int64
	var interval, status string
	err = tx.QueryRow(ctx,
		`SELECT user_id, plan_interval, status FROM razorpay_payments WHERE order_id = $1 FOR UPDATE`, orderID).
		Scan(&userID, &interval, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, ErrUnknownOrder
	}
	if err != nil {
		return time.Time{}, err
	}
	if wantUser != 0 && userID != wantUser {
		return time.Time{}, ErrUnknownOrder
	}

	var until time.Time
	if status == "paid" {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(pro_until_granted, now()) FROM users WHERE id = $1`, userID).Scan(&until); err != nil {
			return time.Time{}, err
		}
		return until, nil
	}

	period := "30 days"
	if interval == IntervalYear {
		period = "365 days"
	}
	if err := tx.QueryRow(ctx,
		`UPDATE users SET pro_until_granted = GREATEST(COALESCE(pro_until_granted, now()), now()) + $2::interval
		 WHERE id = $1 RETURNING pro_until_granted`, userID, period).Scan(&until); err != nil {
		return time.Time{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE razorpay_payments SET status = 'paid', payment_id = $2, paid_at = now() WHERE order_id = $1`,
		orderID, paymentID); err != nil {
		return time.Time{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return time.Time{}, err
	}
	return until, nil
}
