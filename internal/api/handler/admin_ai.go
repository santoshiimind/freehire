package handler

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/ai/byok"
	"github.com/strelov1/freehire/internal/ai/gatewayadmin"
	"github.com/strelov1/freehire/internal/ai/sitekey"
	"github.com/strelov1/freehire/internal/identity/adminstore"
)

// adminAIHandlers serves the AI tab of the admin dashboard: the gateway's provider keys and
// what AI has been used, in total and per account. Plain Fiber routes like the rest of /admin.
// gateway is nil when the gateway's admin API is not configured; action counts still show.
type adminAIHandlers struct {
	gateway *gatewayadmin.Client
	usage   func(context.Context, int) ([]adminstore.AIUse, error)
	sites   siteKeyStore
}

// siteKeyStore is sitekey.Store: the endpoints set from this dashboard and their spend.
type siteKeyStore interface {
	List(context.Context) ([]sitekey.Key, error)
	Add(context.Context, sitekey.Input) error
	SetActive(context.Context, int64, bool) error
	Delete(context.Context, int64) error
	Spend(context.Context, int) ([]sitekey.Spend, error)
}

func (h *adminAIHandlers) register(api fiber.Router, mw middleware) {
	api.Get("/admin/ai/usage", mw.cookie, mw.admin, h.report)
	api.Get("/admin/ai/site-keys", mw.cookie, mw.admin, h.siteKeys)
	api.Post("/admin/ai/site-keys", mw.cookie, mw.admin, h.addSiteKey)
	api.Patch("/admin/ai/site-keys/:id", mw.cookie, mw.admin, h.setSiteKey)
	api.Delete("/admin/ai/site-keys/:id", mw.cookie, mw.admin, h.deleteSiteKey)
	api.Get("/admin/ai/providers", mw.cookie, mw.admin, h.providers)
	api.Post("/admin/ai/providers/:provider/keys", mw.cookie, mw.admin, h.addKey)
	api.Patch("/admin/ai/providers/:provider/keys/:key", mw.cookie, mw.admin, h.setKey)
	api.Delete("/admin/ai/providers/:provider/keys/:key", mw.cookie, mw.admin, h.deleteKey)
}

const (
	// maxAIUsers bounds the per-account table, and with it the gateway reads behind it.
	maxAIUsers = 50
	// aiCostBudget bounds all gateway reads of one report.
	aiCostBudget = 20 * time.Second
)

type aiCount struct {
	Label string `json:"label"`
	Used  int64  `json:"used"`
}

type aiUser struct {
	ID      int64               `json:"id"`
	Email   string              `json:"email"`
	Used    int64               `json:"used"`
	Feature []aiCount           `json:"features"`
	Gateway *gatewayadmin.Usage `json:"gateway"`
	Site    *sitekey.Spend      `json:"site"`
	keyID   string
}

type aiProviderUsage struct {
	Provider string             `json:"provider"`
	Usage    gatewayadmin.Usage `json:"usage"`
}

type aiReport struct {
	Days       int                 `json:"days"`
	Connected  bool                `json:"connected"`
	Total      *gatewayadmin.Usage `json:"total"`
	ByProvider []aiProviderUsage   `json:"by_provider"`
	ByFeature  []aiCount           `json:"by_feature"`
	ByDay      []aiCount           `json:"by_day"`
	Site       sitekey.Spend       `json:"site"`
	Users      []aiUser            `json:"users"`
}

