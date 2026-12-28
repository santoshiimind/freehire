package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/strelov1/freehire/internal/ai/llmkey"
	"github.com/strelov1/freehire/internal/ai/plan"
	"github.com/strelov1/freehire/internal/platform/llm"
)

type noOwnEndpoint struct{}

func (noOwnEndpoint) Endpoint(context.Context, int64) (llm.Endpoint, bool) {
	return llm.Endpoint{}, false
}

// Requiring people to bring a key applies to what they pay for, not to the calls every
// account gets: those still run for an account with no key.
func TestRequiredOwnKeyLeavesFreeCallsOpen(t *testing.T) {
	service, err := llm.New("https://service.example/v1", "sk-service", "service-model")
	if err != nil {
		t.Fatal(err)
	}
	b := llmBinding{client: service, keys: llmkey.NewResolver(nil, nil).WithOwnEndpoints(noOwnEndpoint{}, true)}

	free := plan.WithFreeAI(context.Background())
	if client, err := b.bind(free, 1); err != nil || client == nil {
		t.Errorf("free bind: client = %v, err = %v", client, err)
	}
	if _, err := b.caller(free, 1); err != nil {
		t.Errorf("free caller: %v", err)
	}

	paid := plan.WithPaidAI(context.Background())
	if _, err := b.bind(paid, 1); !errors.Is(err, llmkey.ErrOwnKeyRequired) {
		t.Errorf("paid bind: err = %v, want ErrOwnKeyRequired", err)
	}
	if _, err := b.caller(paid, 1); !errors.Is(err, llmkey.ErrOwnKeyRequired) {
		t.Errorf("paid caller: err = %v, want ErrOwnKeyRequired", err)
	}
}
