package handler

import (
	"bytes"
	"html/template"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// consentScreen is what one server-rendered approval screen says. The OAuth authorize flow and
// the browser-extension connect share it so the screens cannot drift apart. html/template
// escapes every field.
type consentScreen struct {
	Title       string // e.g. "ChatGPT wants to access your freehire account"
	SignedIn    string // the account's email; empty omits the line
	Allows      []string
	Denies      []string
	Destination string // where approving sends the credential; empty omits the line
	Caution     string // the line a person must read before allowing
	Action      string // the POST target
	Hidden      []hiddenField
	Origin      string // the web app, for the privacy and terms links
}

type hiddenField struct{ Name, Value string }

// decisionSwitch is the consent form's third answer: "this is not my account".
const decisionSwitch = "switch"

// switchAccount ends the session and sends the person to sign in again, back to
// the same request. Origin-gated like /auth/logout: the consent routes are not, and
// a cross-site form post must not be able to sign someone out.
func (h *authHandlers) switchAccount(c *fiber.Ctx, signInURL string) error {
	if err := h.checkSameOrigin(c); err != nil {
		return err
	}
	if err := h.endSession(c); err != nil {
		return err
	}
	return c.Redirect(signInURL, fiber.StatusFound)
}

// noticeScreen is the same card without a decision: a dead end that tells the
// visitor what to do instead.
type noticeScreen struct {
	Title, Message string
	LinkURL        string
	LinkLabel      string
}

// bearerAllows and bearerDenies describe what a Bearer credential reaches. Both
// carriers these screens mint — an OAuth grant (a full-scope key) and the
// extension's session JWT — pass RequireAuthOrKey and fail the cookie-only gate
// (handler.go's cookieAuth), so one honest list serves both.
var (
	bearerAllows = []string{
		"Search jobs and read your profile, CV and tracked applications.",
		"Read the mail in your AI Job Copilot inbox.",
		"Make changes as you: save and track jobs, edit your profile and CV.",
		"Use your plan's daily AI allowances, such as the assistant.",
	}
	bearerDenies = []string{
		"No access to your password, API keys, connected apps, billing, or deleting your account.",
	}
)

// consentCSS carries the design system's light and dark tokens by value
// (design-system/dist/tokens-*.css): this page is served by the API, outside the
// SPA build that would otherwise hand them over.
const consentCSS = `
:root{--bg:oklch(.997 .003 130);--fg:oklch(.13 0 0);--card:oklch(1 0 0);--muted:oklch(.43 0 0);--border:oklch(.92 0 0);--brand:#5b6f00;--brand-fg:#fff;--tile:oklch(.96 0 0);color-scheme:light dark}
@media (prefers-color-scheme:dark){:root{--bg:oklch(.16 .006 110);--fg:oklch(.985 0 0);--card:oklch(.2 0 0);--muted:oklch(.72 0 0);--border:oklch(1 0 0/10%);--brand:oklch(.72 .095 121);--brand-fg:oklch(.16 .006 110);--tile:oklch(1 0 0/6%)}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:1.5rem;background:var(--bg);color:var(--fg);font:15px/1.5 ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif}
.card{width:100%;max-width:28rem;background:var(--card);border:1px solid var(--border);border-radius:.875rem;overflow:hidden}
.brand{display:flex;align-items:center;justify-content:center;gap:.5rem;padding:1rem;border-bottom:1px solid var(--border);font-weight:600;letter-spacing:-.01em}
.mark{width:1.375rem;height:1.375rem;fill:currentColor}
.body{padding:1.75rem 2rem 1.5rem}
.lock{width:2.75rem;height:2.75rem;margin:0 auto 1rem;display:flex;align-items:center;justify-content:center;border-radius:.625rem;background:var(--tile)}
h1{margin:0;text-align:center;font-size:1.375rem;line-height:1.3;letter-spacing:-.02em}
.who,.msg{margin:.375rem 0 0;text-align:center;color:var(--muted);font-size:.875rem}
.msg{margin-top:.75rem;font-size:.9375rem}
.section{margin:1.5rem 0 0;padding:1.25rem 0;border-top:1px solid var(--border);border-bottom:1px solid var(--border)}
.label{margin:0 0 .75rem;font-size:.75rem;font-weight:600;letter-spacing:.06em;text-transform:uppercase;color:var(--muted)}
ul{list-style:none;margin:0;padding:0;display:grid;gap:.625rem}
li{display:flex;gap:.625rem;align-items:flex-start}
li svg{flex:none;width:1.125rem;height:1.125rem;margin-top:.15rem}
.ok{stroke:var(--brand)}
.no{stroke:var(--muted)}
.caution{margin:1rem 0 0;color:var(--muted);font-size:.875rem}
.caution strong{color:var(--fg)}
form,.actions{display:grid;grid-template-columns:1fr 1fr;gap:.75rem;margin:1.5rem 0 0}
.actions{grid-template-columns:1fr}
button,.btn{font:inherit;font-weight:500;height:2.75rem;border-radius:.625rem;cursor:pointer;border:1px solid var(--border);background:transparent;color:var(--fg);display:flex;align-items:center;justify-content:center;text-decoration:none}
button:hover,.btn:hover{background:var(--tile)}
.primary{background:var(--brand);border-color:var(--brand);color:var(--brand-fg)}
.primary:hover{background:var(--brand);filter:brightness(1.08)}
button:focus-visible,.btn:focus-visible{outline:2px solid var(--brand);outline-offset:2px}
button.link{display:inline;height:auto;border:0;padding:0;font-size:inherit;font-weight:inherit;color:var(--fg);text-decoration:underline}
button.link:hover{background:none}
.foot{margin:1.25rem 0 0;text-align:center;color:var(--muted);font-size:.8125rem}
.foot a{color:inherit}
`

// The mark is web/static/favicon.svg, inlined so the page needs no second request
// and its colour follows the page's own theme.
const consentLayout = `{{define "page"}}<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>{{.Title}}</title><link rel="icon" href="/favicon.svg"><style>` + consentCSS + `</style></head>
<body>
<main class="card">
  <div class="brand"><svg class="mark" viewBox="0 0 512 512" aria-hidden="true"><path fill-rule="evenodd" clip-rule="evenodd" d="M256 0a256 256 0 1 0 0 512a256 256 0 1 0 0-512ZM201.1 92.8L242.9 92.8L304.7 288.1L260.3 288.1L248.8 251.1L195.1 251.1L183.3 288.1L139.3 288.1ZM221.8 160.8L205.9 217.1L238.1 217.1ZM331.3 92.8L372.7 92.8L372.7 288.1L331.3 288.1ZM96.2 360.8Q96.2 370.5 91.7 375.7Q87.2 380.8 78.7 380.8Q74.9 380.8 71.7 379.5V369.3Q74.5 371.4 77.9 371.4Q85.4 371.4 85.4 360.4V331.7H96.2ZM122.2 380.8Q113.6 380.8 108.7 376.0Q103.7 371.2 103.7 362.9Q103.7 354.3 108.8 349.5Q114.0 344.7 122.7 344.7Q131.3 344.7 136.2 349.5Q141.0 354.3 141.0 362.3Q141.0 370.9 136.0 375.9Q131.0 380.8 122.2 380.8ZM122.5 352.8Q118.7 352.8 116.6 355.4Q114.5 358.0 114.5 362.8Q114.5 372.7 122.5 372.7Q130.2 372.7 130.2 362.5Q130.2 352.8 122.5 352.8ZM158.7 376.0H158.6V380.0H148.0V328.9H158.6V350.7H158.7Q162.7 344.7 170.0 344.7Q176.6 344.7 180.2 349.2Q183.8 353.8 183.8 361.8Q183.8 370.4 179.6 375.6Q175.4 380.8 168.4 380.8Q162.0 380.8 158.7 376.0ZM158.4 361.4V365.0Q158.4 368.3 160.4 370.5Q162.3 372.7 165.3 372.7Q168.9 372.7 170.9 369.9Q172.9 367.1 172.9 361.9Q172.9 357.6 171.1 355.2Q169.2 352.8 165.8 352.8Q162.6 352.8 160.5 355.2Q158.4 357.6 158.4 361.4ZM245.5 378.3Q240.2 380.8 231.6 380.8Q220.5 380.8 214.2 374.3Q207.8 367.8 207.8 356.9Q207.8 345.3 214.9 338.1Q222.1 330.9 233.5 330.9Q240.6 330.9 245.5 332.7V343.1Q240.6 340.2 234.4 340.2Q227.6 340.2 223.4 344.5Q219.2 348.8 219.2 356.1Q219.2 363.1 223.2 367.3Q227.1 371.4 233.8 371.4Q240.2 371.4 245.5 368.3ZM269.3 380.8Q260.6 380.8 255.7 376.0Q250.8 371.2 250.8 362.9Q250.8 354.3 255.9 349.5Q261.0 344.7 269.7 344.7Q278.3 344.7 283.2 349.5Q288.1 354.3 288.1 362.3Q288.1 370.9 283.1 375.9Q278.0 380.8 269.3 380.8ZM269.5 352.8Q265.8 352.8 263.7 355.4Q261.6 358.0 261.6 362.8Q261.6 372.7 269.6 372.7Q277.3 372.7 277.3 362.5Q277.3 352.8 269.5 352.8ZM305.8 376.0H305.7V395.9H295.0V345.5H305.7V350.7H305.8Q309.7 344.7 316.9 344.7Q323.6 344.7 327.2 349.3Q330.9 353.9 330.9 361.8Q330.9 370.4 326.6 375.6Q322.4 380.8 315.3 380.8Q309.1 380.8 305.8 376.0ZM305.5 361.8V364.6Q305.5 368.2 307.4 370.4Q309.3 372.7 312.3 372.7Q316.0 372.7 318.0 369.9Q320.0 367.1 320.0 361.9Q320.0 352.8 312.9 352.8Q309.6 352.8 307.6 355.3Q305.5 357.8 305.5 361.8ZM343.2 340.0Q340.5 340.0 338.8 338.4Q337.1 336.8 337.1 334.5Q337.1 332.1 338.8 330.6Q340.5 329.1 343.2 329.1Q345.9 329.1 347.6 330.6Q349.3 332.1 349.3 334.5Q349.3 336.9 347.6 338.5Q345.9 340.0 343.2 340.0ZM348.4 380.0H337.8V345.5H348.4ZM368.1 380.0H357.4V328.9H368.1ZM393.5 380.8Q384.8 380.8 379.9 376.0Q375.0 371.2 375.0 362.9Q375.0 354.3 380.1 349.5Q385.2 344.7 393.9 344.7Q402.5 344.7 407.4 349.5Q412.3 354.3 412.3 362.3Q412.3 370.9 407.3 375.9Q402.2 380.8 393.5 380.8ZM393.7 352.8Q390.0 352.8 387.9 355.4Q385.8 358.0 385.8 362.8Q385.8 372.7 393.8 372.7Q401.4 372.7 401.4 362.5Q401.4 352.8 393.7 352.8ZM440.1 379.6Q437.7 380.8 432.9 380.8Q421.7 380.8 421.7 369.2V353.4H416.1V345.5H421.7V338.1L432.3 335.0V345.5H440.1V353.4H432.3V367.3Q432.3 372.7 436.6 372.7Q438.3 372.7 440.1 371.7Z"/></svg><span>AI Job Copilot</span></div>
  <div class="body">
    <div class="lock"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/><circle cx="12" cy="16" r="1"/></svg></div>
    <h1>{{.Title}}</h1>
{{template "content" .}}
  </div>
</main>
</body>
</html>{{end}}`

const consentContent = `{{define "content"}}{{if .SignedIn}}    <p class="who">Signed in as {{.SignedIn}} · <button type="submit" form="consent" name="decision" value="switch" class="link">Not you? Switch account</button></p>
{{end}}    <div class="section">
      <p class="label">This allows</p>
      <ul>
{{range .Allows}}        <li><svg class="ok" viewBox="0 0 24 24" fill="none" stroke-width="2.25" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg><span>{{.}}</span></li>
{{end}}{{range .Denies}}        <li><svg class="no" viewBox="0 0 24 24" fill="none" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6z"/><path d="m9.5 9.5 5 5M14.5 9.5l-5 5"/></svg><span>{{.}}</span></li>
{{end}}      </ul>
      <p class="caution">{{if .Destination}}Access will be sent to <strong>{{.Destination}}</strong>. {{end}}{{.Caution}}</p>
    </div>
    <form id="consent" method="post" action="{{.Action}}">
{{range .Hidden}}      <input type="hidden" name="{{.Name}}" value="{{.Value}}">
{{end}}      <button type="submit" name="decision" value="deny">Cancel</button>
      <button type="submit" name="decision" value="allow" class="primary">Connect</button>
    </form>
    <p class="foot">You can disconnect at any time. See the AI Job Copilot <a href="{{.Origin}}/privacy">privacy policy</a> and <a href="{{.Origin}}/terms">terms</a>.</p>
{{end}}`

const noticeContent = `{{define "content"}}    <p class="msg">{{.Message}}</p>
    <div class="actions"><a class="btn primary" href="{{.LinkURL}}">{{.LinkLabel}}</a></div>
{{end}}`

var (
	consentTemplate = template.Must(template.Must(template.New("consent").Parse(consentLayout)).Parse(consentContent))
	noticeTemplate  = template.Must(template.Must(template.New("notice").Parse(consentLayout)).Parse(noticeContent))
)

// renderConsentScreen returns the approval page. Either POST handler treats any
// decision but "allow" as a refusal, so Cancel posts the same "deny" for both.
func renderConsentScreen(s consentScreen) (string, error) {
	s.Origin = strings.TrimSuffix(s.Origin, "/")
	return executePage(consentTemplate, s)
}

func renderNoticeScreen(s noticeScreen) (string, error) {
	return executePage(noticeTemplate, s)
}

func executePage(t *template.Template, data any) (string, error) {
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, "page", data); err != nil {
		return "", err
	}
	return b.String(), nil
}
