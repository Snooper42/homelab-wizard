// Package clitest is what the homelab commands' tests share (internal/cli and
// cmd/homelab): a throwaway homelab with the real compose files, the catalog,
// and stand-ins for docker, the internet's DNS and the machine's ports.
package clitest

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// FreePorts reports every host port as free, so end-to-end plans are the
// same on any machine (CI runners hold port 53 and refuse 80 and 443).
type FreePorts struct{}

func (FreePorts) Free(string, int, string) bool { return true }

// FakeDocker puts a `docker` on PATH that serves the given containers,
// keeps networks in a folder, answers pg_dumpall, and records every call
// (fakeDockerMain, in fakebin_test.go).
func FakeDocker(t *testing.T, ctrs []docker.FakeContainer) (callsLog string) {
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
	t.Setenv(FakeBinDir, dir)
	InstallFake(t, dir, "docker")
	return filepath.Join(dir, "calls.log")
}

// AfterStop has the fake machine's containers be these from the first stop
// on (FAKE_ON_STOP), and AfterUp from the first Compose up (FAKE_AFTER_UP).
func AfterStop(t *testing.T, ctrs []docker.FakeContainer) {
	t.Helper()
	t.Setenv("FAKE_ON_STOP", listing(t, ctrs)+">"+filepath.Join(os.Getenv(FakeBinDir), "inspect.json"))
}

func AfterUp(t *testing.T, ctrs []docker.FakeContainer) {
	t.Helper()
	t.Setenv("FAKE_AFTER_UP", listing(t, ctrs))
}

func listing(t *testing.T, ctrs []docker.FakeContainer) string {
	t.Helper()
	data, _ := (&docker.FakeRunner{Containers: ctrs}).Output(context.Background(), "docker", "inspect")
	p := filepath.Join(t.TempDir(), "containers.json")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// RepoDir is the repository's folder, three up from this one (internal/cli/clitest).
func RepoDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// RepoCopy makes a throwaway homelab with the real compose files, an .env
// built from the given lines, and a mounted "media drive".
func RepoCopy(t *testing.T, env ...string) (root, media string) {
	t.Helper()
	src := RepoDir()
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

func ReadCalls(t *testing.T, path string) string {
	t.Helper()
	data, _ := os.ReadFile(path)
	return string(data)
}

func CatalogOf(t *testing.T) *catalog.Catalog {
	t.Helper()
	c, err := catalog.Load(RepoDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// FakePublicLookup answers as the internet's DNS would from FAKE_PUBLIC_DNS
// (host=ip,ip;host=ip); any other name does not exist.
func FakePublicLookup(_ context.Context, host string) ([]string, error) {
	for _, e := range strings.Split(os.Getenv("FAKE_PUBLIC_DNS"), ";") {
		if name, addrs, ok := strings.Cut(e, "="); ok && strings.EqualFold(name, host) {
			return strings.Split(addrs, ","), nil
		}
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}
