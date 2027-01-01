package maccheck

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

var now = time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)

// private is what a homelab holds and the answer must never say.
const private = "Zebra-Private"

func ago(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }

// web answers for every address, by its path.
type web func(r *http.Request) (int, string)

func (f web) RoundTrip(r *http.Request) (*http.Response, error) {
	code, body := f(r)
	if code == 0 {
		return nil, errors.New(private + " doesn't answer")
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
}

// fake is a machine with nothing on it, whose every read fails with something private.
type fake struct {
	t *testing.T
	*Machine
	apps map[string]docker.Container
}

func newFake(t *testing.T) *fake {
	root := t.TempDir()
	f := &fake{t: t, apps: map[string]docker.Container{}}
	fails := errors.New(private)
	f.Machine = &Machine{
		Root: root, Home: filepath.Join(root, "home"), Staging: filepath.Join(root, "staging"), Now: now, Env: map[string]string{}, PID: 42, UID: 501, Up: true,
		App:     func(id string) (docker.Container, bool) { c, ok := f.apps[id]; return c, ok },
		Exec:    func(context.Context, string, ...string) ([]byte, error) { return []byte(private), fails },
		Run:     func(context.Context, string, ...string) ([]byte, error) { return []byte(private), fails },
		Self:    func(context.Context, ...string) (string, error) { return private, fails },
		HTTP:    &http.Client{Transport: web(func(*http.Request) (int, string) { return 0, "" })},
		Files:   func(context.Context) (int, bool, error) { return 0, false, fails },
		Memory:  func(context.Context) (uint64, bool) { return 0, false },
		Python:  func() string { return "" },
		Drive:   func(context.Context, docker.Container) (bool, bool) { return false, false },
		Helpers: func([]string, []string) []string { return nil },
		Tidy:    func(context.Context) (*library.FixAll, time.Time) { return nil, time.Time{} },
	}
	return f
}

func (f *fake) runs(ids ...string) {
	for _, id := range ids {
		f.apps[id] = docker.Container{ID: id, Name: private + "-" + id, Image: private, Running: true}
	}
}

// old is the old homelab running, and what the app noted of moving it over.
func (f *fake) old(note string) {
	f.prints("path = /Users/" + private + "/Library/LaunchAgents/com.homelab.agent.plist\n\tstate = running\n")
	if note != "" {
		f.file("home/Library/Application Support/Homelab Wizard/login-item.json", `{"version":"1","result":"`+note+`"}`, 0)
	}
}

// file writes one under the root; its time is hours old.
func (f *fake) file(path, body string, hours int) {
	f.t.Helper()
	p := filepath.Join(f.Root, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
	at := now.Add(-time.Duration(hours) * time.Hour)
	if err := os.Chtimes(p, at, at); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fake) says(out string) {
	f.Self = func(context.Context, ...string) (string, error) { return out, nil }
}
func (f *fake) prints(out string) {
	f.Run = func(context.Context, string, ...string) ([]byte, error) { return []byte(out), nil }
}
func (f *fake) inside(out string) {
	f.Exec = func(context.Context, string, ...string) ([]byte, error) { return []byte(out), nil }
}

// soulseek is slskd seeing the address inside, this Mac house, with shared in its shared folder.
func (f *fake) soulseek(inside, house, shared string) {
	f.runs("slskd")
	f.Exec = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if args[0] == "ls" {
			return []byte(shared), nil
		}
		return []byte(inside + "\n"), nil
	}
	f.HTTP.Transport = web(func(*http.Request) (int, string) { return 200, house })
}

// mac answers bootcheck's questions.
func (f *fake) mac(vault, login, power string) {
	f.Run = func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch {
		case name == "fdesetup":
			return []byte(vault), nil
		case name == "defaults" && login == "":
			return []byte("The domain/default pair does not exist"), errors.New("exit status 1")
		case name == "defaults":
			return []byte(login), nil
		case len(args) == 2:
			return []byte("Now drawing from 'AC Power'\n"), nil
		}
		return []byte(power), nil
	}
}

