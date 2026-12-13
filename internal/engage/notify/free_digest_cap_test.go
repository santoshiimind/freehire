package notify

import (
	"context"
	"errors"
	"testing"
)

func digestWith(n int) Digest {
	d := Digest{Total: n + 3}
	for i := 0; i < n; i++ {
		d.Jobs = append(d.Jobs, DigestJob{Title: "job"})
	}
	return d
}

func TestCapFreeDigest(t *testing.T) {
	paid := func(v bool, err error) func(context.Context, int64) (bool, error) {
		return func(context.Context, int64) (bool, error) { return v, err }
	}
	for _, tc := range []struct {
		name     string
		runner   *Runner
		jobs     int
		wantJobs int
	}{
		{"free account is capped", (&Runner{}).WithFreeDigestCap(5, paid(false, nil)), 9, 5},
		{"paid account is not", (&Runner{}).WithFreeDigestCap(5, paid(true, nil)), 9, 9},
		{"free under the cap is untouched", (&Runner{}).WithFreeDigestCap(5, paid(false, nil)), 3, 3},
		{"lookup error leaves it uncapped", (&Runner{}).WithFreeDigestCap(5, paid(false, errors.New("x"))), 9, 9},
		{"no cap configured", &Runner{}, 9, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := digestWith(tc.jobs)
			total := d.Total
			tc.runner.capFreeDigest(context.Background(), 1, &d)
			if len(d.Jobs) != tc.wantJobs {
				t.Errorf("jobs = %d, want %d", len(d.Jobs), tc.wantJobs)
			}
			if d.Total != total {
				t.Errorf("Total changed from %d to %d; the tail must still count every match", total, d.Total)
			}
		})
	}
}
