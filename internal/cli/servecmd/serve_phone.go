package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/ghostfolio"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/kept"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/settings"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	"github.com/Snooper42/homelab-wizard/internal/storage"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// PhoneHost is what the phone's Setup code reads about this machine.
type PhoneHost struct {
	OS        string `json:"os"`
	Machine   string `json:"machine"`
	Runtime   string `json:"runtime"`
	Scheduler string `json:"scheduler"`
	Supported bool   `json:"supported"`
	RootOK    bool   `json:"rootOK"`
	RuntimeOK bool   `json:"runtimeOK"`
	Version   string `json:"version"`
}

// PhoneSettings is the Settings form a phone gets: the .env settings as
// the computer lists them (a secret only says whether it is set), and the
// keys a phone may not change.
type PhoneSettings struct {
	Settings     []settings.Setting `json:"settings"`
	ComputerOnly []string           `json:"computerOnly"`
}

// phoneConnects are the settings a phone reaches the homelab through: the
// companion itself, where it and the proxy listen, the domain and its key,
// the address the proxy reaches the companion at, the DNS the phone asks,
// and Tailscale. A phone could cut itself off, or every phone, with one of
// these, so they are changed on the computer, as every secret is.
var phoneConnects = map[string]bool{
	"PHONE_COMPANION": true, "COMPANION_BIND_IP": true, "LAN_BIND_IP": true, "BIND_IP": true, "HOST_GATEWAY": true,
	"HOMELAB_DOMAIN": true, "COMPANION_PROXY_KEY": true, "NPM_HTTP_PORT": true, "NPM_HTTPS_PORT": true,
	"ADGUARD_DNS_BIND_IP": true, "TAILSCALE_HOST": true, "TAILSCALE_ROUTES": true, "TAILSCALE_EXTRA_ARGS": true,
}

// PhoneEveryday are the settings a phone allowed to make changes may change
// (N52): how the computer behaves day to day (its clock, staying awake,
// quiet hours, alerts, when updates run and whether they put themselves
// back, Tidy Up's choices, a model or a language), never what an app is or
// where it reaches. Everything else is the computer's: the folders mounted
// into apps and whose files they are (MEDIA_ROOT=/, PUID=0), which Docker
// it talks to, an app's image or version, who may sign up (Vaultwarden's
// sign-ups), where the household signs in (SSO_HOST, POCKET_ID_URL) and
// the addresses and
// ports, and every secret. A list of what may change, not of what may not,
// so a setting added later is the computer's until it is put here.
var PhoneEveryday = map[string]bool{
	"TZ": true, "SHOW_LIBRARY": true, "SHOW_FINANCES": true, "KEEP_AWAKE": true, "BATTERY_SAVER": true,
	"DESKTOP_ALERTS": true, "READY_ALERTS": true, "QUIET_HOURS": true, "WATCHTOWER_SCHEDULE": true, "UPDATE_COPY_LIMIT": true,
	"AUTO_ROLLBACK": true, "AUTO_HEAL": true, "UPDATES_HELD": true, "OLLAMA_MODEL": true, "SPEEDTEST_SCHEDULE": true,
	"TIDY_UP": true, "TIDY_INBOX": true, "TIDY_INBOX_WHEN": true, "TIDY_SCRUB": true, "TIDY_TDARR_REST": true,
	"TIDY_ARR_REST": true, "TIDY_KEEP_LANGUAGES": true, "TIDY_VIDEO_CODEC": true, "TIDY_SHRINK_LOSSLESS": true,
	"TIDY_LYRICS": true, "TIDY_MUSIC_ENGINE": true,
	"PAPERLESS_OCR_LANGUAGE": true, "PROTONVPN_SERVER_COUNTRIES": true,
}

// PhoneMayChange reports whether a phone allowed to make changes may change
// a setting: an everyday one (PhoneEveryday), never a secret nor one it
// connects through.
func PhoneMayChange(s settings.Setting) bool {
	return PhoneEveryday[s.Key] && !s.Secret && !phoneConnects[s.Key] && !strings.HasPrefix(s.Key, "TAILSCALE_")
}