func (h *adminAIHandlers) report(c *fiber.Ctx) error {
	days := min(max(c.QueryInt("days", 30), 1), 90)
	rows, err := h.usage(c.UserContext(), days)
	if err != nil {
		return err
	}
	out := summarizeAIUse(rows)
	out.Days = days
	spend, err := h.sites.Spend(c.UserContext(), days)
	if err != nil {
		return err
	}
	addSiteSpend(&out, spend)

	if h.gateway != nil {
		ctx, cancel := context.WithTimeout(c.UserContext(), aiCostBudget)
		defer cancel()
		h.addCosts(ctx, &out, days)
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": out})
}

// addCosts fills in the gateway's figures. A gateway that does not answer leaves them empty:
// the action counts are still worth showing.
func (h *adminAIHandlers) addCosts(ctx context.Context, out *aiReport, days int) {
	to := time.Now()
	from := to.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)

	total, err := h.gateway.Usage(ctx, from, to, gatewayadmin.Filter{})
	if err != nil {
		log.Printf("admin ai: %v", err)
		return
	}
	out.Connected, out.Total = true, &total

	providers, err := h.gateway.Providers(ctx)
	if err != nil {
		log.Printf("admin ai: %v", err)
		return
	}
	for _, p := range providers {
		u, err := h.gateway.Usage(ctx, from, to, gatewayadmin.Filter{Provider: p.Name})
		if err != nil {
			log.Printf("admin ai: %v", err)
			return
		}
		out.ByProvider = append(out.ByProvider, aiProviderUsage{Provider: p.Name, Usage: u})
	}
	for i := range out.Users {
		if out.Users[i].keyID == "" {
			continue
		}
		u, err := h.gateway.Usage(ctx, from, to, gatewayadmin.Filter{VirtualKeyID: out.Users[i].keyID})
		if err != nil {
			log.Printf("admin ai: %v", err)
			return
		}
		out.Users[i].Gateway = &u
	}
}

// summarizeAIUse totals the metered actions by feature, day and account, the busiest first.
func summarizeAIUse(rows []adminstore.AIUse) aiReport {
	features, days := map[string]int64{}, map[string]int64{}
	users := map[int64]*aiUser{}
	perUser := map[int64]map[string]int64{}
	for _, r := range rows {
		features[r.Feature] += r.Used
		days[r.Day] += r.Used
		u, ok := users[r.UserID]
		if !ok {
			u = &aiUser{ID: r.UserID, Email: r.Email, keyID: r.KeyID}
			users[r.UserID], perUser[r.UserID] = u, map[string]int64{}
		}
		u.Used += r.Used
		perUser[r.UserID][r.Feature] += r.Used
	}

	out := aiReport{
		ByProvider: []aiProviderUsage{},
		ByFeature:  aiCounts(features),
		ByDay:      aiCounts(days),
		Users:      []aiUser{},
	}
	slices.SortFunc(out.ByDay, func(a, b aiCount) int { return strings.Compare(a.Label, b.Label) })
	for id, u := range users {
		u.Feature = aiCounts(perUser[id])
		out.Users = append(out.Users, *u)
	}
	slices.SortFunc(out.Users, func(a, b aiUser) int {
		return cmp.Or(cmp.Compare(b.Used, a.Used), cmp.Compare(a.ID, b.ID))
	})
	out.Users = out.Users[:min(len(out.Users), maxAIUsers)]
	return out
}

func aiCounts(m map[string]int64) []aiCount {
	out := []aiCount{}
	for label, used := range m {
		out = append(out, aiCount{Label: label, Used: used})
	}
	slices.SortFunc(out, func(a, b aiCount) int {
		return cmp.Or(cmp.Compare(b.Used, a.Used), strings.Compare(a.Label, b.Label))
	})
	return out
}

// addSiteSpend adds what was spent on the dashboard-set endpoints to the report: the total,
// and each account's share. An account with spend but no metered action (the free calls are
// not metered) gets a row of its own.
func addSiteSpend(out *aiReport, spend []sitekey.Spend) {
	for _, s := range spend {
		out.Site.Calls += s.Calls
		out.Site.InputTokens += s.InputTokens
		out.Site.OutputTokens += s.OutputTokens
		out.Site.CostUSD += s.CostUSD
		out.Site.Uncounted += s.Uncounted

		i := slices.IndexFunc(out.Users, func(u aiUser) bool { return u.ID == s.UserID })
		if i < 0 {
			email := cmp.Or(s.Email, "Visitors who are not signed in")
			out.Users = append(out.Users, aiUser{ID: s.UserID, Email: email, Feature: []aiCount{}})
			i = len(out.Users) - 1
		}
		out.Users[i].Site = &s
	}
}

