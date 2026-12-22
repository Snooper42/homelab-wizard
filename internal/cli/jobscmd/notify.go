package jobscmd

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// publisherUser is the ntfy account every alert source publishes as.
const publisherUser = "homelab"

// readerUser reads the alert topics for the desktop app's alert list.
const readerUser = "homelab-reader"

// phoneUser is the account the phone's ntfy app subscribes with.
const phoneUser = "phone"

var ntfyTokenRe = regexp.MustCompile(`tk_[A-Za-z0-9]+`)

// ntfyTokenAdd makes an access token for user: ntfy says the new token on
// stderr, which Exec does not keep, so the shell moves it to stdout. The
// label and user are this file's constants.
func ntfyTokenAdd(label, user string) string {
	return "exec ntfy token add --label=" + label + " " + user + " 2>&1"
}

// Notify manages ntfy: write grants for the alert topics, and a test message.
func (h *Cmd) Notify(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: homelab notify setup | homelab notify person <name> | homelab notify test [topic] | homelab notify on|off <app> | homelab notify snooze <check> 1h|1d|off")
	}
	switch args[0] {
	case "snooze":
		return h.notifySnooze(args)
	case "on", "off":
		return h.notifyQuiet(args)
	case "setup":
		return h.notifySetup(ctx, args)
	case "person":
		return h.notifyPerson(ctx, args)
	case "test":
		return h.notifyTest(ctx, args)
	}
	return fmt.Errorf("unknown notify command %q (setup, person, test)", args[0])
}

// notifySnooze: one check (as homelab watchdog names it) not alerted about
// for a while: a failure you already know of.
func (h *Cmd) notifySnooze(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: homelab notify snooze <check> 1h|1d|off (the check as homelab watchdog names it)")
	}
	var until time.Time
	if args[2] != "off" {
		d, err := servecmd.ParseFor(args[2])
		if err != nil {
			return err
		}
		until = time.Now().Add(d)
	}
	if err := notify.Snooze(h.Root, args[1], until); err != nil {
		return err
	}
	history.SnoozeAlertIn(h.Root, args[1], until, h.Who())
	if until.IsZero() {
		h.UI.OK("the watchdog alerts about %s again (on its next run, if it still fails)", args[1])
	} else {
		h.UI.OK("no alerts about %s until %s; the watchdog still checks it, and alerts then if it still fails", args[1], until.Local().Format("Mon 2 Jan 15:04"))
	}
	return nil
}

// notifyQuiet turns the watchdog's alerts about an app on or off.
func (h *Cmd) notifyQuiet(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: homelab notify %s <app>", args[0])
	}
	a, ok := h.Catalog.Get(args[1])
	if !ok {
		return fmt.Errorf("unknown app %q", args[1])
	}
	// Kept in data/alerts-off.json; a list still in .env from before
	// goes there first.
	f, err := envfile.Load(h.EnvFile)
	if err != nil {
		return err
	}
	if moved, err := notify.CarryQuiet(h.Root, f); err != nil {
		return err
	} else if moved {
		if err := f.Save(); err != nil {
			return err
		}
	}
	if err := notify.SetQuiet(h.Root, a.ID, args[0] == "off"); err != nil {
		return err
	}
	if args[0] == "off" {
		h.UI.OK("the watchdog no longer alerts about %s (homelab notify on %s)", a.Name(), a.ID)
	} else {
		h.UI.OK("the watchdog alerts about %s again", a.Name())
	}
	return nil
}

// notifySetup gives the alert topics their publisher, the app's reader and
// the phone's user, with their tokens in .env.
func (h *Cmd) notifySetup(ctx context.Context, args []string) error {
	fs := cli.NewFlags("notify setup")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), "ntfy")
	if !ok {
		return fmt.Errorf("ntfy is not running (homelab up starts it)")
	}
	env := h.EnvMap()
	h.notifySetupPlan(env)
	if err := h.GoAhead(*apply, "\nSet up the publishers?"); err != nil {
		return err
	}
	if err := h.ntfyGrants(ctx, client, ctr.Name, env); err != nil {
		return err
	}
	if err := h.ntfyTokens(ctx, client, ctr.Name, env); err != nil {
		return err
	}
	h.notifySetupAfter(ctx, env)
	return nil
}