// listPhoneSettings is the Settings form as a phone gets it.
func listPhoneSettings(root string) (PhoneSettings, error) {
	list, err := settings.List(root)
	if err != nil {
		return PhoneSettings{}, err
	}
	out := PhoneSettings{Settings: list, ComputerOnly: []string{}}
	for _, s := range list {
		if !PhoneMayChange(s) {
			out.ComputerOnly = append(out.ComputerOnly, s.Key)
		}
	}
	return out, nil
}

// maxPhoneSetting is the longest value a phone may save for a setting: a
// path or an address, never a file's worth.
const maxPhoneSetting = 1024

// savePhoneSettings saves what a phone changed: only everyday settings
// .env.example knows, each checked before any is written, so a refused one
// saves none. The error names the key, never the value.
func savePhoneSettings(root string, values map[string]string) (PhoneSettings, error) {
	if len(values) == 0 {
		return PhoneSettings{}, errors.New("SaveSettings takes the settings to change")
	}
	list, err := settings.List(root)
	if err != nil {
		return PhoneSettings{}, err
	}
	known := map[string]settings.Setting{}
	for _, s := range list {
		known[s.Key] = s
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s, ok := known[k]
		switch {
		case !ok:
			return PhoneSettings{}, fmt.Errorf("%s is not a homelab setting", k)
		case !PhoneMayChange(s):
			return PhoneSettings{}, fmt.Errorf("%s is changed on the computer, not from a phone", k)
		case len(values[k]) > maxPhoneSetting:
			return PhoneSettings{}, fmt.Errorf("%s is longer than a setting can be", k)
		}
	}
	if err := settings.Save(root, values); err != nil {
		return PhoneSettings{}, err
	}
	return listPhoneSettings(root)
}

// watchdogHas reports whether check is one the watchdog has now: failing,
// failed once and checked again on its next run, or snoozed already (to
// wake it). A phone snoozes only these, so one allowed changes can't fill
// the snoozes with names the watchdog never gave (N42).
func watchdogHas(root, check string) bool {
	st := health.LoadState(health.StatePath(root))
	if _, ok := st.Failing[check]; ok {
		return true
	}
	if _, ok := st.Pending[check]; ok {
		return true
	}
	_, ok := notify.LoadSnoozes(root)[check]
	return ok
}

// PhonePhone is a paired phone as Settings › Phones on the owner's phone
// shows it (the owner's yes, Nov 19): who it is and what it may do now,
// never its token or tunnel key. CanChange and Finances are what it may do
// today (a For a day that has ended counts as ended).
type PhonePhone struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	CanChange  bool      `json:"canChange"`
	Finances   string    `json:"finances,omitempty"`
	Kiosk      bool      `json:"kiosk,omitempty"`
	PersonName string    `json:"personName,omitempty"`
	Paired     time.Time `json:"paired"`
	LastSeen   time.Time `json:"lastSeen,omitzero"`
	Until      time.Time `json:"until,omitzero"`
	// This: the phone asking.
	This bool `json:"this,omitempty"`
}

// phonePhones lists the paired phones for the phone `self`, newest first as
// the store keeps them.
func phonePhones(store *companion.Store, self string, now time.Time) []PhonePhone {
	out := []PhonePhone{}
	for _, d := range store.Devices() {
		live := d.Until.IsZero() || now.Before(d.Until)
		p := PhonePhone{ID: d.ID, Name: d.Name, Kiosk: d.Kiosk, PersonName: d.PersonName, Paired: d.Paired, LastSeen: d.LastSeen, This: d.ID == self}
		p.CanChange = d.CanChange && live && !d.Kiosk && !d.Unencrypted
		p.Finances = d.Finances
		if !live && p.Finances != companion.FinancesCard {
			p.Finances = ""
		}
		if live {
			p.Until = d.Until
		}
		out = append(out, p)
	}
	return out
}

// financesRank orders the Finances levels, nothing to changing them; -1 for
// one that isn't a level.
func financesRank(level string) int {
	switch level {
	case "":
		return 0
	case companion.FinancesCard:
		return 1
	case companion.FinancesView:
		return 2
	case companion.FinancesEdit:
		return 3
	}
	return -1
}

