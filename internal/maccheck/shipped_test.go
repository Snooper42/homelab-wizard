package maccheck

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// bouncer is CrowdSec listing the proxy, which last took its bans this long ago.
func (f *fake) bouncer(d time.Duration) {
	f.runs("nginx-proxy-manager", "crowdsec")
	f.inside(`[{"name":"nginx_proxy_manager@` + private + `","last_pull":"` + ago(d) + `"}]`)
}

// moved is Homelab Wizard in Login Items since so long ago, on a machine that started so long ago.
func (f *fake) moved(result string, since, boot time.Duration) {
	f.file("home/Library/Application Support/Homelab Wizard/login-item.json", `{"result":"`+result+`","at":"`+ago(since)+`"}`, 0)
	f.Run = func(_ context.Context, name string, _ ...string) ([]byte, error) {
		if name == "sysctl" {
			if boot == 0 {
				return []byte(private), nil
			}
			return fmt.Appendf(nil, "{ sec = %d, usec = 12 } %s", now.Add(-boot).Unix(), private), nil
		}
		return []byte(fromIt), nil
	}
}

// vpn is Gluetun started an hour ago for this reason, and the apps in its network.
func (f *fake) vpn(why string, inside ...docker.Container) {
	g := docker.Container{ID: "vpn", Running: true, StartedAt: now.Add(-time.Hour), Labels: map[string]string{"com.docker.compose.service": "gluetun"}}
	f.apps["gluetun"] = g
	f.Containers = []docker.Container{g, {ID: "other", Running: true}}
	for _, c := range inside {
		c.NetworkMode = "container:vpn"
		f.Containers = append(f.Containers, c)
	}
	if why != "" {
		f.file("data/started.json", `{"gluetun":{"at":"`+ago(time.Hour)+`","why":"`+why+`"}}`, 0)
	}
}

func in(id string, runs bool, started time.Duration) docker.Container {
	return docker.Container{ID: id, Running: runs, StartedAt: now.Add(-started), Labels: map[string]string{"com.docker.compose.service": id, "com.docker.compose.project": "homelab_x"}}
}

// rested is the download apps at rest since so long ago, and Seerr last asked so long ago.
func (f *fake) rested(rest, asked time.Duration) {
	f.asked(1, 1, int(asked.Hours()))
	f.tidy(media.Record{ArrResting: true, ArrRested: now.Add(-rest)})
}

// fixed is Fix all as Library shows it, looked at so long ago.
func (f *fake) fixed(looked time.Duration, a library.FixAll) {
	f.Tidy = func(context.Context) (*library.FixAll, time.Time) { return &a, now.Add(-looked) }
}