// broken is Decypharr holding two that broke long ago, one that just did and one that finished, and Sonarr listing these.
func (f *fake) broken(listed ...string) {
	f.file("sonarr/config.xml", "<Config><ApiKey>"+private+"</ApiKey></Config>", 0)
	f.apps["decypharr"] = docker.Container{Ports: []docker.PublishedPort{{Port: 8282, HostPort: 8283}}}
	f.apps["sonarr"] = docker.Container{Mounts: []docker.Mount{{Source: filepath.Join(f.Root, "sonarr"), Target: "/config"}}, Ports: []docker.PublishedPort{{Port: 8989, HostPort: 8989}}}
	var rows []string
	for _, id := range listed {
		rows = append(rows, `{"title":"`+private+`","downloadId":"`+id+`"}`)
	}
	f.HTTP.Transport = web(func(r *http.Request) (int, string) {
		switch {
		case r.URL.Port() == "8283" && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer"):
			old, late := now.Add(-90*time.Hour).Unix(), now.Add(-time.Hour).Unix()
			return 200, fmt.Sprintf(`[{"hash":"aa","name":"%s","state":"error","added_on":%d},{"hash":"bb","state":"error","added_on":%d},{"hash":"cc","state":"error","added_on":%d},{"hash":"dd","state":"pausedUP","added_on":%d}]`, private, old, old, late, old)
		case r.URL.Port() == "8989" && r.Header.Get("X-Api-Key") == private:
			return 200, `{"records":[` + strings.Join(rows, ",") + `]}`
		}
		return 401, ""
	})
}

// checksLinks is Decypharr running with those settings.
func (f *fake) checksLinks(settings string) {
	f.file("decypharr/config.json", settings, 0)
	f.apps["decypharr"] = docker.Container{Mounts: []docker.Mount{{Source: filepath.Join(f.Root, "decypharr"), Target: "/app"}}}
}

// tidy is what Library keeps of the resting apps.
func (f *fake) tidy(r media.Record) {
	if err := r.Save(f.Root); err != nil {
		f.t.Fatal(err)
	}
}

// asked is Seerr with this many requests, those on the way being so many hours old.
// It closes what arrived as completed, and counts none of it as available, as the real one does.
func (f *fake) asked(total, arrived int, waiting ...int) {
	f.counted(fmt.Sprintf(`{"total":%d,"available":0,"completed":%d,"processing":%d}`, total, arrived, len(waiting)), waiting...)
}

// counted is Seerr with this answer for its counts.
func (f *fake) counted(counts string, waiting ...int) {
	f.file("seerr/settings.json", `{"main":{"apiKey":"`+private+`"}}`, 0)
	f.apps["seerr"] = docker.Container{Mounts: []docker.Mount{{Source: filepath.Join(f.Root, "seerr"), Target: "/app/config"}}, Ports: []docker.PublishedPort{{Port: 5055, HostPort: 5055}}}
	f.HTTP.Transport = web(func(r *http.Request) (int, string) {
		if r.Header.Get("X-Api-Key") != private {
			return 403, "{}"
		}
		if strings.HasSuffix(r.URL.Path, "/count") {
			return 200, counts
		}
		var rows []string
		for _, h := range waiting {
			rows = append(rows, `{"title":"`+private+`","createdAt":"`+ago(time.Duration(h)*time.Hour)+`"}`)
		}
		return 200, `{"results":[` + strings.Join(rows, ",") + `]}`
	})
}

const (
	helper = "/Applications/Homelab Wizard.app/Contents/Library/LoginItems/Homelab Wizard Agent.app/Contents/MacOS/homelab"
	window = "/Applications/Homelab Wizard.app/Contents/MacOS/homelab-wizard"
	fromIt = "gui/501/com.homelab.agent = {\n\tpath = /Applications/Homelab Wizard.app/Contents/Library/LaunchAgents/com.homelab.agent.plist\n\tstate = running\n}"
)

func jobs(states ...string) string {
	var rows []string
	for _, s := range states {
		rows = append(rows, `{"name":"`+private+`","state":"`+s+`","lastFinished":"`+ago(5*time.Hour)+`","errorMessage":"`+private+`"}`)
	}
	return `{"schema":1,"type":"jobs","data":[` + strings.Join(rows, ",") + `]}`
}