// notifySetupPlan says what setup will do.
func (h *Cmd) notifySetupPlan(env map[string]string) {
	u := h.UI
	u.Title("ntfy publishers")
	u.Info("user %s may publish to these topics, and nobody else (anonymous write access is removed):", publisherUser)
	for _, t := range notify.Topics {
		u.Info("%s", t)
	}
	if env["NTFY_PUBLISH_TOKEN"] == "" {
		u.Info("create its access token and keep it in .env (NTFY_PUBLISH_TOKEN, NTFY_PUBLISH_AUTH)")
	} else {
		u.Info("keep the access token already in .env")
	}
	u.Info("user %s may read them, for the app's list of recent alerts (NTFY_READ_TOKEN)", readerUser)
	u.Info("user %s may read them, for the phone's ntfy app; its password goes in .env (NTFY_PHONE_PASSWORD)", phoneUser)
}

// ntfyGrants adds the publisher and the reader, each allowed only its own
// access to the alert topics, and makes the reader's token when .env has none.
func (h *Cmd) ntfyGrants(ctx context.Context, client *docker.Client, ctr string, env map[string]string) error {
	u := h.UI
	// The password is never used (the token is), so it is made inside
	// the container and never seen; an existing user is fine.
	addUser := `NTFY_PASSWORD="$(head -c 24 /dev/urandom | base64)" exec ntfy user add ` + publisherUser
	if _, err := client.Exec(ctx, ctr, "sh", "-c", addUser); err != nil && !strings.Contains(err.Error(), "exists") {
		return fmt.Errorf("adding the %s user: %w", publisherUser, err)
	}
	for _, t := range notify.Topics {
		if _, err := client.Exec(ctx, ctr, "ntfy", "access", publisherUser, t, "write-only"); err != nil {
			return fmt.Errorf("granting %s: %w", t, err)
		}
		_, _ = client.Exec(ctx, ctr, "ntfy", "access", "--reset", "*", t)
	}
	u.OK("%s may publish to %d topic(s); anonymous write access removed", publisherUser, len(notify.Topics))
	addReader := `NTFY_PASSWORD="$(head -c 24 /dev/urandom | base64)" exec ntfy user add ` + readerUser
	if _, err := client.Exec(ctx, ctr, "sh", "-c", addReader); err != nil && !strings.Contains(err.Error(), "exists") {
		return fmt.Errorf("adding the %s user: %w", readerUser, err)
	}
	for _, t := range notify.Topics {
		if _, err := client.Exec(ctx, ctr, "ntfy", "access", readerUser, t, "read-only"); err != nil {
			return fmt.Errorf("granting %s read access to %s: %w", readerUser, t, err)
		}
	}
	if env["NTFY_READ_TOKEN"] == "" {
		out, err := client.Exec(ctx, ctr, "sh", "-c", ntfyTokenAdd("homelab-app", readerUser))
		readToken := ntfyTokenRe.FindString(string(out))
		if err != nil || readToken == "" {
			return fmt.Errorf("creating the reader's access token: %v", err)
		}
		f, err := envfile.Load(h.EnvFile)
		if err != nil {
			return err
		}
		f.Set("NTFY_READ_TOKEN", readToken)
		if err := f.Save(); err != nil {
			return err
		}
	}
	u.OK("%s may read the alert topics (NTFY_READ_TOKEN)", readerUser)
	return nil
}

// ntfyTokens sets up the phone's user, and makes the publisher's token
// when .env has none.
func (h *Cmd) ntfyTokens(ctx context.Context, client *docker.Client, ctr string, env map[string]string) error {
	u := h.UI
	if err := h.ntfyPhoneUser(ctx, client, ctr, env["NTFY_PHONE_PASSWORD"]); err != nil {
		return err
	}
	token := env["NTFY_PUBLISH_TOKEN"]
	if token == "" {
		out, err := client.Exec(ctx, ctr, "sh", "-c", ntfyTokenAdd("homelab", publisherUser))
		if token = ntfyTokenRe.FindString(string(out)); err != nil || token == "" {
			return fmt.Errorf("creating the access token: %v", err)
		}
		f, err := envfile.Load(h.EnvFile)
		if err != nil {
			return err
		}
		f.Set("NTFY_PUBLISH_TOKEN", token)
		f.Set("NTFY_PUBLISH_AUTH", notify.AuthParam(token))
		if err := f.Save(); err != nil {
			return err
		}
		u.OK("access token saved in .env (NTFY_PUBLISH_TOKEN, NTFY_PUBLISH_AUTH)")
	}
	return nil
}

