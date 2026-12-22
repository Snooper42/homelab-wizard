package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// In Home mode the phone's ntfy app needs ntfy's tailnet address, never the
// template's example domain.
func TestNtfyPhoneAddress(t *testing.T) {
	c, err := catalog.Load(clitest.RepoDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &homelab{Homelab: &cli.Homelab{UI: &ui.UI{Out: io.Discard}, Catalog: c}}
	for _, tc := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"HOMELAB_DOMAIN": "home.example.org"}, "https://ntfy.home.example.org"},
		{map[string]string{"TAILSCALE_HOST": "homelab.tail1.ts.net", "NTFY_PORT": "9293"}, "https://homelab.tail1.ts.net:9293"},
		{map[string]string{}, "on your tailnet"},
	} {
		got := h.jobsCmd().NtfyPhoneAddress(tc.env)
		if !strings.Contains(got, tc.want) || strings.Contains(got, "example.com") {
			t.Errorf("%v: %q", tc.env, got)
		}
	}
}

func TestNotifySetupUsesAToken(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "notify", "setup", "--apply")
	if code != 0 {
		t.Fatalf("notify setup exit %d:\n%s", code, out)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "NTFY_PUBLISH_TOKEN=tk_abc123def") || !strings.Contains(string(env), "NTFY_PUBLISH_AUTH=QmVhcmVyIHRrX2FiYzEyM2RlZg") {
		t.Fatalf(".env:\n%s", env)
	}
	log := clitest.ReadCalls(t, calls)
	for _, want := range []string{"access homelab watchtower write-only", "access --reset * watchtower", "token add --label=homelab homelab"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(out, "NTFY_PASSWORD=") {
		t.Fatal("the publisher password was printed")
	}
	// The phone's account: its generated password in .env, passed to docker
	// through the environment only.
	phone := regexp.MustCompile(`NTFY_PHONE_PASSWORD=(\S{32})`).FindStringSubmatch(string(env))
	if phone == nil {
		t.Fatalf("no phone password in .env:\n%s", env)
	}
	if !strings.Contains(log, "exec -e NTFY_PASSWORD homelab_security-ntfy-1 ntfy user add phone") || !strings.Contains(log, "access phone duplicati-alerts read-only") {
		t.Errorf("phone user not made:\n%s", log)
	}
	if strings.Contains(log, phone[1]) || strings.Contains(out, phone[1]) {
		t.Error("the phone password reached a command line or the output")
	}
	// Run again: the password is kept, not regenerated.
	if out, code := homelabCmd(t, root, "", "notify", "setup", "--apply"); code != 0 {
		t.Fatalf("second run exit %d:\n%s", code, out)
	}
	if env2, _ := os.ReadFile(filepath.Join(root, ".env")); !strings.Contains(string(env2), "NTFY_PHONE_PASSWORD="+phone[1]) {
		t.Error("the phone password changed on a second run")
	}
}

// A member's reminders: a topic and an account of their own, the password in .env and never on a command line.
func TestNotifyPersonGivesATopicOfTheirOwn(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := clitest.RepoCopy(t)
	if err := people.Save(people.Path(root), []people.Person{{Username: "sam", Name: "Sam"}, {Username: "lee", Name: "Lee", Removed: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "notify", "person", "Sam", "--apply"); code == 0 || !strings.Contains(out, "notify setup") {
		t.Fatalf("before setup (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "notify", "setup", "--apply"); code != 0 {
		t.Fatalf("setup exit %d:\n%s", code, out)
	}
	password := func() string {
		env, _ := os.ReadFile(filepath.Join(root, ".env"))
		if m := regexp.MustCompile(`NTFY_PASSWORD_SAM=(\S{32})`).FindStringSubmatch(string(env)); m != nil {
			return m[1]
		}
		return ""
	}
	for _, who := range []string{"Lee", "Nobody"} {
		if out, code := homelabCmd(t, root, "", "notify", "person", who, "--apply"); code == 0 {
			t.Errorf("%s, not in the household, was set up:\n%s", who, out)
		}
	}
	out, code := homelabCmd(t, root, "", "notify", "person", "Sam", "--apply")
	if code != 0 || password() == "" {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	log, first := clitest.ReadCalls(t, calls), password()
	for _, want := range []string{"exec -e NTFY_PASSWORD homelab_security-ntfy-1 ntfy user add person-sam", "access homelab finances-sam write-only", "access person-sam finances-sam read-only"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	for _, other := range []string{"access phone finances-sam", "access homelab-reader finances-sam"} {
		if strings.Contains(log, other) {
			t.Errorf("the household may read Sam's: %q", other)
		}
	}
	if strings.Contains(log, first) || strings.Contains(out, first) {
		t.Error("the password reached a command line or the output")
	}
	if out, code := homelabCmd(t, root, "", "notify", "person", "Sam", "--apply"); code != 0 || password() != first {
		t.Errorf("a second run changed the password (exit %d):\n%s", code, out)
	}
}

func TestAlertsShowOnTheDesktop(t *testing.T) {
	var shown []string
	saved := cli.DesktopNotify
	cli.DesktopNotify = func(_ context.Context, title, _ string) error { shown = append(shown, title); return nil }
	t.Cleanup(func() { cli.DesktopNotify = saved })
	for _, c := range []struct {
		env  string
		want int
	}{{"", 1}, {"DESKTOP_ALERTS=false", 0}} {
		shown = nil
		root, _ := clitest.RepoCopy(t, c.env)
		h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}}}
		h.Alert(context.Background(), "tunnel-watchdog", notify.Message{Title: "Homelab: something is down"})
		if len(shown) != c.want {
			t.Errorf("%q: shown %v", c.env, shown)
		}
	}
}
