package handler

import (
	"context"
	"log"
	"sync/atomic"

	"github.com/gofiber/fiber/v2"
)

// maxCVRetry bounds how many CVs one request sends to the model.
const maxCVRetry = 200

// cvRetryHandlers reads failed CVs again, at an admin's request. The reads run one at a time
// after the response, and the accounts are not told. One batch runs at a time: a second would
// pick the same CVs, still marked failed, and read them twice.
type cvRetryHandlers struct {
	failed func(ctx context.Context, limit int) ([]int64, int, error)
	read   func(ctx context.Context, userID int64) error

	running atomic.Bool
}

func (h *cvRetryHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/admin/ai/cv-retry", mw.cookie, mw.admin, h.count)
	api.Post("/admin/ai/cv-retry", mw.cookie, mw.admin, h.retry)
}

func (h *cvRetryHandlers) count(c *fiber.Ctx) error {
	_, total, err := h.failed(c.UserContext(), 1)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"data": fiber.Map{"failed": total, "running": h.running.Load()}})
}

func (h *cvRetryHandlers) retry(c *fiber.Ctx) error {
	limit := min(max(c.QueryInt("limit", 5), 1), maxCVRetry)
	if !h.running.CompareAndSwap(false, true) {
		return fiber.NewError(fiber.StatusConflict, "a batch is still being read; wait for it to finish")
	}
	ids, total, err := h.failed(c.UserContext(), limit)
	if err != nil {
		h.running.Store(false)
		return err
	}
	// The request's context ends with the response, before the reads do.
	ctx := context.WithoutCancel(c.UserContext())
	go func() {
		defer h.running.Store(false)
		for _, id := range ids {
			if err := h.read(ctx, id); err != nil {
				log.Printf("cv retry: user %d: %v", id, err)
			}
		}
	}()
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"data": fiber.Map{"started": len(ids), "failed": total}})
}

// rereadCV reads one stored CV again and waits for the outcome, which lands on the account.
func (h *resumeHandlers) rereadCV(ctx context.Context, userID int64) error {
	text, uploadedAt, err := h.resume.TextAndUploadedAt(ctx, userID)
	if err != nil {
		return err
	}
	if err := h.resume.MarkExtractPending(ctx, userID, uploadedAt); err != nil {
		return err
	}
	h.extractStructuredResume(userID, text, &uploadedAt)
	return nil
}
