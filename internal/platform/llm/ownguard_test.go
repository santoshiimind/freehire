package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestIsPublicIP(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8":         true,
		"2606:4700::1111": true,
		"127.0.0.1":       false,
		"10.0.0.5":        false,
		"172.16.3.4":      false,
		"192.168.1.1":     false,
		"169.254.169.254": false, // cloud metadata
		"100.64.0.1":      false,
		"0.0.0.0":         false,
		"::1":             false,
		"fe80::1":         false,
		"::ffff:10.0.0.1": false,
	} {
		if got := IsPublicIP(netip.MustParseAddr(addr)); got != want {
			t.Errorf("IsPublicIP(%s) = %v, want %v", addr, got, want)
		}
	}
}

// An account's own endpoint must never reach a private address, however the URL was typed.
func TestOwnClientRefusesLoopback(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hit = true }))
	t.Cleanup(srv.Close)

	c, err := NewOwnClient(Endpoint{BaseURL: srv.URL, APIKey: "sk-test-12345678", Model: "m"})
	if err != nil {
		t.Fatalf("NewOwnClient: %v", err)
	}
	// langchaingo flattens the transport error into "failed to reach API server", so the
	// refusal is proven by the call failing and the server never being touched.
	if _, err := c.GenerateJSON(context.Background(), "sys", "usr"); err == nil {
		t.Fatal("call to a loopback endpoint succeeded")
	}
	if hit {
		t.Error("the loopback server received a request")
	}
}

// Binding a service client to an account's own endpoint replaces the whole endpoint and drops
// the service credential, so a refused personal key can never spend the operator's.
func TestAsCallerOwnReplacesEndpointAndCredential(t *testing.T) {
	base, err := New("https://service.example/v1", "sk-service", "service-model")
	if err != nil {
		t.Fatal(err)
	}
	got := base.AsCaller(NewOwnCaller(Endpoint{BaseURL: "https://own.example/v1", APIKey: "sk-own", Model: "own-model"}))
	if got == base {
		t.Fatal("AsCaller returned the service client unchanged")
	}
	if got.baseURL != "https://own.example/v1" || got.apiKey != "sk-own" || got.modelID != "own-model" {
		t.Errorf("endpoint = %q / %q / %q", got.baseURL, got.apiKey, got.modelID)
	}
	if got.fallbackKey != "" || !got.own {
		t.Errorf("own client must have no fallback credential (fallback=%q own=%v)", got.fallbackKey, got.own)
	}

	// A nil service client still yields a working client.
	var none *Client
	if c := none.AsCaller(NewOwnCaller(Endpoint{BaseURL: "https://own.example/v1", APIKey: "sk-own", Model: "m"})); c == nil {
		t.Error("nil service client produced no own client")
	}
}
