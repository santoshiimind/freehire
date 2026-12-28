package sitekey

import (
	"context"
	"errors"
	"testing"

	"github.com/strelov1/freehire/internal/ai/byok"
)

func TestNilStore(t *testing.T) {
	ctx := context.Background()
	s := New(nil, nil)
	if _, ok := s.Endpoint(ctx, 1); ok {
		t.Error("a nil store had an endpoint")
	}
	keys, listErr := s.List(ctx)
	spend, spendErr := s.Spend(ctx, 30)
	if listErr != nil || spendErr != nil || len(keys)+len(spend) != 0 {
		t.Errorf("reads = %v %v %v %v", keys, listErr, spend, spendErr)
	}
	for _, err := range []error{s.Add(ctx, Input{}), s.SetActive(ctx, 1, true), s.Delete(ctx, 1)} {
		if !errors.Is(err, ErrUnavailable) {
			t.Errorf("write on a nil store = %v, want ErrUnavailable", err)
		}
	}
}

func TestAddRefusesWhatWasTypedWrong(t *testing.T) {
	ok := Input{Name: "n", BaseURL: "https://one.example/v1", Model: "m", APIKey: "sk-12345678"}
	for _, breakIt := range []func(*Input){
		func(in *Input) { in.Name = " " },
		func(in *Input) { in.Model = "a b" },
		func(in *Input) { in.APIKey = "short" },
		func(in *Input) { in.InputPrice = -1 },
		func(in *Input) { in.BaseURL = "http://plain.example" },
	} {
		in := ok
		breakIt(&in)
		s := &Store{check: verify}
		if err := s.Add(context.Background(), in); !errors.Is(err, byok.ErrInvalid) {
			t.Errorf("Add(%q, %q) = %v, want ErrInvalid", in.Name, in.BaseURL, err)
		}
	}
}
