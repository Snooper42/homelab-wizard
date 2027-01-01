// Package people is the household: who has been added (their sign-in is
// a Pocket ID account), and the welcome page each gets with their apps,
// the phone apps to install, and their first sign-in link.
package people

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Person is one member of the household.
type Person struct {
	Username string    `json:"username"`
	Name     string    `json:"name"`
	Email    string    `json:"email,omitempty"`
	PocketID string    `json:"pocketId"` // their id in Pocket ID
	Added    time.Time `json:"added"`
	// Removed is when their sign-in was turned off; zero while they are in.
	Removed time.Time `json:"removed"`
	// Apps are the apps they use, by id; none means every household app.
	Apps []string `json:"apps,omitempty"`
	// Shares are what of the household's money their phone shows them, to
	// look at: bills, subscriptions, budgets (homelab person share).
	Shares []string `json:"shares,omitempty"`
	// LockFinances: their own Finances are locked from the start, so the
	// computer never keeps them where whoever runs it could read them.
	LockFinances bool `json:"lockFinances,omitempty"`
	// Until is when a guest's access ends by itself; zero: it doesn't.
	Until time.Time `json:"until,omitzero"`
	// Accounts are the apps with a password of their own where the homelab
	// made their account, by id: what ending their access turns off, never
	// an account that was there before. Nil: added before this was kept.
	Accounts []string `json:"accounts"`
}

// Uses reports whether the person uses an app.
func (p Person) Uses(id string) bool {
	if len(p.Apps) == 0 {
		return true
	}
	for _, a := range p.Apps {
		if a == id {
			return true
		}
	}
	return false
}

// Active reports whether the person is let in: not removed, and not past
// their last day, even while turning their sign-in off is still to come.
func (p Person) Active() bool { return !p.Gone() && !p.Ended(time.Now()) }

// Gone reports whether their sign-in has been turned off.
func (p Person) Gone() bool { return !p.Removed.IsZero() }

// Ended reports whether a guest's access has run out by now.
func (p Person) Ended(now time.Time) bool { return !p.Until.IsZero() && !now.Before(p.Until) }

// Overdue are those whose access has run out, and whose sign-in is still to
// be turned off.
func Overdue(list []Person, now time.Time) (out []Person) {
	for _, p := range list {
		if !p.Gone() && p.Ended(now) {
			out = append(out, p)
		}
	}
	return out
}

// MemberRoot is a member's own homelab-like folder, where their Finances
// are kept as the household's are under the homelab folder:
// data/members/<username>/data/finance.json, its ledger and receipts, or
// once private, finance.sealed. username must be Valid.
func MemberRoot(root, username string) string {
	return filepath.Join(root, "data", "members", username)
}

// Path is the household list in the homelab folder.
func Path(root string) string { return filepath.Join(root, "data", "people.json") }

// WelcomePath is a person's welcome page.
func WelcomePath(root, username string) string {
	return filepath.Join(root, "data", "people", username+".html")
}

// SheetPath is a person's sheet for the fridge, beside their welcome page.
func SheetPath(root, username string) string {
	return filepath.Join(root, "data", "people", username+"-sheet.html")
}

// Load reads the household; none yet is an empty list.
func Load(path string) ([]Person, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Person
	return out, json.Unmarshal(data, &out)
}

// Save writes the household, sorted by name, whole (a new file renamed
// in, so the app reading it meanwhile never meets half of it).
func Save(path string, list []Person) error {
	sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(list, "", "  ")
	return lockedfile.Write(path, append(data, '\n'), 0o600)
}

// Find is the person with this username or name (case aside).
func Find(list []Person, who string) (int, bool) {
	for i, p := range list {
		if strings.EqualFold(p.Username, who) || strings.EqualFold(p.Name, who) {
			return i, true
		}
	}
	return -1, false
}

var notUsername = regexp.MustCompile(`[^a-z0-9._-]+`)

