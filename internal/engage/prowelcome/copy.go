package prowelcome

import (
	"html/template"

	"github.com/strelov1/freehire/internal/engage/mailtpl"
)

// body parses the letter's markup with the shell's sign-off appended, like
// internal/engage/onboarding's copy.go.
var body = template.Must(mailtpl.Partials().New("pro-welcome").Parse(`
{{template "p" "Hi — I'm Santosh, I built AI Job Copilot. Thank you for subscribing, and congratulations on being one of AI Job Copilot's earliest paying members!"}}
{{template "lead" (printf "You're now on %s, running through %s." .TierLabel .UntilLabel)}}
{{template "p" "Payment for the AI features is brand new, so some of it may still be rough around the edges. Feel free to ask about anything you run into — I read every message myself."}}
{{template "p" "Just reply to this email, or reach me on LinkedIn or Discord, whichever is easiest for you."}}
{{template "icon-button" (mailIconLink .DiscordURL "Join the Discord" .DiscordIcon)}}
` + "\n" + `{{template "signature" .}}`))

// text builds the plain-text alternative, spelling links out the way onboarding's own
// text bodies do.
func text(tierLabel, untilLabel string) string {
	return "Hi — I'm Santosh, I built AI Job Copilot. Thank you for subscribing, and congratulations on\n" +
		"being one of AI Job Copilot's earliest paying members!\n\n" +
		"You're now on " + tierLabel + ", running through " + untilLabel + ".\n\n" +
		"Payment for the AI features is brand new, so some of it may still be rough around\n" +
		"the edges. Feel free to ask about anything you run into — I read every message myself.\n\n" +
		"Just reply to this email, or reach me on LinkedIn or Discord, whichever is easiest\n" +
		"for you.\n\n" +
		"Join the Discord: " + mailtpl.DiscordURL + "\n\n" +
		"— Santosh Pandit, building AI Job Copilot\n" + mailtpl.LinkedInURL + "\n"
}
