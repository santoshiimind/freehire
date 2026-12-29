package handler

import (
	"context"
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/identity/razorpay"
)

// razorpayKeyStore is razorpay.Service as the admin dashboard uses it.
type razorpayKeyStore interface {
	Status(context.Context) (razorpay.Status, error)
	SaveKeys(context.Context, string, razorpay.KeyInput, int64) error
	Switch(context.Context, string) error
}

// adminRazorpayHandlers serves the payment keys on the admin dashboard. Secrets go in and are
// never sent back.
type adminRazorpayHandlers struct{ keys razorpayKeyStore }

func (h *adminRazorpayHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/admin/razorpay/keys", mw.cookie, mw.admin, h.status)
	api.Put("/admin/razorpay/keys/:mode", mw.cookie, mw.admin, h.save)
	api.Post("/admin/razorpay/mode", mw.cookie, mw.admin, h.switchMode)
}

func (h *adminRazorpayHandlers) status(c *fiber.Ctx) error {
	st, err := h.keys.Status(c.UserContext())
	if err != nil {
		return razorpayKeyError(err)
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": st})
}

// razorpayKeyError words what the service refused.
func razorpayKeyError(err error) error {
	var refused razorpay.InputError
	switch {
	case errors.As(err, &refused):
		return fiber.NewError(fiber.StatusBadRequest, refused.Error())
	case errors.Is(err, razorpay.ErrCannotStore):
		return fiber.NewError(fiber.StatusServiceUnavailable, err.Error())
	}
	return err
}

func (h *adminRazorpayHandlers) save(c *fiber.Ctx) error {
	adminID, err := requireUserID(c)
	if err != nil {
		return err
	}
	var in razorpay.KeyInput
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	mode := c.Params("mode")
	if err := h.keys.SaveKeys(c.UserContext(), mode, in, adminID); err != nil {
		return razorpayKeyError(err)
	}
	log.Printf("razorpay: admin %d saved the %q keys", adminID, mode)
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *adminRazorpayHandlers) switchMode(c *fiber.Ctx) error {
	adminID, err := requireUserID(c)
	if err != nil {
		return err
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := h.keys.Switch(c.UserContext(), body.Mode); err != nil {
		return razorpayKeyError(err)
	}
	log.Printf("razorpay: admin %d switched payments to %q", adminID, body.Mode)
	return c.SendStatus(fiber.StatusNoContent)
}
