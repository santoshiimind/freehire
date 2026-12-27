package handler

import (
	"context"
	"log"
	"time"

	"github.com/strelov1/freehire/internal/engage/emailnotify"
	"github.com/strelov1/freehire/internal/engage/emailprefs"
	"github.com/strelov1/freehire/internal/engage/onboarding"
	"github.com/strelov1/freehire/internal/identity/accounts"
	"github.com/strelov1/freehire/internal/platform/db"
)

// welcomeSendTimeout bounds one greeting sent off a request.
const welcomeSendTimeout = 30 * time.Second

// wireWelcome greets a new account the moment its address is proven, and reports whether it
// will. The letter asks for a reply, so without an inbox to answer it nothing is sent.
func wireWelcome(cfg Config, queries *db.Queries, accountsSvc *accounts.Service, sender *emailnotify.Client, links *emailprefs.Links) bool {
	if cfg.OnboardingReplyTo == "" || cfg.FrontendOrigin == "" {
		return false
	}
	mailer := onboarding.NewMailer(sender, cfg.NotifyEmailFrom, cfg.OnboardingReplyTo, cfg.FrontendOrigin, links)
	runner := onboarding.New(queries, mailer, onboarding.DefaultConfig())
	// Apart from the request, so a slow or failing relay never delays or fails a sign-in;
	// the hourly onboarding worker picks up whatever this does not send.
	accountsSvc.WithVerifiedHook(func(userID int64) { go sendWelcome(runner, userID) })
	return true
}

// sendWelcome sends one greeting on a goroutine of its own.
func sendWelcome(runner *onboarding.Runner, userID int64) {
	// Outside the router's recover middleware: a panic here would end the server.
	defer func() {
		if p := recover(); p != nil {
			log.Printf("onboarding: welcome for user %d panicked: %v", userID, p)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), welcomeSendTimeout)
	defer cancel()
	if err := runner.Welcome(ctx, userID); err != nil {
		log.Printf("onboarding: welcome for user %d: %v", userID, err)
	}
}
