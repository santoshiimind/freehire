package emailnotify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const sendFoxURL = "https://api.sendfox.com/transactional/emails"

// sendFoxSpacing keeps one process under SendFox's limits of 5 requests a second and 300
// a minute for a key.
const sendFoxSpacing = 250 * time.Millisecond

// sendFoxRelay sends through SendFox's HTTPS API, which offers no SMTP.
type sendFoxRelay struct {
	key, url string
	client   *http.Client
	spacing  time.Duration
}

func newSendFoxRelay(apiKey string) *sendFoxRelay {
	return &sendFoxRelay{key: apiKey, url: sendFoxURL,
		client: &http.Client{Timeout: smtpSendTimeout}, spacing: sendFoxSpacing}
}

type sendFoxEmail struct {
	From        string              `json:"from"`
	To          []string            `json:"to"`
	ReplyTo     string              `json:"reply_to,omitempty"`
	Subject     string              `json:"subject"`
	HTML        string              `json:"html,omitempty"`
	Text        string              `json:"text,omitempty"`
	Headers     map[string]string   `json:"headers,omitempty"`
	Attachments []sendFoxAttachment `json:"attachments,omitempty"`
}

type sendFoxAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
	// Content is marshalled as base64, which is what the API takes.
	Content []byte `json:"content"`
}

func sendFoxPayload(m Message) sendFoxEmail {
	out := sendFoxEmail{From: m.From, To: []string{m.To}, ReplyTo: m.ReplyTo,
		Subject: m.Subject, HTML: m.HTML, Text: m.Text}
	for _, h := range m.headers() {
		// The API takes only List-*, threading and X-* headers, so Auto-Submitted is left out.
		if !strings.HasPrefix(*h.Name, "List-") && !strings.HasPrefix(*h.Name, "X-") {
			continue
		}
		if out.Headers == nil {
			out.Headers = map[string]string{}
		}
		out.Headers[*h.Name] = *h.Value
	}
	for _, a := range m.Attachments {
		out.Attachments = append(out.Attachments, sendFoxAttachment{
			Filename: a.Filename, ContentType: a.ContentType, Content: a.Content})
	}
	return out
}

// send posts one message. Only a refusal of this recipient or this message comes back as a
// plain error. Anything that would refuse the next one too (rate limit, used-up monthly
// quota, key or account or domain not allowed, SendFox unreachable) wraps ErrSendingPaused,
// so the caller stops without writing anyone off.
func (r *sendFoxRelay) send(ctx context.Context, m Message) error {
	body, err := json.Marshal(sendFoxPayload(m))
	if err != nil {
		return fmt.Errorf("emailnotify: sendfox: %w", err)
	}

	select {
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ErrSendingPaused, ctx.Err())
	case <-time.After(r.spacing):
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("emailnotify: sendfox: %w", err)
	}
	sum := sha256.Sum256(body)
	req.Header.Set("Authorization", "Bearer "+r.key)
	req.Header.Set("Content-Type", "application/json")
	// The same letter posted again within a day is not sent twice, so retrying one whose
	// answer was lost is safe.
	req.Header.Set("Idempotency-Key", hex.EncodeToString(sum[:]))

	res, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: sendfox: %w", ErrSendingPaused, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
	detail := strings.TrimSpace(string(raw))
	switch {
	case res.StatusCode == http.StatusBadRequest,
		res.StatusCode == http.StatusRequestEntityTooLarge,
		res.StatusCode == http.StatusUnprocessableEntity,
		res.StatusCode == http.StatusForbidden && strings.Contains(detail, "recipient_suppressed"):
		return fmt.Errorf("emailnotify: sendfox to %s: %d %s", m.To, res.StatusCode, detail)
	}
	return fmt.Errorf("%w: sendfox: %d %s", ErrSendingPaused, res.StatusCode, detail)
}