// lowerPhone gives the phone `id` less, as `what` says: "looksOnly" (no
// changes from now), "finances:<level>" (a lower Finances level), or
// "remove". Never more, and never the phone asking (`self`, This Device's).
func lowerPhone(store *companion.Store, self, id, what string) error {
	if id == "" || id == self {
		return errors.New("this phone is changed on its own This Device")
	}
	var target *companion.Device
	for _, d := range store.Devices() {
		if d.ID == id {
			target = &d
			break
		}
	}
	if target == nil {
		return errors.New("no such paired phone")
	}
	switch {
	case what == "looksOnly":
		_, err := store.SetCanChange(target.ID, false)
		return err
	case strings.HasPrefix(what, "finances:"):
		level := strings.TrimPrefix(what, "finances:")
		if r := financesRank(level); r < 0 || r >= financesRank(target.Finances) {
			return errors.New("a phone can only be given less Finances here: more is on the computer's Settings › Devices")
		}
		_, err := store.SetFinances(target.ID, level)
		return err
	case what == "remove":
		_, err := store.Remove(target.ID)
		return err
	}
	return errors.New("a phone can only be given less here: looks only, less of Finances, or removed")
}

// phoneSetupStep is a setup step as Setup on the owner's phone lists it
// (the owner's yes, Nov 19): what it is and why, whether it's done, and
// whether the phone may do it (ForYou). Never its commands or details. Its
// part of Setup, and whether it's marked not needed, go with it: without
// them what is optional was counted as left to do, with no Not needed to
// press (the owner, Dec 25).
type phoneSetupStep struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Why    string `json:"why"`
	State  string `json:"state"`
	Later  bool   `json:"later,omitempty"`
	ForYou bool   `json:"forYou,omitempty"`
	// RunLabel is the button's name, for a step the phone may do.
	RunLabel string `json:"runLabel,omitempty"`
	Manual   bool   `json:"manual,omitempty"`
	Stage    int    `json:"stage,omitempty"`
	Home     bool   `json:"home,omitempty"`
	Skipped  bool   `json:"skipped,omitempty"`
	// Keep are the passwords still to save, by name, as SignInDetails lists them.
	Keep     []kept.Secret `json:"keep,omitempty"`
	Settings []string      `json:"settings,omitempty"`
}

// phoneSetupRuns are the steps a phone may run: ones the homelab does by
// itself, with nothing to type, sign in to, pick or allow with a password,
// and nothing opened to the outside (Vaultwarden's sign-ups, the tunnel)
// or installed on the machine (the runtime, Tailscale).
var phoneSetupRuns = map[string]bool{"started": true, "jobs": true, "duplicati": true, "adguard": true}

// PhoneSetup is the checklist for a phone.
func PhoneSetup(steps []setup.Step) []phoneSetupStep {
	out := []phoneSetupStep{}
	for _, s := range steps {
		p := phoneSetupStep{ID: s.ID, Title: s.Title, Why: s.Why, State: s.State, Later: s.Later,
			ForYou: phoneSetupRuns[s.ID] && s.State == "todo" && len(s.Run) > 0,
			Manual: s.Manual, Stage: s.Stage, Home: s.Home, Skipped: s.Skipped, Keep: s.Keep}
		if p.ForYou {
			p.RunLabel = s.RunLabel
		}
		// A step waiting for one switch a phone may turn on (PhoneEveryday): Turn on is its button there too.
		if s.State == "todo" && len(s.Settings) == 1 && s.Settings[0] == "KEEP_AWAKE" {
			p.Settings = s.Settings
		}
		out = append(out, p)
	}
	return out
}

// phoneCrash is what a phone hears of a crash: which part stopped and when.
type phoneCrash struct {
	Who  string    `json:"who"`
	When time.Time `json:"when"`
}

// phoneLibrary is Library on the iPhone and iPad, to look at only: the front page, what came lately, and each
// library's items with their covers. Every one is Library's own (libraryMethods), so the https rule holds; what
// files, shrinks, sends or undoes is never among them. Requests asks for a film or a show and takes the asking back, from
// a phone that may make changes: no file is changed by either.
func (h *Cmd) phoneLibrary() map[string]companion.Method {
	all, out := h.libraryMethods(), map[string]companion.Method{}
	for _, name := range []string{"TidyUp", "TidyNewest", "TidyItems", "TidyItem", "TidyItemCovers",
		"Requests", "RequestsFind", "RequestsPoster", "RequestsAsk", "RequestsRemove", "RequestsLook",
		"RequestsTop", "RequestsAddList", "RequestsListDo", "RequestsLookMissing", "RequestsLookForAll"} {
		out[name] = all[name]
	}
	return out
}