func (h *adminAIHandlers) siteKeys(c *fiber.Ctx) error {
	keys, err := h.sites.List(c.UserContext())
	if err != nil {
		return err
	}
	c.Set("Cache-Control", "no-store")
	return c.JSON(fiber.Map{"data": keys})
}

// siteKeyError words what the store refused; its ErrInvalid messages are safe to show.
func siteKeyError(err error) error {
	switch {
	case errors.Is(err, byok.ErrInvalid):
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	case errors.Is(err, sitekey.ErrNotFound):
		return fiber.NewError(fiber.StatusNotFound, err.Error())
	case errors.Is(err, sitekey.ErrUnavailable):
		return fiber.NewError(fiber.StatusServiceUnavailable, err.Error())
	}
	return err
}

func (h *adminAIHandlers) addSiteKey(c *fiber.Ctx) error {
	var in sitekey.Input
	if err := c.BodyParser(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := h.sites.Add(c.UserContext(), in); err != nil {
		return siteKeyError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func siteKeyID(c *fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid key id")
	}
	return id, nil
}

func (h *adminAIHandlers) setSiteKey(c *fiber.Ctx) error {
	id, err := siteKeyID(c)
	if err != nil {
		return err
	}
	var body struct {
		Active *bool `json:"active"`
	}
	if err := c.BodyParser(&body); err != nil || body.Active == nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := h.sites.SetActive(c.UserContext(), id, *body.Active); err != nil {
		return siteKeyError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *adminAIHandlers) deleteSiteKey(c *fiber.Ctx) error {
	id, err := siteKeyID(c)
	if err != nil {
		return err
	}
	if err := h.sites.Delete(c.UserContext(), id); err != nil {
		return siteKeyError(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

var errNoGatewayAdmin = fiber.NewError(fiber.StatusServiceUnavailable,
	"the AI gateway's admin login is not configured on the server")

// gatewayFailed logs why and tells the dashboard only that the gateway refused.
func gatewayFailed(err error) error {
	log.Printf("admin ai: %v", err)
	return fiber.NewError(fiber.StatusBadGateway, "the AI gateway did not accept that")
}

func (h *adminAIHandlers) providers(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	list := []gatewayadmin.Provider{}
	if h.gateway != nil {
		got, err := h.gateway.Providers(c.UserContext())
		if err != nil {
			return gatewayFailed(err)
		}
		list = got
	}
	return c.JSON(fiber.Map{"data": fiber.Map{
		"connected": h.gateway != nil, "providers": list, "supported": gatewayadmin.Providers,
	}})
}

// target is the provider a key route names, refused unless the dashboard offers it.
func (h *adminAIHandlers) target(c *fiber.Ctx) (string, error) {
	if h.gateway == nil {
		return "", errNoGatewayAdmin
	}
	provider := c.Params("provider")
	if !slices.Contains(gatewayadmin.Providers, provider) {
		return "", fiber.NewError(fiber.StatusBadRequest, "unsupported provider")
	}
	return provider, nil
}

func (h *adminAIHandlers) addKey(c *fiber.Ctx) error {
	provider, err := h.target(c)
	if err != nil {
		return err
	}
	var body struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	name, value := strings.TrimSpace(body.Name), strings.TrimSpace(body.Value)
	if name == "" || len(name) > 60 || len(value) < 8 || len(value) > 500 {
		return fiber.NewError(fiber.StatusBadRequest, "a name and an API key are required")
	}
	if err := h.gateway.AddKey(c.UserContext(), provider, name, value); err != nil {
		return gatewayFailed(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *adminAIHandlers) setKey(c *fiber.Ctx) error {
	provider, err := h.target(c)
	if err != nil {
		return err
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.BodyParser(&body); err != nil || body.Enabled == nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if err := h.gateway.SetKeyEnabled(c.UserContext(), provider, c.Params("key"), *body.Enabled); err != nil {
		return gatewayFailed(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *adminAIHandlers) deleteKey(c *fiber.Ctx) error {
	provider, err := h.target(c)
	if err != nil {
		return err
	}
	if err := h.gateway.DeleteKey(c.UserContext(), provider, c.Params("key")); err != nil {
		return gatewayFailed(err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
