package gatewayadmin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// gateway answers the admin calls this package makes and records them as "METHOD path body".
func gateway(t *testing.T, fail string) (*Client, *[]string) {
	t.Helper()
	calls := &[]string{}
	replies := map[string]string{
		"GET /api/logs/stats": `{"total_requests":3,"total_tokens":900,"total_cost":0.02,"success_rate":100}`,

		"GET /api/providers": `{"providers":[{"name":"deepseek"}],"total":1}`,

		"GET /api/providers/deepseek/keys": `{"keys":[{"id":"k1","name":"main","value":{"value":"sk-a****wxyz"}},` +
			`{"id":"k2","name":"old","value":"sk","enabled":false}],"total":2}`,

		"GET /api/providers/deepseek/keys/k1": `{"id":"k1","name":"main","value":{"value":"sk-a****wxyz"},"enabled":true}`,

		"GET /api/governance/virtual-keys": `{"virtual_keys":[` +
			`{"id":"vk1","name":"freehire","provider_configs":[{"provider":"deepseek"}]},` +
			`{"id":"vk2","name":"someone-else","provider_configs":[]}]}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer YWRtaW46cHc=" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		call := r.Method + " " + r.URL.Path
		*calls = append(*calls, strings.TrimSpace(call+" "+string(body)))
		if call == fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if call == "POST /api/providers" {
			w.WriteHeader(http.StatusConflict)
			return
		}
		reply := replies[call]
		if reply == "" {
			reply = "{}"
		}
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/", "admin", "pw"), calls
}

func TestNewNeedsAnAdminLogin(t *testing.T) {
	if New("", "a", "b") != nil || New("http://x", "", "b") != nil || New("http://x", "a", "") != nil {
		t.Error("New with a missing setting returned a client")
	}
}

func TestProvidersMaskKeys(t *testing.T) {
	c, _ := gateway(t, "")
	got, err := c.Providers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Key{{ID: "k1", Name: "main", Masked: "••••wxyz", Enabled: true}, {ID: "k2", Name: "old", Masked: "••••"}}
	if len(got) != 1 || got[0].Name != "deepseek" || !slices.Equal(got[0].Keys, want) {
		t.Errorf("Providers = %+v", got)
	}
	if mask(json.RawMessage(`5`)) != "••••" {
		t.Error("an unreadable value was not hidden")
	}
}

func TestUsage(t *testing.T) {
	c, _ := gateway(t, "")
	u, err := c.Usage(context.Background(), time.Now().Add(-time.Hour), time.Now(), Filter{Provider: "deepseek", VirtualKeyID: "vk1"})
	if err != nil || u.Requests != 3 || u.Tokens != 900 || u.CostUSD != 0.02 {
		t.Errorf("Usage = %+v, %v", u, err)
	}
}

func TestAddKeyAllowsTheProviderOnTheAppsKeysOnly(t *testing.T) {
	c, calls := gateway(t, "")
	if err := c.AddKey(context.Background(), "openai", "second", "sk-new-value"); err != nil {
		t.Fatal(err)
	}
	var puts []string
	for _, call := range *calls {
		if strings.HasPrefix(call, "PUT ") {
			puts = append(puts, call)
		}
	}
	if len(puts) != 1 || !strings.HasPrefix(puts[0], "PUT /api/governance/virtual-keys/vk1 ") ||
		!strings.Contains(puts[0], `"provider":"openai"`) || !strings.Contains(puts[0], `"provider":"deepseek"`) {
		t.Errorf("policy updates = %q", puts)
	}

	// A provider the key already allows is left alone.
	before := len(*calls)
	if err := c.AddKey(context.Background(), "deepseek", "second", "sk-new-value"); err != nil {
		t.Fatal(err)
	}
	for _, call := range (*calls)[before:] {
		if strings.HasPrefix(call, "PUT ") {
			t.Errorf("unexpected %q", call)
		}
	}
}

func TestSwitchAndDeleteKey(t *testing.T) {
	c, calls := gateway(t, "")
	if err := c.SetKeyEnabled(context.Background(), "deepseek", "k1", false); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteKey(context.Background(), "deepseek", "k1"); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(*calls, "\n")
	if !strings.Contains(all, `"enabled":false`) || !strings.Contains(all, "DELETE /api/providers/deepseek/keys/k1") {
		t.Errorf("calls = %q", all)
	}
}

func TestFailuresAreReported(t *testing.T) {
	ctx := context.Background()
	for _, fail := range []string{
		"GET /api/providers", "GET /api/providers/deepseek/keys", "POST /api/providers",
		"POST /api/providers/openai/keys", "GET /api/governance/virtual-keys",
		"PUT /api/governance/virtual-keys/vk1", "GET /api/providers/deepseek/keys/k1",
	} {
		c, _ := gateway(t, fail)
		_, listErr := c.Providers(ctx)
		err := errors.Join(listErr,
			c.AddKey(ctx, "openai", "n", "sk-new-value"),
			c.SetKeyEnabled(ctx, "deepseek", "k1", true))
		if !errors.Is(err, ErrGateway) {
			t.Errorf("%s: err = %v, want ErrGateway", fail, err)
		}
	}
}
