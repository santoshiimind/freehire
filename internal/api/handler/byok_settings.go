package handler

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/ai/byok"
	"github.com/strelov1/freehire/internal/ai/llmkey"
	"github.com/strelov1/freehire/internal/ai/plan"
	"github.com/strelov1/freehire/internal/platform/llm"
)

// byokHandlers serves the account settings card where a person brings their own model
// endpoint. Cookie-only (mw.cookie): an API key must not be able to read or replace the
// account's provider key. Plain Fiber routes, outside the generated contract, because the
// key never appears in a response and the shape is private to the settings page.
type byokHandlers struct {
	store *byok.Store
	keys  *llmkey.Resolver

	mu       sync.Mutex
	attempts map[int64][]time.Time
}

func newBYOKHandlers(store *byok.Store, keys *llmkey.Resolver) *byokHandlers {
	return &byokHandlers{store: store, keys: keys, attempts: map[int64][]time.Time{}}
}

func (h *byokHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/me/ai-key", mw.cookie, h.get)
	api.Put("/me/ai-key", mw.cookie, h.put)
	api.Delete("/me/ai-key", mw.cookie, h.delete)
}

type byokStatusBody struct {
	Available  bool   `json:"available"`
	Required   bool   `json:"required"`
	Configured bool   `json:"configured"`
	BaseURL    string `json:"base_url,omitempty"`
	Model      string `json:"model,omitempty"`
	KeyHint    string `json:"key_hint,omitempty"`
}

func (h *byokHandlers) get(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	body := byokStatusBody{Required: h.keys.MustBringKey()}
	// The web client unwraps `{ data: T }` on every endpoint (requestData).
	if h.store == nil {
		return c.JSON(fiber.Map{"data": body})
	}
	st, err := h.store.Status(c.UserContext(), userID)
	if err != nil {
		return err
	}
	body.Available = true
	body.Configured, body.BaseURL, body.Model, body.KeyHint = st.Configured, st.BaseURL, st.Model, st.KeyHint
	return c.JSON(fiber.Map{"data": body})
}

type byokPutBody struct {
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	APIKey  string `json:"api_key"`
}

// maxVerifyPerMinute bounds how often one account can make the server call out to a host it
// chose: the verification is a real request to a third party.
const maxVerifyPerMinute = 6

func (h *byokHandlers) allow(userID int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	recent := h.attempts[userID][:0]
	for _, t := range h.attempts[userID] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	if len(recent) >= maxVerifyPerMinute {
		h.attempts[userID] = recent
		return false
	}
	h.attempts[userID] = append(recent, now)
	return true
}

func (h *byokHandlers) put(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	if h.store == nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, byok.ErrUnavailable.Error())
	}
	var in byokPutBody
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	if !h.allow(userID) {
		return fiber.NewError(fiber.StatusTooManyRequests, "too many attempts, try again in a minute")
	}

	ctx := c.UserContext()
	base, err := byok.ValidateBaseURL(ctx, in.BaseURL)
	if err != nil {
		return badSettings(err)
	}
	key := strings.TrimSpace(in.APIKey)
	if key == "" {
		// Changing only the model or URL keeps the stored key.
		existing, ok := h.store.Endpoint(ctx, userID)
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, "an API key is required")
		}
		key = existing.APIKey
	}
	model := strings.TrimSpace(in.Model)

	// Prove the key works before it is stored, so the page reports a bad key now rather than
	// on the first CV a person uploads.
	if err := byok.Verify(ctx, llm.Endpoint{BaseURL: base, APIKey: key, Model: model}); err != nil {
		return badSettings(err)
	}
	if err := h.store.Save(ctx, userID, byok.Input{BaseURL: base, Model: model, APIKey: key}); err != nil {
		return badSettings(err)
	}
	return h.get(c)
}

func (h *byokHandlers) delete(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	if h.store == nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, byok.ErrUnavailable.Error())
	}
	if err := h.store.Delete(c.UserContext(), userID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// badSettings maps a refusal of what the person typed to a 400 carrying its own message, and
// everything else to the server's usual error handling.
func badSettings(err error) error {
	if errors.Is(err, byok.ErrInvalid) {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if errors.Is(err, byok.ErrUnavailable) {
		return fiber.NewError(fiber.StatusServiceUnavailable, err.Error())
	}
	return err
}

// errOwnKeyNeeded is what the paid-AI gate answers an account that must bring a key and has
// none. Its message is shown to the person as it stands.
var errOwnKeyNeeded = errors.New("add your own API key in Settings to use AI features")

// byokEntitlement lets an account's own key stand in for a paid plan: whoever pays for the
// model calls does not need to have paid us. Where a deployment requires bringing a key,
// the paid plan alone is not enough either. Everything else is the wrapped plan's.
type byokEntitlement struct {
	paidEntitlement
	own     *byok.Store
	require bool
}

func withBYOK(inner paidEntitlement, own *byok.Store, require bool) paidEntitlement {
	if inner == nil || (own == nil && !require) {
		return inner
	}
	return byokEntitlement{paidEntitlement: inner, own: own, require: require}
}

// RequirePaid is the gate's question. An account with its own endpoint passes; with bring-your-
// own-key required and none set it is refused with errOwnKeyNeeded.
func (e byokEntitlement) RequirePaid(ctx context.Context, userID int64) (plan.Tier, error) {
	if e.own.Has(ctx, userID) {
		return plan.TierFree, nil
	}
	if e.require {
		return plan.TierFree, errOwnKeyNeeded
	}
	return e.paidEntitlement.RequirePaid(ctx, userID)
}
