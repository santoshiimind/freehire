// Package gatewayadmin lets the admin dashboard manage the LLM gateway: the providers' API
// keys, and what has been spent through them. It talks to the gateway's admin API (`/api`);
// nothing here makes a model call. internal/ai/llmkey uses the same API for per-user keys.
//
// A provider key is write-only from here: it is sent to the gateway when added and read back
// only in the gateway's redacted form.
package gatewayadmin

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Providers are the ones the dashboard offers.
var Providers = []string{"deepseek", "openai", "anthropic", "gemini", "groq", "mistral", "openrouter", "xai", "cerebras"}

// ErrGateway wraps every failure on the gateway's side. It never carries a request or response
// body, which could repeat a key.
var ErrGateway = errors.New("llm gateway")

// errStatus is a refusal by the gateway, kept so a caller can tell 404 and 409 apart.
type errStatus int

func (e errStatus) Error() string { return fmt.Sprintf("status %d", int(e)) }

// timeout bounds one admin call.
const timeout = 15 * time.Second

// appKey is the name of the virtual key the application calls the gateway with; per-user keys
// are named after it (see internal/ai/llmkey).
const appKey = "freehire"

// Client is one gateway's admin API.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// New returns nil when the admin API is not configured.
func New(baseURL, username, password string) *Client {
	if baseURL == "" || username == "" || password == "" {
		return nil
	}
	return &Client{
		base: strings.TrimSuffix(baseURL, "/"),
		// The gateway's admin-only handlers take the administrator as a Bearer token of
		// username:password; Basic authenticates but is not enough for them.
		token: base64.StdEncoding.EncodeToString([]byte(username + ":" + password)),
		http:  &http.Client{Timeout: timeout},
	}
}

// Key is one provider API key as the dashboard shows it.
type Key struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Masked  string `json:"masked"`
	Enabled bool   `json:"enabled"`
	Status  string `json:"status"`
}

// Provider is one configured provider and its keys.
type Provider struct {
	Name string `json:"name"`
	Keys []Key  `json:"keys"`
}

// Usage is what went through the gateway over a window. CostUSD is the gateway's list-price
// estimate, not a provider's invoice.
type Usage struct {
	Requests    int64   `json:"total_requests"`
	Tokens      int64   `json:"total_tokens"`
	CostUSD     float64 `json:"total_cost"`
	SuccessRate float64 `json:"success_rate"`
}

// Filter narrows a usage read to one provider or one virtual key.
type Filter struct {
	Provider     string
	VirtualKeyID string
}

// Usage reads the gateway's request log totals between two instants.
func (c *Client) Usage(ctx context.Context, from, to time.Time, f Filter) (Usage, error) {
	q := url.Values{
		"start_time": {from.UTC().Format(time.RFC3339)},
		"end_time":   {to.UTC().Format(time.RFC3339)},
	}
	if f.Provider != "" {
		q.Set("providers", f.Provider)
	}
	if f.VirtualKeyID != "" {
		q.Set("virtual_key_ids", f.VirtualKeyID)
	}
	var u Usage
	err := c.do(ctx, http.MethodGet, "/api/logs/stats?"+q.Encode(), nil, &u)
	return u, err
}

