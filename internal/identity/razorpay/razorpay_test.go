package razorpay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func sign(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

func TestValidMAC(t *testing.T) {
	good := sign("s3cret", "order_1|pay_1")
	if !validMAC("s3cret", []byte("order_1|pay_1"), good) {
		t.Fatal("a correct signature was refused")
	}
	for name, sig := range map[string]string{
		"wrong secret": sign("other", "order_1|pay_1"),
		"wrong body":   sign("s3cret", "order_1|pay_2"),
		"empty":        "",
		"not hex":      "zz",
	} {
		if validMAC("s3cret", []byte("order_1|pay_1"), sig) {
			t.Errorf("%s: a bad signature was accepted", name)
		}
	}
}

func TestConfigDefaultsAndEnabled(t *testing.T) {
	t.Setenv("RAZORPAY_KEY_ID", "")
	t.Setenv("RAZORPAY_KEY_SECRET", "")
	c := ConfigFromEnv()
	if c.Enabled() || c.MonthlyPaise != 49900 || c.AnnualPaise != 399900 {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	t.Setenv("RAZORPAY_KEY_ID", "rzp_test_x")
	t.Setenv("RAZORPAY_KEY_SECRET", "y")
	if !ConfigFromEnv().Enabled() {
		t.Fatal("configured credentials should enable the service")
	}
}

func TestDisabledServiceRefuses(t *testing.T) {
	s := New(Config{}, nil, nil)
	if s.Public(t.Context()).Enabled {
		t.Fatal("unconfigured service must report disabled")
	}
	if _, err := s.CreateOrder(t.Context(), 1, IntervalMonth); err != ErrDisabled {
		t.Fatalf("got %v, want ErrDisabled", err)
	}
}