// usernameShape is a username as Username makes them: letters, digits,
// dots, dashes and underscores, starting and ending with a letter or a
// digit, at most 64.
var usernameShape = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$`)

// Valid reports whether a username is one Username could have made, so a
// typed one can't name a folder outside a member's own (N53): no slash,
// no "..", nothing hidden.
func Valid(username string) bool {
	return usernameShape.MatchString(username) && !strings.Contains(username, "..")
}

// plain turns common accented letters into their plain ones, for usernames.
var plain = strings.NewReplacer("à", "a", "á", "a", "â", "a", "ä", "a", "å", "a", "ã", "a", "æ", "ae", "ç", "c", "è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ñ", "n", "ò", "o", "ó", "o", "ô", "o", "ö", "o", "ø", "o", "õ", "o", "ß", "ss", "ù", "u", "ú", "u", "û", "u", "ü", "u", "ý", "y", "ÿ", "y")

// Username turns a name into a username: "Anna Smith" is "anna".
func Username(name string) string {
	first := strings.Fields(plain.Replace(strings.ToLower(name)))
	if len(first) == 0 {
		return ""
	}
	return strings.Trim(notUsername.ReplaceAllString(first[0], ""), "._-")
}

// Split is a name's first name and the rest.
func Split(name string) (first, last string) {
	f := strings.Fields(name)
	if len(f) == 0 {
		return "", ""
	}
	return f[0], strings.Join(f[1:], " ")
}

// App is one app on a welcome page.
type App struct {
	Name, Address, What, Phone string
}

// Account is a person's login in an app with a password of its own
// (Jellyfin, Navidrome), on their welcome page.
type Account struct {
	App     string // "Jellyfin"
	For     string // what it is for, and its phone and TV apps
	Address string
	// Username and Password sign in; Password is "" when the page was made
	// again without a new one (it is never kept anywhere else).
	Username, Password string
	// Steps say what to type in an app that asks for each part, such as
	// Infuse: "Address jellyfin.example.com, port 443, HTTPS on".
	Steps string
	// Made is the app's id when the account was made just now.
	Made string
}

// Welcome is what a welcome page shows.
type Welcome struct {
	Person    Person
	Household string // e.g. "The Smith homelab"; empty for "Your homelab"
	SignIn    string // the one-time link to add a passkey
	Until     time.Time
	Issuer    string // Pocket ID's address
	Apps      []App
	// Accounts are their logins in the apps with a password of their own.
	Accounts []Account
	// Tailnet: the apps are on the tailnet (Home mode), so the person's
	// devices need Tailscale first.
	Tailnet bool
	// StartPage is their own tab on the household's Homepage, if it runs.
	StartPage string
	// Sheet is the file name of their sheet for the fridge, beside the
	// page; empty for none.
	Sheet string
}

var page = template.Must(template.New("welcome").Funcs(template.FuncMap{
	"date":  func(t time.Time) string { return t.Local().Format("Monday 2 January") },
	"first": func(name string) string { f, _ := Split(name); return f },
	"qr":    qrURL,
}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Welcome, {{first .Person.Name}}</title>
<style>
  :root { color-scheme: light dark; --muted: #667085; --line: #d0d5dd; --accent: #2563eb; }
  body { font: 16px/1.55 -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, sans-serif; max-width: 720px; margin: 0 auto; padding: 32px 20px 48px; }
  h1 { font-size: 30px; margin: 0 0 4px; }
  .lead { color: var(--muted); margin: 0 0 28px; }
  h2 { font-size: 15px; text-transform: uppercase; letter-spacing: .06em; color: var(--muted); margin: 32px 0 10px; }
  ol.steps { padding-left: 22px; } ol.steps li { margin: 8px 0; }
  .link { display: inline-block; margin-top: 6px; padding: 10px 16px; border-radius: 10px; background: var(--accent); color: #fff; text-decoration: none; font-weight: 600; word-break: break-all; }
  table { width: 100%; border-collapse: collapse; }
  td { padding: 10px 8px; border-top: 1px solid var(--line); vertical-align: top; }
  td small, li small { display: block; color: var(--muted); }
  a { color: var(--accent); }
  code { font: 15px ui-monospace, SFMono-Regular, Menlo, monospace; white-space: nowrap; }
  @media (max-width: 480px) { td { display: block; } td + td { border-top: 0; padding-top: 0; } }
  .signinqr { display: block; margin: 10px 0 4px; padding: 8px; background: #fff; border-radius: 10px; }
  @media print { .link { color: #000; background: none; border: 1px solid #000; } }
</style>
</head>
<body>
<h1>Welcome, {{first .Person.Name}}</h1>
<p class="lead">{{if .Household}}{{.Household}}{{else}}Your homelab{{end}}: photos, passwords, films, and more, kept at home.</p>

<h2>First, once</h2>
<ol class="steps">
{{- if .Tailnet}}
  <li>Install <strong>Tailscale</strong> on your phone and computer, and sign in with the account you were invited to. The addresses below open only with it on.</li>
{{- end}}
  <li>Open this link on your phone and add a <strong>passkey</strong> (Face ID or Touch ID). It is your sign-in for the apps below{{if .Accounts}}, except the few with a password of their own (at the end of this page){{else}}; there is no password to remember{{end}}.{{if .SignIn}}<br><a class="link" href="{{.SignIn}}">{{.SignIn}}</a><img class="signinqr" src="{{qr .SignIn}}" width="168" height="168" alt="A code for your phone's camera that opens this link"><small>Or, with this page open on the computer, scan the code with your phone's camera. It works once, until {{date .Until}}. After that, sign in at {{.Issuer}} with your passkey.</small>{{end}}</li>
  <li>In each app, choose <strong>Sign in with Pocket ID</strong> where it is offered.</li>
</ol>
{{- if .Sheet}}
<p class="lead">To print for the fridge: <a href="{{.Sheet}}">your apps on one page</a>, each with a code for the phone's camera, and no passwords or sign-in link.</p>
{{- end}}

<h2>Your apps</h2>
{{- if .StartPage}}
<p>All of them on one page, to keep as a bookmark or on the Home Screen: <a href="{{.StartPage}}">{{.StartPage}}</a></p>
{{- end}}
<table>
{{- range .Apps}}
  <tr><td><strong>{{.Name}}</strong><small>{{.What}}</small></td><td><a href="{{.Address}}">{{.Address}}</a>{{if .Phone}}<small>Phone app: {{.Phone}}</small>{{end}}</td></tr>
{{- end}}
</table>
{{- if .Accounts}}

<h2>Apps with a password of their own</h2>
<p>These sign in with a username and password, not your passkey, so their phone and TV apps can too. Save them in your password manager under the address shown.</p>
<table>
{{- range .Accounts}}
  <tr><td><strong>{{.App}}</strong><small>{{.For}}</small></td><td><a href="{{.Address}}">{{.Address}}</a><br>Username <code>{{.Username}}</code><br>{{if .Password}}Password <code>{{.Password}}</code>{{else}}Password: the one you were given (it is shown only once)<small>Lost it? Ask for a new one (Settings › People › Reset password).</small>{{end}}{{if .Steps}}<small>{{.Steps}}</small>{{end}}</td></tr>
{{- end}}
</table>
{{- end}}
</body>
</html>
`))