// Each check says ok only for what its item asks to see, no for what the item was about, and can't tell for the rest.
func TestChecks(t *testing.T) {
	jobWait = 0
	for _, c := range []struct {
		issue string
		want  State
		words string
		on    func(f *fake)
	}{
		{"0007", CantTell, "didn't say: FileVault, automatic login, after a power cut", func(*fake) {}},
		{"0007", OK, "FileVault on, automatic login off, after a power cut: starts again on", func(f *fake) { f.mac("FileVault is On.", "", " autorestart 1\n") }},
		{"0007", OK, "FileVault off, automatic login on", func(f *fake) { f.mac("FileVault is Off.", private, " autorestart 0\n") }},
		{"0007", CantTell, "didn't say: after a power cut", func(f *fake) { f.mac("FileVault is Off.", private, "") }},

		{"0037", CantTell, "isn't running", func(*fake) {}},
		{"0037", CantTell, "no tailnet address", func(f *fake) { f.runs("couchdb") }},
		{"0037", No, "doesn't answer", func(f *fake) { f.runs("couchdb"); f.Env["TAILSCALE_HOST"] = private }},
		{"0037", No, "200, not 401", func(f *fake) {
			f.runs("couchdb")
			f.Env["TAILSCALE_HOST"] = private
			f.HTTP.Transport = web(func(*http.Request) (int, string) { return 200, private })
		}},
		{"0037", OK, "", func(f *fake) {
			f.runs("couchdb")
			f.Env["TAILSCALE_HOST"] = "mac.example"
			f.HTTP.Transport = web(func(r *http.Request) (int, string) {
				if r.URL.String() != "https://mac.example:5984/" {
					return 200, ""
				}
				return 401, private
			})
		}},

		{"0045", CantTell, "isn't running", func(*fake) {}},
		{"0045", CantTell, "slskd couldn't", func(f *fake) { f.runs("slskd") }},
		{"0045", No, "house's own", func(f *fake) { f.soulseek("192.0.2.1", "192.0.2.1", "") }},
		{"0045", No, "shares files", func(f *fake) { f.soulseek("192.0.2.1", "192.0.2.2", private) }},
		{"0045", CantTell, "this machine couldn't", func(f *fake) { f.soulseek("192.0.2.1", private, "") }},
		{"0045", OK, "", func(f *fake) { f.soulseek("192.0.2.1", "192.0.2.2", "") }},

		{"0046", CantTell, "", func(*fake) {}},
		{"0046", No, "doesn't have", func(f *fake) { f.runs("droppedneedle") }},
		{"0046", No, "can write", func(f *fake) {
			f.apps["droppedneedle"] = docker.Container{Mounts: []docker.Mount{{Source: private, Target: "/music", Writable: true}}}
		}},
		{"0046", OK, "read only", func(f *fake) {
			f.apps["droppedneedle"] = docker.Container{Mounts: []docker.Mount{{Source: private, Target: "/music"}}}
		}},

		{"0055", CantTell, "", func(*fake) {}},
		{"0055", No, "1 of 2", func(f *fake) {
			f.runs("immich-server", "moneymatter-backend")
			f.file("data/storage.json", `{"volumes":[{"app":"immich-pgdata","bytes":9}]}`, 0)
		}},
		{"0055", OK, "1 of 1", func(f *fake) {
			f.runs("immich-server")
			f.file("data/storage.json", `{"volumes":[{"app":"immich-pgdata","bytes":9}]}`, 0)
		}},

		{"0058", CantTell, "Docker", func(f *fake) { f.Up = false }},
		{"0058", CantTell, "no app", func(*fake) {}},
		{"0058", No, "1 of 2", func(f *fake) {
			f.Containers = []docker.Container{{ID: "new", Running: true}, {ID: "old"}, {ID: "a", Running: true, NetworkMode: "container:new"}, {ID: "b", Running: true, NetworkMode: "container:old"}}
		}},
		{"0058", No, "1 of 2 apps are cut off", func(f *fake) { // the VPN restarted after one of them
			f.Containers = []docker.Container{{ID: "vpn", Running: true, StartedAt: now}, {ID: "a", Running: true, StartedAt: now.Add(time.Minute), NetworkMode: "container:vpn"}, {ID: "b", Running: true, StartedAt: now.Add(-time.Hour), NetworkMode: "container:vpn"}}
		}},
		{"0058", OK, "1 apps", func(f *fake) {
			f.Containers = []docker.Container{{ID: "new", Running: true}, {ID: "a", Running: true, NetworkMode: "container:new"}, {ID: "b", NetworkMode: "container:old"}}
		}},

		{"0076", CantTell, "", func(*fake) {}},
		{"0076", CantTell, "", func(f *fake) { f.says(private) }},
		{"0076", OK, "1 old", func(f *fake) {
			f.says(`{"schema":1,"type":"cleanup-plan","data":{"containers":[{"name":"` + private + `"}]}}`)
		}},

		{"0078", CantTell, "isn't running", func(*fake) {}},
		{"0078", CantTell, "didn't list", func(f *fake) { f.runs("crowdsec") }},
		{"0078", CantTell, "couldn't be read", func(f *fake) { f.runs("crowdsec"); f.inside(private) }},
		{"0078", No, "", func(f *fake) {
			f.runs("crowdsec")
			f.inside(`[{"scenario":"protocol error: too_many_args","source":{"ip":"` + private + `"}}]`)
		}},
		{"0078", OK, "", func(f *fake) { f.runs("crowdsec"); f.inside(`[{"scenario":"` + private + `"}]`) }},
		{"0078", OK, "", func(f *fake) { f.runs("crowdsec"); f.inside("null") }},

		{"0109", CantTell, "", func(*fake) {}},
		{"0109", No, "from before", func(f *fake) { f.runs("calibre-web") }},
		{"0109", CantTell, "no copy", func(f *fake) { f.apps["calibre-web"] = docker.Container{Image: "x/calibre-web-automated:1"} }},
		{"0109", OK, "", func(f *fake) {
			f.apps["calibre-web"] = docker.Container{Image: "x/calibre-web-automated:1"}
			f.file("staging/calibre-web-before-automated/app.db", "x", 0)
			f.file("staging/calibre-web-before-automated/metadata.db", "x", 0)
		}},

		{"0116", CantTell, "isn't running", func(*fake) {}},
		{"0116", No, "", func(f *fake) { f.runs("adguard-home") }},
		{"0116", OK, "", func(f *fake) { f.runs("adguard-home"); f.says("every copy kept has the settings: nothing to put back") }},
		{"0116", CantTell, "step of its own", func(f *fake) { f.runs("adguard-home"); f.says("upstream " + private + "\nnothing changed yet") }},

		{"0121", No, "", func(*fake) {}},
		{"0121", CantTell, "", func(f *fake) { f.says("no outside stacks") }},
		{"0121", OK, "", func(f *fake) { f.says("All of " + private + " checks passed.") }},

		{"0122", CantTell, "", func(*fake) {}},
		{"0122", No, "no copy", func(f *fake) { f.runs("pocket-id") }},
		{"0122", No, "50 hours", func(f *fake) { f.runs("pocket-id"); f.file("staging/databases/pocket-id/a.sqlite.gz", "x", 50) }},
		{"0122", OK, "2 copies, the last 6 hours", func(f *fake) {
			f.runs("pocket-id")
			f.file("staging/databases/pocket-id/a.sqlite.gz", "x", 30)
			f.file("staging/databases/pocket-id/b.sqlite.gz", "x", 6)
		}},

		{"0134", CantTell, "", func(*fake) {}},
		{"0134", No, "40 hours", func(f *fake) { f.file("data/problems.json", `{"at":"`+ago(40*time.Hour)+`"}`, 0) }},
		{"0134", OK, "1 apps with a problem, 1 keys", func(f *fake) {
			f.file("data/problems.json", `{"at":"`+ago(2*time.Hour)+`","apps":{"x":[{"text":"`+private+`"}]},"keys":{"K":"`+private+`"}}`, 0)
		}},

		{"0150", CantTell, "Docker", func(f *fake) { f.Up = false }},
		{"0150", CantTell, "0 running, 0 resting", func(*fake) {}},
		{"0150", CantTell, "1 running, 1 resting", func(f *fake) { f.runs("sonarr"); f.file("data/stopped.json", `{"radarr":{"why":"tidy"}}`, 0) }},
		{"0150", OK, "2 resting", func(f *fake) {
			f.file("data/stopped.json", `{"radarr":{"why":"tidy"},"sonarr":{"why":"tidy"},"lidarr":{}}`, 0)
		}},

		{"0151", CantTell, "no app here may sleep", func(*fake) {}},
		{"0151", CantTell, "couldn't be read", func(f *fake) { f.file("data/sleep-off.json", private, 0) }},
		{"0151", CantTell, "2 may sleep, none", func(f *fake) {
			f.file("data/sleep-off.json", `{"apps":["kavita"]}`, 0)
			f.runs("komga", "romm", "kavita")
		}},
		{"0151", OK, "1 of 2 asleep; 3.5 GB", func(f *fake) {
			f.runs("romm")
			f.file("data/stopped.json", `{"komga":{"why":"idle"},"kiwix":{}}`, 0)
			f.Memory = func(context.Context) (uint64, bool) { return 7 << 29, true }
		}},

		{"0177", CantTell, "couldn't be read", func(*fake) {}},
		{"0177", No, "none", func(f *fake) { f.prints("  1 0 /sbin/launchd\n 42 1 " + helper + "\n") }}, // its own
		{"0177", OK, "1 program", func(f *fake) { f.prints("  7 1 " + helper + "\n 42 50 /x/bin/homelab\n 50 1 /bin/bash\n") }},
		{"0177", OK, "1 program", func(f *fake) { f.prints("7 1 " + window + "\n42 7 /x/bin/homelab\n") }}, // its window open
		{"0177", No, "2 programs", func(f *fake) { f.prints("7 1 " + helper + "\n8 1 " + window + "\n") }},
		{"0177", No, "2 programs", func(f *fake) { f.prints("7 1 " + helper + "\n8 1 /x/bin/homelab\n") }},
		{"0177", CantTell, "1 of its own jobs", func(f *fake) { f.prints("7 1 " + window + "\n8 7 /x/bin/homelab\n") }}, // one that stays
		{"0177", OK, "1 program", func(f *fake) { // one that ends, and another that begins
			asked := 0
			f.Run = func(context.Context, string, ...string) ([]byte, error) {
				asked++
				return fmt.Appendf(nil, "7 1 %s\n%d 7 /x/bin/homelab\n", window, 100+asked), nil
			}
		}},

		{"0180", CantTell, "didn't answer", func(*fake) {}},
		{"0180", CantTell, "none", func(f *fake) { f.prints("\n") }},
		{"0180", OK, "", func(f *fake) {
			f.prints("/Applications/Homelab Wizard.app\n/Applications/Homelab Wizard.app/Contents/Homelab Wizard.app\n")
		}},
		{"0180", No, "2 copies", func(f *fake) {
			f.prints("/Applications/Homelab Wizard.app\n/Users/" + private + "/Downloads/Homelab Wizard.app\n")
		}},

		{"0187", CantTell, "", func(*fake) {}},
		{"0187", No, "partway", func(f *fake) { f.Files = func(context.Context) (int, bool, error) { return 0, true, nil } }},
		{"0187", No, "3 changes", func(f *fake) { f.Files = func(context.Context) (int, bool, error) { return 3, false, nil } }},
		{"0187", OK, "", func(f *fake) { f.Files = func(context.Context) (int, bool, error) { return 0, false, nil } }},

		{"0193", CantTell, "isn't running", func(*fake) {}},
		{"0193", CantTell, "didn't list", func(f *fake) { f.runs("duplicati") }},
		{"0193", CantTell, "set up", func(f *fake) { f.runs("duplicati"); f.says(jobs()) }},
		{"0193", No, "1 of 2", func(f *fake) { f.runs("duplicati"); f.says(jobs("ok", "failed")) }},
		{"0193", No, "0 of 1", func(f *fake) { f.runs("duplicati"); f.Now = now.Add(48 * time.Hour); f.says(jobs("ok")) }},
		{"0193", OK, "2 of 2 finished, the oldest 5 hours", func(f *fake) { f.runs("duplicati"); f.says(jobs("ok", "ok")) }},

		{"0370", No, "nothing runs", func(*fake) {}},
		{"0370", No, "old homelab", func(f *fake) {
			f.prints("path = /Users/" + private + "/Library/LaunchAgents/com.homelab.agent.plist\n\tstate = running\n")
		}},
		{"0370", No, "one Homelab Wizard runs, but Login Items", func(f *fake) {
			f.prints("path = /Users/" + private + "/Library/LaunchAgents/com.homelab.agent.plist\n\tstate = running\n\tprogram = /Applications/Homelab Wizard.app/Contents/MacOS/homelab-wizard\n")
		}},
		{"0370", CantTell, "opens at login; when it moved", func(f *fake) {
			f.file("home/Library/Application Support/Homelab Wizard/com.homelab.agent.plist", "job", 0)
			f.prints("path = /Users/" + private + "/x\n\tstate = running\n\tprogram = /Applications/Homelab Wizard.app/Contents/MacOS/homelab-wizard\n")
		}},
		{"0370", No, "hasn't tried to move it over", func(f *fake) { f.old("") }},
		{"0370", No, "Homelab Wizard is off in Login Items", func(f *fake) { f.old("waiting for approval: the launchd job again") }},
		{"0370", No, "macOS refused it", func(f *fake) { f.old("Operation not permitted " + private + ": the launchd job again") }},
		{"0370", No, "macOS didn't turn", func(f *fake) { f.old("not enabled: the launchd job again") }},
		{"0370", No, "couldn't be stopped", func(f *fake) { f.old("the launchd job stays: " + private) }},
		{"0370", No, "came back", func(f *fake) { f.old("registered") }},
		{"0370", No, "failed", func(f *fake) { f.old(private) }},
		{"0370", No, "doesn't run", func(f *fake) { f.prints(strings.Replace(fromIt, "running", "not running", 1)) }},
		{"0370", CantTell, "own; when it moved", func(f *fake) { f.prints(fromIt) }},

		{"0196", No, "", func(*fake) {}},
		{"0196", CantTell, "", func(f *fake) { f.says("nothing to check") }},
		{"0196", OK, "", func(f *fake) { f.says("every running app opens at its own https address") }},

		{"0200", CantTell, "isn't running", func(*fake) {}},
		{"0200", CantTell, "looked through", func(f *fake) { f.runs("slskd") }},
		{"0200", No, "", func(f *fake) {
			f.runs("slskd")
			f.file("data/media-needs.json", `[{"name":"soulseek","path":"`+private+`"}]`, 0)
		}},
		{"0200", CantTell, "couldn't be seen", func(f *fake) { f.runs("slskd"); f.file("data/media-needs.json", `[{"name":"`+private+`"}]`, 0) }},
		{"0200", OK, "", func(f *fake) {
			f.runs("slskd")
			f.file("data/media-needs.json", `[]`, 0)
			f.file("downloads/soulseek/x", "", 0)
			f.Env["DOWNLOADS_ROOT"] = filepath.Join(f.Root, "downloads")
		}},

		{"0201", CantTell, "", func(*fake) {}},
		{"0201", No, "never", func(f *fake) { f.Env["SIMPLEFIN_ACCESS_SECRET"] = private }},
		{"0201", No, "turned away", func(f *fake) {
			f.Env["SIMPLEFIN_ACCESS_SECRET"] = private
			f.file("data/finance-bank.json", `{"refused":true}`, 0)
		}},
		{"0201", No, "49 hours", func(f *fake) {
			f.Env["SIMPLEFIN_ACCESS_SECRET"] = private
			f.file("data/finance-bank.json", `{"last":"`+ago(49*time.Hour)+`"}`, 0)
		}},
		{"0201", OK, "3 hours", func(f *fake) {
			f.Env["SIMPLEFIN_ACCESS_SECRET"] = private
			f.file("data/finance-bank.json", `{"last":"`+ago(3*time.Hour)+`","problem":"`+private+`"}`, 0)
		}},

		{"0238", CantTell, "", func(*fake) {}},
		{"0238", No, "", func(f *fake) { f.file("data/media-needs.json", `[{"path":"/x/recycle/`+private+`"}]`, 0) }},
		{"0238", OK, "", func(f *fake) { f.file("data/media-needs.json", `[{"path":"/x/`+private+`"}]`, 0) }},

		{"0246", CantTell, "", func(*fake) {}},
		{"0246", No, "none in the last 96", func(f *fake) {
			f.file("data/music-guard.json", `{"last":"`+ago(96*time.Hour)+`","songs":{"`+private+`":{}}}`, 0)
		}},
		{"0246", OK, "2 songs read, 1 to look at", func(f *fake) {
			f.file("data/music-guard.json", `{"last":"`+ago(time.Hour)+`","songs":{"`+private+`":{},"b":{"bad":"unreadable"}}}`, 0)
		}},

		{"0295", CantTell, "0 films", func(*fake) {}},
		{"0295", OK, "2 films and 1 shows", func(f *fake) {
			f.file("home/.homelab-media/genres-movies.json", `{"`+private+`":"Drama","b":"Crime"}`, 0)
			f.file("home/.homelab-media/genres-tv.json", `{"`+private+`":"Drama"}`, 0)
		}},

		{"0306", CantTell, "off", func(*fake) {}},
		{"0306", CantTell, "1 being tried again", func(f *fake) {
			f.file("data/links-best.json", `{"on":true,"round":99,"titles":{"film-1":{"name":"`+private+`","never":1}}}`, 0)
		}},
		{"0306", OK, "2 arrived lately, 1 of them better", func(f *fake) {
			f.file("data/links-best.json", `{"on":true,"round":99,"done":[{"name":"`+private+`","better":true},{"name":"b"}]}`, 0)
		}},

		{"0311", CantTell, "isn't running", func(*fake) {}},
		{"0311", CantTell, "didn't say", func(f *fake) { f.runs("seerr") }},
		{"0311", CantTell, "nothing was asked", func(f *fake) { f.asked(0, 0) }},
		{"0311", No, "none of 2", func(f *fake) { f.asked(2, 0, 1, 1) }},
		{"0311", CantTell, "3 of 5 arrived, 1 waiting over a day", func(f *fake) { f.asked(5, 3, 2, 60) }},
		{"0311", OK, "3 of 4 arrived, 1 on the way", func(f *fake) { f.asked(4, 3, 2) }},
		{"0311", OK, "3 of 3 arrived", func(f *fake) { f.counted(`{"total":3,"available":1,"completed":2,"processing":0}`) }},
		{"0311", CantTell, "doesn't say how many of 2", func(f *fake) { f.counted(`{"total":2,"available":0,"processing":0}`) }},

		{"0312", CantTell, "off", func(*fake) {}},
		{"0312", No, "1 sent several times", func(f *fake) {
			f.file("data/links-best.json", `{"on":true,"round":99,"titles":{"film-1":{"name":"`+private+`","sent":["x"],"never":3}}}`, 0)
		}},
		{"0312", No, "key", func(f *fake) {
			f.file("data/links-best.json", `{"on":true}`, 0)
			f.file("data/links-stuck.json", `{"refused":true}`, 0)
		}},
		{"0312", OK, "by itself 4 hours", func(f *fake) {
			f.file("data/links-best.json", `{"on":true}`, 0)
			f.file("data/links-stuck.json", `{"restarted":"`+ago(4*time.Hour)+`"}`, 0)
		}},
		{"0312", OK, "no restart", func(f *fake) { f.file("data/links-best.json", `{"on":true}`, 0) }},

		{"0318", CantTell, "isn't running", func(*fake) {}},
		{"0318", CantTell, "can't be read", func(f *fake) { f.checksLinks("") }},
		{"0318", No, "protected: no", func(f *fake) { f.checksLinks(`{"strm":{"secret":"` + private + `"}}`) }},
		{"0318", OK, "protected: yes", func(f *fake) { f.checksLinks(`{"enable_webdav_auth":true,"strm":{"secret":"` + private + `"}}`) }},
		{"0318", No, "no, 3 links are of an old kind", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":false}`)
			f.file("data/links-signed.json", `{"wait":"kind","left":3}`, 0)
		}},
		{"0318", No, "no, 1 link is of an old kind", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":false}`)
			f.file("data/links-signed.json", `{"wait":"kind","left":1}`, 0)
		}},
		{"0318", No, "no, 2 links open at an address the homelab doesn't know", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":false}`)
			f.file("data/links-signed.json", `{"wait":"unknown","left":2}`, 0)
		}},
		{"0318", No, "no, waiting for Jellyfin, 2 left", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":false}`)
			f.file("data/links-signed.json", `{"wait":"jellyfin","left":2}`, 0)
		}},
		{"0318", No, "no, waiting for the drive", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":false}`)
			f.file("data/links-signed.json", `{"wait":"drive"}`, 0)
		}},
		{"0318", No, "no, waiting until nothing plays", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":false}`)
			f.file("data/links-signed.json", `{"wait":"playing"}`, 0)
		}},
		{"0318", No, "a link didn't play", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":false}`)
			f.file("data/links-signed.json", `{"wait":"tomorrow"}`, 0)
		}},
		{"0318", No, "yes, but 2 links can't be written", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":true}`)
			f.file("data/links-signed.json", `{"wait":"write","left":2}`, 0)
		}},
		{"0318", OK, "protected: yes", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":true}`)
			f.file("data/links-signed.json", `{"wait":"jellyfin"}`, 0)
		}},
		{"0318", No, "yes, but links open at the old address, 1481 left: no film opens", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":true}`)
			f.file("data/links-address.json", `{"address":"`+private+`","wait":"address","left":1481}`, 0)
		}},
		{"0318", No, "old address, waiting for the drive", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":true}`)
			f.file("data/links-address.json", `{"wait":"drive"}`, 0)
		}},
		{"0318", No, "2 left that can't be written", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":true}`)
			f.file("data/links-address.json", `{"wait":"write","left":2}`, 0)
		}},
		{"0318", OK, "protected: yes", func(f *fake) {
			f.checksLinks(`{"enable_webdav_auth":true}`)
			f.file("data/links-address.json", `{"address":"`+private+`","done":"2026-12-31T00:00:00Z","moved":9}`, 0)
		}},

		{"0315", CantTell, "isn't running", func(*fake) {}},
		{"0315", CantTell, "Decypharr didn't say", func(f *fake) { f.runs("decypharr") }},
		{"0315", No, "2 broken over a day, 1 still listed", func(f *fake) { f.broken("AA", "AA", "CC", "DD") }},
		{"0315", OK, "2 broken over a day, none", func(f *fake) { f.broken("CC", "DD") }},
		{"0315", CantTell, "2 broken over a day; Sonarr", func(f *fake) { f.broken(); delete(f.apps, "sonarr") }},
		{"0315", CantTell, "2 broken over a day; asleep: Sonarr", func(f *fake) {
			f.broken()
			delete(f.apps, "sonarr")
			f.tidy(media.Record{ArrResting: true, ArrStopped: []string{"sonarr"}})
		}},
		{"0315", CantTell, "1 broken over a day; asleep: Sonarr", func(f *fake) {
			f.broken()
			delete(f.apps, "sonarr")
			f.tidy(media.Record{ArrResting: true, ArrStopped: []string{"sonarr"}, NoAppLists: []string{"aa"}})
		}},
		{"0315", OK, "2 broken over a day, none", func(f *fake) {
			f.broken()
			delete(f.apps, "sonarr")
			f.tidy(media.Record{ArrResting: true, ArrStopped: []string{"sonarr"}, NoAppLists: []string{"aa", "bb"}})
		}},
		{"0315", CantTell, "no answer from Sonarr", func(f *fake) { f.broken(); f.file("sonarr/config.xml", "", 0) }},

		{"0313", CantTell, "", func(*fake) {}},
		{"0313", No, "72 hours", func(f *fake) { f.file("data/links-check.json", `{"checkedAt":"`+ago(72*time.Hour)+`","playing":9}`, 0) }},
		{"0313", No, "no link", func(f *fake) { f.file("data/links-check.json", `{"checkedAt":"`+ago(4*time.Hour)+`"}`, 0) }},
		{"0313", OK, "9 play, 2 broken, checked 4 hours", func(f *fake) {
			f.file("data/links-check.json", `{"checkedAt":"`+ago(4*time.Hour)+`","playing":9,"broken":2,"gone":["`+private+`"]}`, 0)
		}},
	} {
		t.Run(c.issue+" "+string(c.want)+" "+c.words, func(t *testing.T) {
			f := newFake(t)
			c.on(f)
			before := tree(t, f.Root)
			r := byIssue(t, c.issue).Look(context.Background(), f.Machine)
			if r.State != c.want || !strings.Contains(r.Words, c.words) {
				t.Errorf("%s %q, want %s with %q", r.State, r.Words, c.want, c.words)
			}
			if strings.Contains(r.Words, private) || r.Words == "" {
				t.Errorf("says something private, or nothing: %q", r.Words)
			}
			if after := tree(t, f.Root); after != before {
				t.Errorf("it changed a file:\n%s\nwas\n%s", after, before)
			}
		})
	}
}

