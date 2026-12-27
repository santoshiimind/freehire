package handler

import (
	"context"
	"log"
	"time"

	"github.com/strelov1/freehire/internal/engage/onboarding"
)

// welcomeSendTimeout bounds one greeting sent off a request.
const welcomeSendTimeout = 30 * time.Second

// welcomeOnVerify sends the welcome letter as soon as an address is proven. It runs apart
// from the request, so a slow or failing relay never delays or fails a sign-in; the hourly
// onboarding worker picks up whatever this does not send.
func welcomeOnVerify(runner *onboarding.Runner) func(userID int64) {
	return func(userID int64) {
		go func() {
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
		}()
	}
}