// qrPrefix is how every code from companion.QRDataURL begins: an image,
// with nothing of the text it encodes in the clear.
const qrPrefix = "data:image/svg+xml;base64,"

// sheet is the page for the fridge: each app's name, address, phone app,
// and a code the phone's camera opens. It never holds the sign-in link or
// a password, so it can hang where guests see it.
// qrURL is text as a QR code, a data: URL for an img, or "" when it can't be drawn.
func qrURL(text string) template.URL {
	u, err := companion.QRDataURL(text)
	if err != nil || !strings.HasPrefix(u, qrPrefix) {
		return ""
	}
	// #nosec G203 -- QRDataURL's own SVG as base64 after a fixed data: prefix (checked above); the text is only drawn as the code
	return template.URL(u)
}

var sheet = template.Must(template.New("sheet").Funcs(template.FuncMap{
	"first": func(name string) string { f, _ := Split(name); return f },
	"qr":    qrURL,
}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{first .Person.Name}}'s apps</title>
<style>
  :root { color-scheme: light; }
  body { font: 14px/1.4 -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, sans-serif; color: #111; background: #fff; max-width: 760px; margin: 0 auto; padding: 24px 16px; }
  h1 { font-size: 24px; margin: 0 0 2px; }
  .lead { color: #444; margin: 0 0 16px; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 10px; }
  li { display: flex; gap: 10px; align-items: center; border: 1px solid #bbb; border-radius: 8px; padding: 8px; break-inside: avoid; }
  li img { width: 84px; height: 84px; flex: none; }
  strong { display: block; font-size: 15px; }
  .addr { word-break: break-all; font-size: 12px; }
  small { display: block; color: #444; }
  @page { margin: 12mm; }
  @media print { body { padding: 0; max-width: none; } li img { width: 26mm; height: 26mm; } }
</style>
</head>
<body>
<h1>{{first .Person.Name}}'s apps</h1>
<p class="lead">{{if .Household}}{{.Household}}{{else}}Your homelab{{end}}. Point the phone's camera at a code to open the app.{{if .Tailnet}} Tailscale must be on.{{end}} Sign in with your passkey.</p>
<ul>
{{- if .StartPage}}
  <li><img src="{{qr .StartPage}}" alt=""><div><strong>All your apps</strong><span class="addr">{{.StartPage}}</span><small>One page to keep on the Home Screen</small></div></li>
{{- end}}
{{- range .Apps}}
  <li><img src="{{qr .Address}}" alt=""><div><strong>{{.Name}}</strong><span class="addr">{{.Address}}</span>{{if .Phone}}<small>Phone app: {{.Phone}}</small>{{end}}</div></li>
{{- end}}
</ul>
</body>
</html>
`))

// RenderSheet writes a person's sheet for the fridge: their apps, without
// the sign-in link or any password, whatever wel holds.
func RenderSheet(w io.Writer, wel Welcome) error {
	if err := sheet.Execute(w, wel); err != nil {
		return fmt.Errorf("the sheet for the fridge: %w", err)
	}
	return nil
}

// Render writes a welcome page.
func Render(w io.Writer, wel Welcome) error {
	if err := page.Execute(w, wel); err != nil {
		return fmt.Errorf("the welcome page: %w", err)
	}
	return nil
}