func byIssue(t *testing.T, issue string) Check {
	t.Helper()
	for _, c := range Checks {
		if c.Issue == issue {
			return c
		}
	}
	t.Fatalf("no check for %s", issue)
	return Check{}
}

// tree is every file under dir, with its size and time.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	if err := filepath.Walk(dir, func(p string, st os.FileInfo, err error) error {
		if err == nil {
			fmt.Fprintln(&b, p, st.Size(), st.ModTime().UnixNano())
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// The certificate's days come from the one the proxy serves for the domain.
func TestCertificate(t *testing.T) {
	s := httptest.NewTLSServer(http.NotFoundHandler())
	defer s.Close()
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	was := proxyTLS
	defer func() { proxyTLS = was }()
	proxyTLS = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}

	f := newFake(t)
	if r := certificateRenewed(context.Background(), f.Machine); r.State != CantTell {
		t.Errorf("with no domain: %v", r)
	}
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	f.Env["NPM_HTTPS_PORT"] = port
	f.Env["HOMELAB_DOMAIN"] = "other.test" // not in the test server's certificate
	if r := certificateRenewed(context.Background(), f.Machine); r.State != No {
		t.Errorf("another name's certificate: %v", r)
	}
	f.Env["HOMELAB_DOMAIN"] = "example.com" // npm.example.com is, as *.example.com or not
	if s.Certificate().VerifyHostname("npm.example.com") != nil {
		t.Skip("this Go's test certificate has no name under example.com")
	}
	end := s.Certificate().NotAfter
	for days, want := range map[int]State{80: OK, 10: No} {
		f.Now = end.Add(-time.Duration(days)*24*time.Hour - time.Minute)
		if r := certificateRenewed(context.Background(), f.Machine); r.State != want || r.Words != fmt.Sprintf("%d days left", days) {
			t.Errorf("%d days before its end: %v", days, r)
		}
	}
}

