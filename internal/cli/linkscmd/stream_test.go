package linkscmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/stream"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Play without Decypharr: turned on it stays on only when it answers where the household's players ask, and turned off
// only when no link needs it. What fails leaves it off, its job and its address gone.
func TestStreamIsOnOnlyWhereItWorks(t *testing.T) {
	up, there, docker0 := streamUp, streamThere, ProxyReach()
	t.Cleanup(func() { streamUp, streamThere = up, there })
	streamUp, streamThere = time.Second, time.Second

	media := t.TempDir()
	film := filepath.Join(media, "Heat (1995)", "Heat (1995).strm")
	if err := os.MkdirAll(filepath.Dir(film), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(address string) {
		t.Helper()
		if err := os.WriteFile(film, []byte(address+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const decypharrs = "https://decypharr.example.com/stream/" + hash + "/f/Heat.mkv?s=sig"
	write(decypharrs)
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true,
			Project: "homelab_media_automation", Service: "radarr", Mounts: []docker.Mount{{Type: "bind", Source: media, Target: "/movies"}}},
	})
	free, err := net.Listen("tcp", net.JoinHostPort(docker0, "0"))
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(free.Addr().(*net.TCPAddr).Port)
	root, _ := clitest.RepoCopy(t, "STREAM_PORT="+port)
	var out bytes.Buffer
	base, err := cli.New(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}

	// The job, as the setting says; starts says whether it can.
	var srv *http.Server
	starts, answer, addressed := true, "ok\n", 0
	var noAddress error
	h := &Cmd{Homelab: base, Addresses: func(context.Context) error { addressed++; return noAddress }}
	h.Jobs = func() error {
		if srv != nil {
			_ = srv.Close()
			srv = nil
		}
		if !StreamOn(h.EnvMap()) || !starts {
			return nil
		}
		l, err := net.Listen("tcp", net.JoinHostPort(docker0, port))
		if err != nil {
			return err
		}
		srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, answer) })}
		go srv.Serve(l)
		return nil
	}
	t.Cleanup(func() { starts = false; _ = h.Jobs() })
	set := func(k, v string) {
		t.Helper()
		if err := h.SetEnv(k, v); err != nil {
			t.Fatal(err)
		}
	}
	turn := func(args ...string) error {
		out.Reset()
		return h.Links(t.Context(), append([]string{"stream"}, args...))
	}
	status := func() links.Player {
		t.Helper()
		h.UI.JSON = true
		defer func() { h.UI.JSON = false }()
		if err := turn(); err != nil {
			t.Fatal(err)
		}
		var line struct{ Data links.Player }
		if err := json.Unmarshal(out.Bytes(), &line); err != nil {
			t.Fatalf("%v: %s", err, out.String())
		}
		return line.Data
	}
	isOff := func(when string) {
		t.Helper()
		if d := status(); d.On || d.Running || d.Address != "" || srv != nil {
			t.Errorf("%s: %+v, its job there: %v", when, d, srv != nil)
		}
	}
	refused := func(err error, says string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("want %q, got %v", says, err)
		}
	}

	if d := status(); d.Able {
		t.Error("it can be turned on without TorBox's key")
	}
	refused(turn("--on", "--apply"), "no TorBox key")
	set("TORBOX_API_KEY", "made-up-key")
	if d := status(); !d.Able || d.On {
		t.Errorf("with the key: %+v", d)
	}
	refused(turn("--on", "--off"), "at a time")
	refused(turn("--on", "--apply"), "another program has port "+port)
	free.Close()

	if err := turn("--on"); !errors.Is(err, cli.ErrPreview) {
		t.Errorf("a preview: %v", err)
	}
	isOff("after a preview")
	if h.EnvMap()["STREAM_SECRET"] != "" {
		t.Error("a preview made the secret")
	}

	starts = false
	refused(turn("--on", "--apply"), "didn't start")
	isOff("when it doesn't start")
	starts, answer = true, "a sign-in page"
	refused(turn("--on", "--apply"), "didn't start")
	isOff("when something else answers")
	answer = "ok\n"

	// A household address that leads nowhere, and one that can't be made.
	set("HOMELAB_DOMAIN", "homelab.invalid")
	addressed = 0
	refused(turn("--on", "--apply"), "can't be reached at the household's address. It is off again")
	isOff("when the proxy doesn't lead to it")
	if addressed != 2 {
		t.Errorf("its address was asked for and taken away %d times, want 2", addressed)
	}
	noAddress = errors.New("the proxy is away")
	refused(turn("--on", "--apply"), "the proxy is away")
	isOff("without an address")
	noAddress = nil
	set("HOMELAB_DOMAIN", "")

	secret := h.EnvMap()["STREAM_SECRET"]
	if err := turn("--on", "--apply"); err != nil {
		t.Fatal(err)
	}
	if got := h.EnvMap()["STREAM_SECRET"]; got != secret || len(got) < 32 {
		t.Errorf("the secret is %d long and was made again: %v", len(got), got != secret)
	}
	if strings.Contains(out.String(), secret) || strings.Contains(out.String(), "made-up-key") {
		t.Error("a secret was printed")
	}
	want := links.Player{On: true, Running: true, Able: true, With: 1, Address: "http://" + net.JoinHostPort(docker0, port)}
	if d := status(); d != want {
		t.Errorf("on: %+v, want %+v", d, want)
	}
	if err := turn("--on", "--apply"); err != nil || !strings.Contains(out.String(), "Already on") {
		t.Errorf("again: %v, %s", err, out.String())
	}

	// Turning it on moved no link.
	if b, err := os.ReadFile(film); err != nil || string(b) != decypharrs+"\n" {
		t.Errorf("the library's link reads %q, %v", b, err)
	}

	// A link it plays keeps it on, by whichever address; so does a library that can't be read.
	write(stream.Address("https://before.example.com", hash, "Heat.mkv", secret))
	if d := status(); d.Links != 1 {
		t.Errorf("one link is its own: %+v", d)
	}
	refused(turn("--off", "--apply"), "1 of your links play only through it")

	// The secret changed, or gone: a link at its address is its own all the same, and --off can't be sure of the rest.
	write(stream.Address(want.Address, hash, "Heat.mkv", "the-secret-before"))
	if d := status(); d.Links != 1 || d.Lost != 1 {
		t.Errorf("signed with an earlier secret: %+v", d)
	}
	refused(turn("--off", "--apply"), "1 of them are signed with another STREAM_SECRET")
	set("STREAM_SECRET", "")
	if d := status(); d.Links != 1 || d.Lost != 1 {
		t.Errorf("without a secret: %+v", d)
	}
	refused(turn("--off", "--apply"), "has lost STREAM_SECRET")
	write(decypharrs)
	refused(turn("--off", "--apply"), "has lost STREAM_SECRET") // one at an earlier address can't be told
	set("STREAM_SECRET", secret)
	if d := status(); d.Links != 0 || d.Lost != 0 {
		t.Errorf("Decypharr's alone: %+v", d)
	}

	// One that a round is just writing keeps it on too: it waits for it, and counts again.
	if err := changeMoving(root, func(r *moving) bool { *r = moving{On: true, Busy: time.Now()}; return true }); err != nil {
		t.Fatal(err)
	}
	wrote := make(chan error, 1)
	go func() {
		for loadMoving(root).On {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(time.Second)
		err := os.WriteFile(film, []byte(stream.Address(want.Address, hash, "Heat.mkv", secret)+"\n"), 0o644)
		wrote <- errors.Join(err, changeMoving(root, func(r *moving) bool { r.Busy = time.Time{}; return true }))
	}()
	refused(turn("--off", "--apply"), "1 of your links play only through it")
	if err := <-wrote; err != nil || loadMoving(root).On {
		t.Errorf("%v; still moving: %v", err, loadMoving(root).On)
	}
	write(decypharrs)

	// The drive away, its folder reads as empty: no proof that no link needs it.
	if err := links.SaveReport(links.CheckPath(root), links.Report{CheckedAt: time.Now(), Links: 1, Playing: 1}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(film); err != nil {
		t.Fatal(err)
	}
	refused(turn("--off", "--apply"), "can't be counted: the library can't be read")
	if err := h.streamSwitch(t.Context(), nil); err == nil {
		t.Error("its links are said to be none while the drive is away")
	}
	if !StreamOn(h.EnvMap()) || srv == nil {
		t.Error("it was turned off all the same")
	}
}

// With no link of its own it turns off: the job and the address go.
func TestStreamTurnsOff(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "STREAM=on", "STREAM_SECRET=made-up-secret")
	base, err := cli.New(&ui.UI{Out: io.Discard}, root)
	if err != nil {
		t.Fatal(err)
	}
	var did []string
	h := &Cmd{Homelab: base}
	h.Jobs = func() error { did = append(did, "job "+h.EnvMap()["STREAM"]); return nil }
	h.Addresses = func(context.Context) error { did = append(did, "address "+h.EnvMap()["STREAM"]); return nil }
	if err := h.Links(t.Context(), []string{"stream", "--off"}); !errors.Is(err, cli.ErrPreview) || len(did) != 0 {
		t.Errorf("a preview: %v, %v", err, did)
	}
	if err := h.Links(t.Context(), []string{"stream", "--off", "--apply"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(did, ", "); got != "job off, address off" {
		t.Errorf("it did: %s", got)
	}
	if err := h.Links(t.Context(), []string{"stream", "--off", "--apply"}); err != nil || len(did) != 2 {
		t.Errorf("again: %v, %v", err, did)
	}
}

// A homelab updated while the player's port was Kiwix's has that in .env: turned on for the first time, it takes its
// own. One that has been on keeps the port it is known at.
func TestStreamLeavesKiwixItsPort(t *testing.T) {
	up := streamUp
	t.Cleanup(func() { streamUp = up })
	streamUp = time.Millisecond
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"}})
	for _, c := range []struct{ secret, want string }{{"", strconv.Itoa(StreamPort)}, {"made-up-secret", "8098"}} {
		root, _ := clitest.RepoCopy(t, "TORBOX_API_KEY=made-up-key", "STREAM_PORT=8098", "STREAM_SECRET="+c.secret)
		base, err := cli.New(&ui.UI{Out: io.Discard}, root)
		if err != nil {
			t.Fatal(err)
		}
		at := ""
		h := &Cmd{Homelab: base, Addresses: func(context.Context) error { return nil }}
		h.Jobs = func() error {
			if env := h.EnvMap(); StreamOn(env) {
				at = env["STREAM_PORT"]
			}
			return nil
		}
		if err := h.Links(t.Context(), []string{"stream", "--on"}); !errors.Is(err, cli.ErrPreview) || h.EnvMap()["STREAM_PORT"] != "8098" {
			t.Errorf("a preview: %v, port %s", err, h.EnvMap()["STREAM_PORT"])
		}
		if err := h.Links(t.Context(), []string{"stream", "--on", "--apply"}); err == nil || at != c.want {
			t.Errorf("secret %q: its job started on %q, want %s (%v)", c.secret, at, c.want, err)
		}
	}
}
