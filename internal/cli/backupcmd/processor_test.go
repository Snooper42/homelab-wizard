package backupcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// The apps are named by the platform lines of the compose files, their
// databases' too, and an image built for this processor is not.
func TestMadeForAnother(t *testing.T) {
	c, err := catalog.Load(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"moneymatter-frontend", "dawarich", "mealie", "dawarich", "dawarich-db", "gone"}
	for _, x := range []struct {
		name, engine, set, want, platform string
	}{
		{"Apple Silicon", "aarch64", "", "Dawarich, MoneyMatter", "amd64"},
		{"Intel", "x86_64", "", "", ""},
		{"Intel, with images built for ARM", "x86_64", "linux/arm64", "MoneyMatter", "arm64"},
	} {
		names, platform := madeForAnother(c, ids, map[string]string{"MONEYMATTER_PLATFORM": x.set}, x.engine)
		if got := strings.Join(names, ", "); got != x.want || platform != x.platform {
			t.Errorf("%s: %q for %q, want %q for %q", x.name, got, platform, x.want, x.platform)
		}
	}
}

func TestCannotRun(t *testing.T) {
	was := binfmt
	defer func() { binfmt = was }()
	const amd64 = "enabled\ninterpreter /usr/bin/qemu-x86_64\nflags: OCF\noffset 0\nmagic 7f454c4602010100000000000000000002003e00\nmask fffffffffffefe00fffffffffffffffffeffffff\n"
	const riscv = "enabled\ninterpreter /usr/bin/qemu-riscv64\nflags: \noffset 0\nmagic 7f454c460201010000000000000000000200f300\n"
	linux := docker.Info{OperatingSystem: "Debian GNU/Linux 13", Architecture: "aarch64"}
	if linux.Runtime() != "Docker Engine" {
		t.Skip("Docker's own engine is told from the others only on Linux")
	}
	for _, x := range []struct {
		name  string
		files map[string]string
		info  docker.Info
		want  bool
	}{
		{"nothing runs them", map[string]string{"status": "enabled\n"}, linux, true},
		{"only another processor's", map[string]string{"status": "enabled\n", "qemu-riscv64": riscv}, linux, true},
		{"turned on", map[string]string{"status": "enabled\n", "qemu-x86_64": amd64}, linux, false},
		{"there, but off", map[string]string{"status": "enabled\n", "qemu-x86_64": strings.Replace(amd64, "enabled", "disabled", 1)}, linux, true},
		{"all off", map[string]string{"status": "disabled\n", "qemu-x86_64": amd64}, linux, true},
		{"Linux doesn't say", nil, linux, false},
		{"Docker Desktop brings its own", map[string]string{"status": "enabled\n"}, docker.Info{OperatingSystem: "Docker Desktop", Architecture: "aarch64"}, false},
	} {
		binfmt = t.TempDir()
		for name, body := range x.files {
			if err := os.WriteFile(filepath.Join(binfmt, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := cannotRun(x.info, "amd64"); got != x.want {
			t.Errorf("%s: %v, want %v", x.name, got, x.want)
		}
	}
}