// Every check has its own item, in order; the answers keep that order, a line each, and one that breaks spoils no other.
func TestRunAndWrite(t *testing.T) {
	for i, c := range Checks {
		if !regexp.MustCompile(`^\d{4}$`).MatchString(c.Issue) || i > 0 && c.Issue <= Checks[i-1].Issue {
			t.Errorf("check %d is %q: a number, each after the one before", i, c.Issue)
		}
	}
	answers := Run(context.Background(), newFake(t).Machine, []Check{
		{"0001", func(context.Context, *Machine) Result { return ok("fine") }},
		{"0002", func(context.Context, *Machine) Result { panic(private) }},
		{"0003", func(context.Context, *Machine) Result { return no("%d wrong", 2) }},
	})
	var out bytes.Buffer
	Write(&out, answers)
	want := "ISSUE-0001  ok          fine\nISSUE-0002  can't tell  the check itself broke\nISSUE-0003  no          2 wrong\n3 checks: 1 ok, 1 no, 1 can't tell\n"
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
}

// On a machine where every read fails, nothing passes.
func TestNothingPassesUnread(t *testing.T) {
	f := newFake(t)
	f.Up = false
	for _, a := range Run(context.Background(), f.Machine, Checks) {
		if a.State == OK {
			t.Errorf("ISSUE-%s passed with nothing to read: %s", a.Issue, a.Words)
		}
	}
}
