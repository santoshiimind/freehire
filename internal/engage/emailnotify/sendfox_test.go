package emailnotify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/strelov1/freehire/internal/engage/emailprefs"
)

func sendFoxAnswering(t *testing.T, status int, body string, got *sendFoxEmail) *sendFoxRelay {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key" || r.Header.Get("Idempotency-Key") == "" {
			t.Errorf("headers: %v", r.Header)
		}
		if got != nil {
			raw, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(raw, got); err != nil {
				t.Errorf("body: %v", err)
			}
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return &sendFoxRelay{key: "key", url: srv.URL, client: srv.Client()}
}

func TestClient_SendGoesThroughSendFox(t *testing.T) {
	var got sendFoxEmail
	f := &fakeSES{}
	c := &Client{ses: f, sendFox: sendFoxAnswering(t, http.StatusAccepted, `{"status":"queued"}`, &got)}
	err := c.Send(context.Background(), Message{
		From: "n@example.com", To: "b@example.com", ReplyTo: "c@example.com", Subject: "s",
		HTML: `<a href="https://example.com/u">u</a>`, Text: "t" + emailprefs.TextFooter("https://example.com/u"),
		Group: emailprefs.GroupAlerts, UnsubscribeURL: "https://example.com/u", NotificationKind: "inbox-digest",
		Attachments: []Attachment{{Filename: "a.txt", ContentType: "text/plain", Content: []byte("hi")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.ReplyTo != "c@example.com" || got.Headers["List-Unsubscribe"] != "<https://example.com/u>" {
		t.Errorf("payload: %+v", got)
	}
	if _, ok := got.Headers["Auto-Submitted"]; ok {
		t.Error("sent a header SendFox does not accept")
	}
	if len(got.Attachments) != 1 || string(got.Attachments[0].Content) != "hi" {
		t.Errorf("attachments: %+v", got.Attachments)
	}
	if f.in != nil {
		t.Error("SES was called with SendFox set")
	}
}

func TestSendFox_OnlyARefusalOfThisLetterIsNotAPause(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		paused bool
	}{
		{http.StatusUnprocessableEntity, `{"name":"validation_error"}`, false},
		{http.StatusForbidden, `{"name":"recipient_suppressed"}`, false},
		{http.StatusForbidden, `{"name":"feature_not_available"}`, true},
		{http.StatusForbidden, `{"name":"domain_not_verified"}`, true},
		{http.StatusForbidden, `{"name":"account_paused"}`, true},
		{http.StatusUnauthorized, `{"name":"invalid_api_key"}`, true},
		{http.StatusTooManyRequests, `{"name":"rate_limit_exceeded"}`, true},
		{http.StatusTooManyRequests, `{"name":"monthly_quota_exceeded"}`, true},
		{http.StatusInternalServerError, ``, true},
	} {
		err := sendFoxAnswering(t, tc.status, tc.body, nil).send(context.Background(), Message{To: "b@example.com"})
		if err == nil || errors.Is(err, ErrSendingPaused) != tc.paused {
			t.Errorf("%d %s: paused = %v, got %v", tc.status, tc.body, tc.paused, err)
		}
	}
}