// PhoneMethods are the desktop app's methods a phone may call: reading
// for every paired phone; starting, stopping, restarting, and backing up
// for one allowed to make changes.
func (h *Cmd) PhoneMethods() map[string]companion.Method {
	methods := map[string]companion.Method{}
	for _, group := range []map[string]companion.Method{h.phoneReads(), h.phoneLibrary(), h.phoneFinances(), h.phoneChanges(), h.phonePush(), h.phoneMine(), h.phoneAsk()} {
		for name, m := range group {
			if _, twice := methods[name]; twice {
				panic("phone method " + name + " is in two groups")
			}
			methods[name] = m
		}
	}
	return methods
}

// phoneRead is a phone method that only reads, given 30 seconds.
func phoneRead(fn func(ctx context.Context, args []json.RawMessage) (any, error)) companion.Method {
	return companion.Method{Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		v, err := fn(ctx, args)
		return v, nil, err
	}}
}

// phoneMember is m, which a household member's phone may call too (member.go).
func phoneMember(m companion.Method) companion.Method {
	m.Member = true
	return m
}

// phoneRun runs a command for a phone, with the command first in its lines. A change from a phone waits its turn
// (turn.go) behind any other, from a phone, the app, or the nightly jobs, as the command it runs.
func (h *Cmd) phoneRun(ctx context.Context, args ...string) ([]string, error) {
	return h.phoneRunFor(ctx, 30*time.Minute, args...)
}

// phoneRunFor is phoneRun, stopped after limit. A page that follows (companion.Live) hears each step and each line as it
// comes, as the desktop app's window does, and gets none at the end.
func (h *Cmd) phoneRunFor(ctx context.Context, limit time.Duration, args ...string) ([]string, error) {
	said := "$ homelab " + strings.Join(args, " ")
	if event := companion.Live(ctx); event != nil {
		event("cli:log", said)
		return nil, h.runSelfLive(ctx, limit, event, args...)
	}
	lines, err := h.runSelfFor(ctx, limit, args...)
	return append([]string{said}, lines...), err
}

// runSelfLive runs a homelab command as runSelfFor does, sending what it prints as the desktop app's own events: its
// steps (cli:step), a row per app (job:app), and its lines (cli:log). A failure is in the command's own words.
func (h *Cmd) runSelfLive(ctx context.Context, limit time.Duration, event func(string, any), args ...string) error {
	exe, err := cli.Program()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	w := &progress.Lines{Emit: func(line string) { event("cli:log", h.withoutSecrets(line)) },
		Step: func(s ui.StepEvent) { s.Text = h.withoutSecrets(s.Text); event("cli:step", s) }}
	if c, err := core.Catalog(h.Root); err == nil {
		w.Apps = progress.New(c, core.Env(h.Root))
		w.AppRow = func(u progress.Update) { u.Words = h.withoutSecrets(u.Words); event("job:app", u) }
	}
	c := procattr.Hide(exec.CommandContext(ctx, exe, append([]string{"--root", h.Root, "--no-color"}, args...)...))
	c.Dir = h.Root
	c.Env = append(os.Environ(), cli.ActorEnv+"="+cli.WhoAsked(ctx), "HOMELAB_PROGRESS=json")
	c.WaitDelay = selfWaitDelay
	c.Stdout, c.Stderr = w, w
	err = c.Run()
	w.Flush()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("it took longer than %s, so it was stopped", limit)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if why := w.Why(); why != "" {
			return errors.New(h.withoutSecrets(why))
		}
	}
	return err
}

// updateAllFor is how long Update all from a phone may take: every app,
// one at a time, each waiting for a backup or an install.
const updateAllFor = 3 * time.Hour

// PhoneLog is an app's log as a phone gets it: without .env's secrets or
// anything shaped like a password or token, since every paired device may
// read logs, a read-only one and a kiosk TV included.
func (h *Cmd) PhoneLog(log string) string {
	return explain.Redact(cli.Redact(logwatch.Plain(log), h.SecretValues()))
}