// Providers lists the configured providers with their redacted keys.
func (c *Client) Providers(ctx context.Context) ([]Provider, error) {
	var list struct {
		Providers []struct {
			Name string `json:"name"`
		} `json:"providers"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/providers", nil, &list); err != nil {
		return nil, err
	}
	out := make([]Provider, 0, len(list.Providers))
	for _, p := range list.Providers {
		var keys struct {
			Keys []struct {
				ID      string          `json:"id"`
				Name    string          `json:"name"`
				Value   json.RawMessage `json:"value"`
				Enabled *bool           `json:"enabled"`
				Status  string          `json:"status"`
			} `json:"keys"`
		}
		if err := c.do(ctx, http.MethodGet, keysPath(p.Name), nil, &keys); err != nil {
			return nil, err
		}
		provider := Provider{Name: p.Name, Keys: []Key{}}
		for _, k := range keys.Keys {
			provider.Keys = append(provider.Keys, Key{
				ID: k.ID, Name: k.Name, Masked: mask(k.Value),
				Enabled: k.Enabled == nil || *k.Enabled, Status: k.Status,
			})
		}
		out = append(out, provider)
	}
	return out, nil
}

// mask shows the last four characters of a key, whatever shape the gateway redacted it into.
func mask(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		var wrapped struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(raw, &wrapped) != nil {
			return "••••"
		}
		s = wrapped.Value
	}
	if len(s) < 4 || strings.HasSuffix(s, "****") {
		return "••••"
	}
	return "••••" + s[len(s)-4:]
}

// AddKey stores a new key for a provider, adding the provider first if the gateway does not
// have it, and lets the application's virtual keys use that provider: the gateway refuses a
// virtual key every provider its policy does not name.
func (c *Client) AddKey(ctx context.Context, provider, name, value string) error {
	err := c.do(ctx, http.MethodPost, "/api/providers", map[string]any{"provider": provider}, nil)
	var status errStatus
	if err != nil && (!errors.As(err, &status) || status != http.StatusConflict) {
		return err
	}
	if err := c.do(ctx, http.MethodPost, keysPath(provider), map[string]any{
		"name": name, "value": value, "models": []string{"*"}, "weight": 1, "enabled": true,
	}, nil); err != nil {
		return err
	}
	return c.allow(ctx, provider)
}

// SetKeyEnabled switches a key on or off. The gateway replaces the whole key on an update, so
// the current one is read and sent back; it keeps the stored secret when sent the redaction.
func (c *Client) SetKeyEnabled(ctx context.Context, provider, id string, enabled bool) error {
	path := keysPath(provider) + "/" + url.PathEscape(id)
	var key map[string]any
	if err := c.do(ctx, http.MethodGet, path, nil, &key); err != nil {
		return err
	}
	key["enabled"] = enabled
	return c.do(ctx, http.MethodPut, path, key, nil)
}

// DeleteKey removes a key from the gateway.
func (c *Client) DeleteKey(ctx context.Context, provider, id string) error {
	return c.do(ctx, http.MethodDelete, keysPath(provider)+"/"+url.PathEscape(id), nil, nil)
}

type providerConfig struct {
	Provider      string   `json:"provider"`
	Weight        *float64 `json:"weight,omitempty"`
	AllowedModels []string `json:"allowed_models,omitempty"`
	KeyIDs        []string `json:"key_ids,omitempty"`
}

// allow adds provider to the policy of every virtual key the application uses.
func (c *Client) allow(ctx context.Context, provider string) error {
	var list struct {
		VirtualKeys []struct {
			ID              string           `json:"id"`
			Name            string           `json:"name"`
			ProviderConfigs []providerConfig `json:"provider_configs"`
		} `json:"virtual_keys"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/governance/virtual-keys?search="+appKey, nil, &list); err != nil {
		return err
	}
	for _, vk := range list.VirtualKeys {
		if vk.Name != appKey && !strings.HasPrefix(vk.Name, appKey+"-user-") {
			continue
		}
		configs := vk.ProviderConfigs
		if slices.ContainsFunc(configs, func(p providerConfig) bool { return p.Provider == provider }) {
			continue
		}
		// A read answers key_ids as null where a write requires ["*"].
		for i := range configs {
			if len(configs[i].KeyIDs) == 0 {
				configs[i].KeyIDs = []string{"*"}
			}
		}
		configs = append(configs, providerConfig{Provider: provider, AllowedModels: []string{"*"}, KeyIDs: []string{"*"}})
		if err := c.do(ctx, http.MethodPut, "/api/governance/virtual-keys/"+url.PathEscape(vk.ID),
			map[string]any{"provider_configs": configs}, nil); err != nil {
			return err
		}
	}
	return nil
}

func keysPath(provider string) string {
	return "/api/providers/" + url.PathEscape(provider) + "/keys"
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var blob []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%w: encode request: %w", ErrGateway, err)
		}
		blob = encoded
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(blob))
	if err != nil {
		return fmt.Errorf("%w: build request: %w", ErrGateway, err)
	}
	if blob != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrGateway, req.URL.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%w: %s: %w", ErrGateway, req.URL.Path, errStatus(resp.StatusCode))
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: %s: decode response: %w", ErrGateway, req.URL.Path, err)
	}
	return nil
}
