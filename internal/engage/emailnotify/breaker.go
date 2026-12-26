package emailnotify

import (
	"errors"
	"fmt"
	"net/textproto"
	"strings"
	"sync/atomic"

	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

// ErrSendingPaused is what Send returns when the transport refuses the whole
// account rather than one message: SES paused the account, the SMTP relay is
// unreachable, the relay says its send rate limit is used up, or SendFox cannot
// take mail (rate limit, quota, key, account or domain, or unreachable). The SES
// and unreachable-relay cases are recognised only WithSendingBreaker; the others
// always are. No recipient was judged: a caller must neither count the attempt
// against the item nor close it out, and should stop its pass.
var ErrSendingPaused = errors.New("emailnotify: sending is paused for this account")

// breaker latches on the first account-level refusal. It is safe for concurrent use.
type breaker struct{ tripped atomic.Bool }

// accountRefused reports whether err says SES will not send for the account
// itself, as opposed to refusing one message or address.
func accountRefused(err error) bool {
	var paused *types.SendingPausedException
	var suspended *types.AccountSuspendedException
	if errors.As(err, &paused) || errors.As(err, &suspended) {
		return true
	}
	// A paused account answers MessageRejected "Sending paused for this account."
	// A bad address or an unverified identity is the same type with another
	// message and must not stop everybody else's mail.
	var rejected *types.MessageRejected
	if errors.As(err, &rejected) && rejected.Message != nil {
		return strings.Contains(strings.ToLower(*rejected.Message), "sending paused")
	}
	return false
}

// rateLimited reports whether err is an SMTP relay's temporary (4xx) reply saying
// the account has sent too much, such as Hostinger's
// "451 hostinger_out_ratelimit". Other 4xx replies are about one mailbox or one
// message and must not stop everybody else's mail.
func rateLimited(err error) bool {
	var reply *textproto.Error
	if !errors.As(err, &reply) || reply.Code < 400 || reply.Code > 499 {
		return false
	}
	msg := strings.ToLower(reply.Msg)
	return strings.Contains(msg, "ratelimit") || strings.Contains(msg, "rate limit")
}

// WithSendingBreaker returns the Client with a per-run circuit breaker: after the
// transport reports that the account cannot send, every later Send returns
// ErrSendingPaused without calling it. Only the cron workers enable it; the long-lived API server
// must not, because a latch there would outlive the outage it recorded.
func (c *Client) WithSendingBreaker() *Client {
	out := *c
	out.breaker = &breaker{}
	return &out
}

// SoftSkipIfPaused turns ErrSendingPaused into skip, the caller's own "channel not
// configured" sentinel, so an engine that soft-skips an unavailable channel leaves
// the item pending and counts no delivery attempt toward dead-lettering. Any other
// error passes through unchanged.
func SoftSkipIfPaused(err, skip error) error {
	if errors.Is(err, ErrSendingPaused) {
		return fmt.Errorf("%w: %w", skip, err)
	}
	return err
}