// withoutSecrets is what a command printed without .env's secrets, for a
// phone or the web page: the homelab's own words name none, but a failure
// of Docker's or an app's is passed on as it came.
func (h *Cmd) withoutSecrets(text string) string { return settings.Hide(text, h.SecretValues()) }

// containerApp checks that id is an app the homelab runs in a container.
func (h *Cmd) containerApp(id string) error {
	a, ok := h.Catalog.Get(id)
	if !ok {
		return fmt.Errorf("unknown app %q", id)
	}
	if a.Native() != nil {
		return fmt.Errorf("%s runs as its own program; manage it on the computer", a.Name())
	}
	return nil
}

// runSelf runs a homelab command with this binary, as a separate process,
// and returns what it printed, line by line.
func (h *Cmd) runSelf(ctx context.Context, args ...string) ([]string, error) {
	return h.runSelfFor(ctx, 30*time.Minute, args...)
}

// selfWaitDelay is how long a stopped command's own children may keep its output open: without it, one that hangs (a
// docker command) held the answer long past its limit.
const selfWaitDelay = 5 * time.Second

// runSelfFor is runSelf, stopped after limit.
func (h *Cmd) runSelfFor(ctx context.Context, limit time.Duration, args ...string) ([]string, error) {
	exe, err := cli.Program()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	c := procattr.Hide(exec.CommandContext(ctx, exe, append([]string{"--root", h.Root, "--no-color"}, args...)...))
	c.Dir = h.Root
	// The record of what was done says which phone asked (internal/history).
	c.Env = append(os.Environ(), cli.ActorEnv+"="+cli.WhoAsked(ctx))
	c.WaitDelay = selfWaitDelay
	out, err := c.CombinedOutput()
	text := h.withoutSecrets(strings.TrimRight(string(out), "\n"))
	if text == "" {
		return nil, err
	}
	lines := strings.Split(text, "\n")
	if exit := new(exec.ExitError); errors.As(err, &exit) {
		if why := progress.Why(lines); why != "" {
			err = &refused{why, exit}
		}
	}
	return lines, err
}

// refused is a command that ended with a reason: said in its own words, never "exit status 1".
type refused struct {
	why  string
	exit *exec.ExitError
}

func (r *refused) Error() string { return r.why }
func (r *refused) Unwrap() error { return r.exit }

// PhoneInvestments is what Read now (or a buy or a sale) answers a phone,
// as the desktop app's InvestmentsRead does: the plan read forward, the
// names of Ghostfolio's accounts no account in it matched, and how many
// accounts and holdings Ghostfolio has, matched or not.
type PhoneInvestments struct {
	View      finance.View `json:"view"`
	Unmatched []string     `json:"unmatched"`
	Accounts  int          `json:"accounts"`
	Holdings  int          `json:"holdings"`
}

func investmentsRead(root string, r ghostfolio.Read) PhoneInvestments {
	l := finance.LedgerOrNone(root)
	return PhoneInvestments{View: finance.ProjectWith(r.Plan, l, time.Now(), finance.Ahead), Unmatched: r.Unmatched, Accounts: r.Accounts, Holdings: r.Holdings}
}

// PhoneStorage is what a phone sees of the storage card: when it was read and
// what each app's folder takes, never whose photos take what (their names and
// email addresses stay on the computer). data is the card as read here (a
// storage.Record) or as the agent sent it (JSON); anything else is nil.
func PhoneStorage(data any) any {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	var r storage.Record
	if json.Unmarshal(raw, &r) != nil {
		return nil
	}
	return struct {
		When time.Time        `json:"when"`
		Apps []storage.Folder `json:"apps"`
	}{r.When, r.Apps}
}

// kiosk is whether the phone calling is a wall screen, which anyone walking
// past can read.
func kiosk(ctx context.Context) bool {
	d, ok := companion.Caller(ctx)
	return ok && d.Kiosk
}

// phoneDownloads is the Downloads card as a wall screen gets it: without
// what's being downloaded (downloads.Card.WithoutNames).
func phoneDownloads(data any) any {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	var c downloads.Card
	if json.Unmarshal(raw, &c) != nil {
		return nil
	}
	return c.WithoutNames()
}
