//go:build integration

package sitekey

import (
	"context"
	"errors"
	"testing"

	"github.com/strelov1/freehire/internal/platform/llm"
	"github.com/strelov1/freehire/internal/platform/testdb"
	"github.com/strelov1/freehire/internal/platform/tokencrypt"
)

// testKey is a made-up value; nothing is called with it.
const testKey = "made-up-key" //nolint:gosec // not a credential

func TestStoreKeepsOneActiveKeyAndCountsSpend(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	cipher, err := tokencrypt.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := New(pool, cipher)
	s.check = func(_ context.Context, e llm.Endpoint) (string, error) { return e.BaseURL, nil }

	if _, ok := s.Endpoint(ctx, 0); ok {
		t.Fatal("an endpoint before any was saved")
	}
	in := Input{Name: "first", BaseURL: "https://one.example/v1", Model: "m1", APIKey: testKey, InputPrice: 1, OutputPrice: 2}
	if err := s.Add(ctx, in); err != nil {
		t.Fatalf("Add: %v", err)
	}
	in.Name, in.Model = "second", "m2"
	if err := s.Add(ctx, in); err != nil {
		t.Fatalf("Add: %v", err)
	}
	keys, err := s.List(ctx)
	if err != nil || len(keys) != 2 || !keys[0].Active || keys[1].Active || keys[0].KeyHint != "-key" {
		t.Fatalf("List = %+v, %v, want the first one active", keys, err)
	}
	if err := s.SetActive(ctx, keys[1].ID, true); err != nil {
		t.Fatalf("SetActive: %v", err)
	}

	var user int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ('spender@example.test') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	e, ok := s.Endpoint(ctx, user)
	if !ok || e.Model != "m2" || e.APIKey != testKey {
		t.Fatalf("Endpoint = %q %v, want the second model", e.Model, ok)
	}
	e.Meter.Observe(llm.Generation{Usage: &llm.Usage{Input: 1_000_000, Output: 500_000}})
	guest, _ := s.Endpoint(ctx, 0)
	guest.Meter.Observe(llm.Generation{})
	if err := e.Meter.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	spend, err := s.Spend(ctx, 30)
	if err != nil || len(spend) != 2 {
		t.Fatalf("Spend = %+v, %v, want two spenders", spend, err)
	}
	if spend[0].UserID != user || spend[0].Email != "spender@example.test" || spend[0].CostUSD != 2 {
		t.Errorf("signed-in spend = %+v, want 2 dollars", spend[0])
	}
	if spend[1].UserID != 0 || spend[1].Calls != 1 || spend[1].Uncounted != 1 {
		t.Errorf("visitor spend = %+v, want one uncounted call", spend[1])
	}

	if err := s.SetActive(ctx, keys[1].ID, false); err != nil {
		t.Fatalf("switch off: %v", err)
	}
	if _, ok := s.Endpoint(ctx, user); ok {
		t.Error("an endpoint with none active")
	}
	if err := s.Delete(ctx, keys[0].ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := s.Delete(ctx, keys[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Delete again = %v, want ErrNotFound", err)
	}
	if err := s.SetActive(ctx, keys[0].ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetActive on a deleted key = %v, want ErrNotFound", err)
	}
}
