package main

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// freePorts reports every host port as free, so end-to-end plans are the
// same on any machine (CI runners hold port 53 and refuse 80 and 443).
type freePorts struct{}

func (freePorts) Free(string, int, string) bool { return true }

func TestMain(m *testing.M) {
	if asFakeCommand() {
		return
	}
	newProber = func() ports.Prober { return freePorts{} }
	desktopNotify = func(context.Context, string, string) error { return nil }
	installJobs = func(context.Context, *homelab) error { return nil }
	releases.API = "http://127.0.0.1:1" // never GitHub
	// The internet's DNS, never 1.1.1.1: every name is unknown unless
	// FAKE_PUBLIC_DNS says otherwise (host=ip,ip;host=ip), which commands
	// this binary starts inherit.
	publicLookup = fakePublicLookup
	// The tests' stand-in docker answers every read, never a real engine's
	// socket (a CI runner has one); the commands they start inherit it.
	os.Setenv("DOCKER_API", "off")
	// The stand-ins this binary starts (docker, the CLI) are this test binary again. Under -race each one waits a
	// second as it exits, the race runtime's default (atexit_sleep_ms), which was most of the package's time (an
	// hour and more, at about a second a docker call). A race in one is still reported as it happens.
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	// A command that runs another through this binary (upgrade's up, the
	// phone's actions) gets the test binary: with this set, it answers as
	// the CLI.
	if os.Getenv(asCLI) == "1" {
		os.Exit(run(context.Background(), ui.New(), os.Args[1:]))
	}
	os.Exit(m.Run())
}

// asCLI makes this test binary answer as the homelab CLI (TestMain).
const asCLI = "HOMELAB_TEST_AS_CLI"

// fakeDocker puts a `docker` on PATH that serves the given containers,
// keeps networks in a folder, answers pg_dumpall, and records every call
// (fakeDockerMain, in fakebin_test.go).
func fakeDocker(t *testing.T, ctrs []docker.FakeContainer) (callsLog string) {
	t.Helper()
	dir := t.TempDir()
	fake := &docker.FakeRunner{Containers: ctrs}
	ids, _ := fake.Output(context.Background(), "docker", "ps")
	inspect, _ := fake.Output(context.Background(), "docker", "inspect")
	info, _ := fake.Output(context.Background(), "docker", "info")
	for name, data := range map[string][]byte{"ids.txt": ids, "inspect.json": inspect, "info.json": info} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(fakeBinDir, dir)
	installFake(t, dir, "docker")
	return filepath.Join(dir, "calls.log")
}

func repoDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// repoCopy makes a throwaway homelab with the real compose files, an .env
// built from the given lines, and a mounted "media drive".
func repoCopy(t *testing.T, env ...string) (root, media string) {
	t.Helper()
	src := repoDir()
	root, media = t.TempDir(), t.TempDir()
	files, _ := filepath.Glob(filepath.Join(src, "stacks", "*", "compose.yaml"))
	parts, _ := filepath.Glob(filepath.Join(src, "compose", "*.yaml"))
	files = append(files, parts...)
	files = append(files, filepath.Join(src, "compose.yaml"), filepath.Join(src, ".env.example"), filepath.Join(src, "VERSION"), filepath.Join(src, "config", "crowdsec", "acquis.yaml"), filepath.Join(src, "config", "kiwix", "library.xml"), filepath.Join(src, "config", "frigate", "config.yml"))
	for _, f := range files {
		rel, _ := filepath.Rel(src, f)
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		if err := os.WriteFile(filepath.Join(root, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env = append([]string{"MEDIA_ROOT=" + media, "IMMICH_UPLOAD_LOCATION=" + filepath.Join(media, "photos"), "DOWNLOADS_ROOT=" + filepath.Join(media, "downloads"), "BACKUP_DESTINATION=" + t.TempDir()}, env...)
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(strings.Join(env, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, media
}

func homelabCmd(t *testing.T, root, input string, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	u := &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader(input))}
	code := run(context.Background(), u, append([]string{"--root", root}, args...))
	return out.String(), code
}

func readCalls(t *testing.T, path string) string {
	t.Helper()
	data, _ := os.ReadFile(path)
	return string(data)
}

func TestValidateAndUsage(t *testing.T) {
	root := repoDir()
	if out, code := homelabCmd(t, root, "", "validate"); code != 0 {
		t.Fatalf("validate failed:\n%s", out)
	}
	if out, code := homelabCmd(t, root, "", "frobnicate"); code != 2 || !strings.Contains(out, "unknown command") {
		t.Fatalf("unknown command: %d %s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "apps", "--category", "media-automation"); code != 0 || !strings.Contains(out, "sonarr") || strings.Contains(out, "jellyfin") {
		t.Fatalf("apps --category media-automation:\n%s", out)
	}
}

func catalogOf(t *testing.T) *catalog.Catalog {
	t.Helper()
	c, err := catalog.Load(repoDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// fakePublicLookup answers as the internet's DNS would from FAKE_PUBLIC_DNS
// (host=ip,ip;host=ip); any other name does not exist.
func fakePublicLookup(_ context.Context, host string) ([]string, error) {
	for _, e := range strings.Split(os.Getenv("FAKE_PUBLIC_DNS"), ";") {
		if name, addrs, ok := strings.Cut(e, "="); ok && strings.EqualFold(name, host) {
			return strings.Split(addrs, ","), nil
		}
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}
