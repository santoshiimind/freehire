package handler

import (
	"errors"
	"io"
	"log"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/identity/razorpay"
)

// razorpayHandlers serves the Razorpay checkout. Plain Fiber routes outside the generated
// contract: the shapes are private to the pricing page, and the webhook needs the raw body.
type razorpayHandlers struct{ svc *razorpay.Service }

func newRazorpayHandlers(svc *razorpay.Service) *razorpayHandlers { return &razorpayHandlers{svc: svc} }

func (h *razorpayHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/razorpay/config", h.config)
	api.Post("/razorpay/order", mw.cookie, h.order)
	api.Post("/razorpay/verify", mw.cookie, h.verify)
	api.Post("/razorpay/webhook", h.webhook)
}

func (h *razorpayHandlers) config(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": h.svc.Public(c.UserContext())})
}

func (h *razorpayHandlers) order(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	var in struct {
		Interval string `json:"interval"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	order, err := h.svc.CreateOrder(c.UserContext(), userID, in.Interval)
	switch {
	case errors.Is(err, razorpay.ErrDisabled):
		return fiber.NewError(fiber.StatusServiceUnavailable, "payments are not available")
	case errors.Is(err, razorpay.ErrBadInterval):
		return fiber.NewError(fiber.StatusBadRequest, "unknown plan")
	case err != nil:
		log.Printf("razorpay: user %d order: %v", userID, err)
		return fiber.NewError(fiber.StatusBadGateway, "could not start the payment, try again")
	}
	return c.JSON(fiber.Map{"data": order})
}

func (h *razorpayHandlers) verify(c *fiber.Ctx) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	var in struct {
		OrderID   string `json:"razorpay_order_id"`
		PaymentID string `json:"razorpay_payment_id"`
		Signature string `json:"razorpay_signature"`
	}
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request body")
	}
	until, err := h.svc.Verify(c.UserContext(), userID, in.OrderID, in.PaymentID, in.Signature)
	switch {
	case errors.Is(err, razorpay.ErrDisabled):
		return fiber.NewError(fiber.StatusServiceUnavailable, "payments are not available")
	case errors.Is(err, razorpay.ErrBadSignature), errors.Is(err, razorpay.ErrUnknownOrder):
		return fiber.NewError(fiber.StatusBadRequest, "payment could not be verified")
	case err != nil:
		log.Printf("razorpay: user %d verify: %v", userID, err)
		return fiber.NewError(fiber.StatusInternalServerError, "could not confirm the payment")
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"pro_until": until}})
}

// webhook takes Razorpay's signed delivery. A bad signature is refused; anything else we can
// not process answers 500 so Razorpay retries it.
func (h *razorpayHandlers) webhook(c *fiber.Ctx) error {
	raw := c.Body()
	if len(raw) == 0 {
		raw, _ = io.ReadAll(c.Context().RequestBodyStream())
	}
	err := h.svc.HandleWebhook(c.UserContext(), raw, c.Get("X-Razorpay-Signature"))
	switch {
	case errors.Is(err, razorpay.ErrDisabled):
		return c.SendStatus(fiber.StatusNotFound)
	case errors.Is(err, razorpay.ErrBadSignature):
		return c.SendStatus(fiber.StatusUnauthorized)
	case err != nil:
		log.Printf("razorpay: webhook: %v", err)
		return c.SendStatus(fiber.StatusInternalServerError)
	}
	return c.SendStatus(fiber.StatusOK)
}