func TestShippedChecks(t *testing.T) {
	all := func(at time.Duration) *library.FixRun {
		return &library.FixRun{At: now.Add(-at), Parts: []library.FixDone{{Done: 5, Failed: 1, Why: private}, {Done: 9, Undone: true}}}
	}
	opened := "  • " + private + " was opened by its address: starting it\n"
	for i, c := range []struct {
		issue string
		want  State
		words string
		on    func(f *fake)
	}{
		{"0001", CantTell, "isn't running", func(*fake) {}},
		{"0001", CantTell, "CrowdSec doesn't", func(f *fake) { f.runs("nginx-proxy-manager") }},
		{"0001", CantTell, "didn't list", func(f *fake) { f.runs("nginx-proxy-manager", "crowdsec") }},
		{"0001", No, "doesn't take", func(f *fake) { f.bouncer(time.Hour) }},
		{"0001", OK, "takes", func(f *fake) { f.bouncer(time.Minute) }},

		{"0351", CantTell, "brings no Python", func(*fake) {}},
		{"0351", No, "doesn't start", func(f *fake) { f.Python = func() string { return private } }},
		{"0351", No, "doesn't start", func(f *fake) { f.Python = func() string { return private }; f.prints(private) }},
		{"0351", OK, "Python 3.12 starts", func(f *fake) { f.Python = func() string { return private }; f.prints("Python 3.12.8\n") }},

		{"0354", CantTell, "Docker", func(f *fake) { f.Up = false }},
		{"0354", CantTell, "no running app", func(f *fake) { f.Containers = []docker.Container{{ID: "a"}} }},
		{"0354", No, "1 of 2", func(f *fake) {
			f.Containers = []docker.Container{{ID: "a"}, {ID: "b"}, {ID: "c"}}
			f.Drive = func(_ context.Context, c docker.Container) (bool, bool) { return c.ID != "c", c.ID == "b" }
		}},
		{"0354", OK, "none of 2", func(f *fake) {
			f.Containers = []docker.Container{{ID: "a"}, {ID: "b"}, {ID: "c"}}
			f.Drive = func(_ context.Context, c docker.Container) (bool, bool) { return c.ID != "c", false }
		}},

		{"0363", CantTell, "Docker", func(f *fake) { f.Up = false }},
		{"0363", CantTell, "no app was removed", func(*fake) {}},
		{"0363", No, "2 containers", func(f *fake) {
			f.file("data/removed.json", `{"apps":["money"]}`, 0)
			f.Containers = []docker.Container{in("money", false, 0), in("money-db", true, 0), {ID: "theirs"}}
			f.Helpers = func(_, here []string) []string { return here[1:] }
		}},
		{"0363", OK, "1 apps removed", func(f *fake) { f.file("data/removed.json", `{"apps":["money"]}`, 0) }},

		{"0367", CantTell, "isn't running", func(*fake) {}},
		{"0367", CantTell, "no app uses", func(f *fake) { f.vpn("you") }},
		{"0367", CantTell, "wasn't restarted", func(f *fake) { f.vpn("", in("a", true, time.Minute)) }},
		{"0367", No, "1 of 2", func(f *fake) { f.vpn("you", in("a", true, time.Minute), in("b", true, 2*time.Hour)) }},
		{"0367", No, "1 of 2", func(f *fake) { f.vpn("you", in("a", true, time.Minute), in("b", false, 0)) }},
		{"0367", CantTell, "at rest", func(f *fake) {
			f.vpn("you", in("a", false, 0))
			f.file("data/stopped.json", `{"a":{"why":"tidy"}}`, 0)
		}},
		{"0367", OK, "1 of 1", func(f *fake) {
			f.vpn("updated", in("a", true, time.Minute), in("b", false, 0))
			f.file("data/stopped.json", `{"b":{"why":"tidy"}}`, 0)
		}},
		{"0367", OK, "2 of 2 apps came back after Gluetun's restart, 1 hours", func(f *fake) { f.vpn("you", in("a", true, time.Minute), in("b", true, time.Minute)) }},

		{"0370", CantTell, "isn't noted", func(f *fake) { f.moved("waiting for approval", 9*time.Hour, time.Hour) }},
		{"0370", CantTell, "couldn't be read", func(f *fake) { f.moved("registered", 9*time.Hour, 0) }},
		{"0370", CantTell, "not restarted since", func(f *fake) { f.moved("registered", 9*time.Hour, 10*time.Hour) }},
		{"0370", OK, "a restart 3 hours ago", func(f *fake) { f.moved("registered", 9*time.Hour, 3*time.Hour) }},

		{"0372", CantTell, "isn't running", func(*fake) {}},
		{"0372", CantTell, "run now", func(f *fake) { f.asked(1, 1) }},
		{"0372", CantTell, "didn't say", func(f *fake) {
			f.rested(time.Hour, 2*time.Hour)
			f.HTTP.Transport = web(func(*http.Request) (int, string) { return 500, private })
		}},
		{"0372", CantTell, "nothing was asked", func(f *fake) { f.asked(0, 0); f.tidy(media.Record{ArrResting: true, ArrRested: now}) }},
		{"0372", CantTell, "didn't run since", func(f *fake) { f.rested(20*time.Hour, 14*time.Hour) }}, // now is 9:00
		{"0372", CantTell, "at night", func(f *fake) { f.rested(7*time.Hour, 14*time.Hour) }},          // asked 19:00, rested 2:00
		{"0372", OK, "a request 14 hours ago", func(f *fake) { f.rested(12*time.Hour, 14*time.Hour) }}, // rested 21:00
		{"0372", OK, "a request 9 hours ago", func(f *fake) { f.rested(8*time.Hour+30*time.Minute, 9*time.Hour) }},

		{"0373", CantTell, "couldn't be read", func(*fake) {}},
		{"0373", CantTell, "no app asleep", func(f *fake) { f.file("scripts/logs/agent.log", "  • "+private+" didn't start: "+private+"\n", 0) }},
		{"0373", No, "2 opened by their address, 1 didn't", func(f *fake) {
			f.file("scripts/logs/agent.1.log", opened, 0)
			f.file("scripts/logs/agent.log", opened+"  • "+private+" didn't start: "+private+"\n  • other didn't start: x\n", 0)
		}},
		{"0373", OK, "1 opened", func(f *fake) { f.file("scripts/logs/agent.log", opened, 0) }},

		{"0374", CantTell, "no library was read", func(*fake) {}},
		{"0374", CantTell, "2 tried one by one, 1 of them", func(f *fake) {
			f.fixed(0, library.FixAll{Tried: []library.FixDone{{Checked: true, Row: &library.FixRow{}}, {}}})
		}},
		{"0374", CantTell, "is running", func(f *fake) { f.fixed(0, library.FixAll{Last: all(9 * time.Hour), Now: private}) }},
		{"0374", CantTell, "its end", func(f *fake) { f.fixed(0, library.FixAll{Last: all(9 * time.Hour), Cut: true}) }},
		{"0374", CantTell, "5 set right, 1 not, 0 under Not fixed; not looked", func(f *fake) { f.fixed(10*time.Hour, library.FixAll{Last: all(9 * time.Hour)}) }},
		{"0374", CantTell, "not looked", func(f *fake) { f.fixed(0, library.FixAll{Last: all(time.Hour)}) }},
		{"0374", CantTell, "never looked at", func(f *fake) { f.fixed(time.Hour, library.FixAll{Last: all(9 * time.Hour), Unlooked: true}) }},
		{"0374", No, "3 found again", func(f *fake) {
			f.fixed(time.Hour, library.FixAll{Last: all(9 * time.Hour), Count: 3, Stuck: []library.FixStuck{{Name: private}}})
		}},
		{"0374", OK, "nothing found again", func(f *fake) { f.fixed(time.Hour, library.FixAll{Last: all(9 * time.Hour)}) }},
	} {
		f := newFake(t)
		c.on(f)
		r := look(context.Background(), f.Machine, byIssue(t, c.issue))
		if r.State != c.want || !strings.Contains(r.Words, c.words) {
			t.Errorf("%d: ISSUE-%s is %q, %q; want %q with %q", i, c.issue, r.State, r.Words, c.want, c.words)
		}
		if strings.Contains(r.Words, private) {
			t.Errorf("ISSUE-%s says what it read: %s", c.issue, r.Words)
		}
	}
}

// A drive that hangs isn't one the apps read.
func TestDrivesOutOfTime(t *testing.T) {
	f := newFake(t)
	f.Containers = []docker.Container{{ID: "a"}}
	ctx, stop := context.WithCancelCause(context.Background())
	f.Drive = func(context.Context, docker.Container) (bool, bool) { stop(errors.New("slow")); return true, false }
	if r := drivesRead(ctx, f.Machine); r.State != CantTell {
		t.Errorf("out of time: %v", r)
	}
}