// notifySetupAfter adds Duplicati's alerts, and says what the phone and
// Uptime Kuma need.
func (h *Cmd) notifySetupAfter(ctx context.Context, env map[string]string) {
	u := h.UI
	if c, err := h.DuplicatiLogin(ctx); err == nil {
		if err := h.Backup().DuplicatiAlerts(ctx, c, h.EnvMap(), true); err != nil {
			u.Warn("Duplicati alerts: %v", err)
		}
	} else {
		u.Info("Duplicati alerts: not now (%v); homelab duplicati setup adds them", err)
	}
	kuma := "Give Uptime Kuma the token too (docs/Monitoring.md)."
	if env["HOMELAB_DOMAIN"] != "" {
		kuma = "Give Uptime Kuma the token too (docs/Monitoring.md); then homelab domain setup publishes ntfy."
	}
	u.Printf("\n  %s\n  %s\n", u.Dim("On the phone: the ntfy app › Settings › Users › add "+h.NtfyPhoneAddress(env)+", user "+phoneUser+", and the password from the app's Settings › ntfy phone password › Copy; then subscribe to the topics."),
		u.Dim(kuma))
}

// notifyTest sends a test message to a topic.
func (h *Cmd) notifyTest(ctx context.Context, args []string) error {
	topic := "tunnel-watchdog"
	if len(args) > 1 {
		topic = args[1]
	}
	if err := h.Ntfy().Publish(ctx, topic, notify.Message{Title: "Homelab test", Body: "If you can read this, alerts on " + topic + " work."}); err != nil {
		return err
	}
	h.UI.OK("sent a test message to %s", topic)
	return nil
}

// NtfyPhoneAddress is where a phone's ntfy app finds the homelab's ntfy: its
// name on the domain, else its address on the tailnet (Home mode), else
// where to find that once the tailnet addresses are set up.
func (h *Cmd) NtfyPhoneAddress(env map[string]string) string {
	if addr := h.HouseholdAddress("ntfy", env); addr != "" {
		return addr
	}
	return "ntfy's address on your tailnet (Status shows it once Setup › Addresses on your tailnet is done)"
}

// HouseholdAddress is where the household's phones and computers open an
// app: its name on the domain, else its address on the tailnet (Home
// mode); "" before either is set up.
func (h *Cmd) HouseholdAddress(id string, env map[string]string) string {
	a, ok := h.Catalog.Get(id)
	if !ok {
		return ""
	}
	if dom := env["HOMELAB_DOMAIN"]; dom != "" && !a.TailnetOnly() {
		return "https://" + a.Subdomain() + "." + dom
	}
	if host := env["TAILSCALE_HOST"]; host != "" {
		for _, r := range tailnet.Routes([]*catalog.App{a}, compose.MapLookup(env)) {
			return "https://" + tailnet.Address(host, r.Port)
		}
	}
	return ""
}

// ntfyPhoneUser makes the phone's ntfy account, read-only on the alert
// topics. A new password is generated and kept in .env; it reaches ntfy
// through docker's environment, never a command line. An account made by
// hand before gets the generated password.
func (h *Cmd) ntfyPhoneUser(ctx context.Context, client *docker.Client, ctr, password string) error {
	isNew := password == ""
	if isNew {
		var err error
		if password, err = envfile.NewSecret("NTFY_PHONE_PASSWORD"); err != nil {
			return err
		}
	}
	os.Setenv("NTFY_PASSWORD", password)
	defer os.Unsetenv("NTFY_PASSWORD")
	if _, err := client.ExecEnv(ctx, ctr, []string{"NTFY_PASSWORD"}, "ntfy", "user", "add", phoneUser); err != nil {
		if !strings.Contains(err.Error(), "exists") {
			return fmt.Errorf("adding the %s user: %w", phoneUser, err)
		}
		if isNew {
			if _, err := client.ExecEnv(ctx, ctr, []string{"NTFY_PASSWORD"}, "ntfy", "user", "change-pass", phoneUser); err != nil {
				return fmt.Errorf("setting the %s user's password: %w", phoneUser, err)
			}
		}
	}
	for _, t := range notify.Topics {
		if _, err := client.Exec(ctx, ctr, "ntfy", "access", phoneUser, t, "read-only"); err != nil {
			return fmt.Errorf("granting %s read access to %s: %w", phoneUser, t, err)
		}
	}
	if isNew {
		f, err := envfile.Load(h.EnvFile)
		if err != nil {
			return err
		}
		f.Set("NTFY_PHONE_PASSWORD", password)
		if err := f.Save(); err != nil {
			return err
		}
	}
	h.UI.OK("%s may read the alert topics; its password is in .env (NTFY_PHONE_PASSWORD)", phoneUser)
	return nil
}
