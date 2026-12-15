package handler

import (
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"
)

func TestRequestCountry(t *testing.T) {
	cases := map[string]string{"IN": "IN", " in ": "IN", "XX": "", "T1": "", "": "", "IND": "", "1A": ""}
	app := fiber.New()
	for header, want := range cases {
		ctx := app.AcquireCtx(&fasthttp.RequestCtx{})
		ctx.Request().Header.Set("CF-IPCountry", header)
		if got := requestCountry(ctx); got != want {
			t.Errorf("CF-IPCountry %q: got %q, want %q", header, got, want)
		}
		app.ReleaseCtx(ctx)
	}
}
