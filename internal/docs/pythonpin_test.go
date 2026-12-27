package docs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The nightly run's look at Library's built-in Python (scripts/python-pin.sh): behind is told from up to date, and
// anything it couldn't find out is neither.
func TestPythonPinSaysOnlyWhatItLookedUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a bash script, run on GitHub's Linux only")
	}
	const arm, intel = "aarch64-apple-darwin", "x86_64-apple-darwin"
	shaA, shaB, other := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	pack := "version=3.13.9; build=20260101\ncase \"$arch\" in\n" +
		"\tarm64) triple=" + arm + "; platform=x; sha=" + shaA + " ;;\n" +
		"\tamd64) triple=" + intel + "; platform=y; sha=" + shaB + " ;;\nesac\n"
	row := func(sha, version, build, triple string) string {
		return sha + "  cpython-" + version + "+" + build + "-" + triple + "-install_only_stripped.tar.gz\n"
	}
	pinned := row(shaA, "3.13.9", "20260101", arm) + row(shaB, "3.13.9", "20260101", intel)
	for name, c := range map[string]struct {
		pack, latest string
		lists        map[string]string
		code         int
		says         string
	}{
		"the newest": {pack, `{"tag": "20260101"}`, map[string]string{"20260101": pinned}, 0, "3.13.9 is the newest 3.13, and its 2 checksums"},
		"a newer build of the same version": {pack, `{"tag": "20260201"}`, map[string]string{"20260101": pinned,
			"20260201": row(other, "3.13.9", "20260201", arm)}, 0, "is the newest"},
		// 3.13.10 is newer than 3.13.9, and 3.14 is another line.
		"a newer one": {pack, `{"tag": "20260201"}`, map[string]string{"20260101": pinned,
			"20260201": row(other, "3.13.10", "20260201", arm) + row(other, "3.14.2", "20260201", arm)}, 10, "is 3.13.9, and 3.13.10 is out (build 20260201)"},
		"no answer":              {pack, "", nil, 1, "Couldn't check"},
		"an answer of no use":    {pack, "<html>", nil, 1, "has no number"},
		"no list":                {pack, `{"tag": "20260201"}`, map[string]string{"20260101": pinned}, 1, "20260201's list didn't come"},
		"the line is over":       {pack, `{"tag": "20260201"}`, map[string]string{"20260201": row(other, "3.14.2", "20260201", arm)}, 1, "has no Python 3.13"},
		"another checksum":       {strings.Replace(pack, shaB, other, 1), `{"tag": "20260101"}`, map[string]string{"20260101": pinned}, 1, "the checksum for " + intel},
		"a pin it can't read":    {"version=\"3.13.9\"\n", `{"tag": "20260101"}`, map[string]string{"20260101": pinned}, 1, "no version and build"},
		"checksums it can't see": {"version=3.13.9; build=20260101\n", `{"tag": "20260101"}`, map[string]string{"20260101": pinned}, 1, "no checksums"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			put := func(p, text string) {
				t.Helper()
				p = filepath.Join(dir, p)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			script, err := os.ReadFile(filepath.Join(repoRoot(), "scripts", "python-pin.sh"))
			if err != nil {
				t.Fatal(err)
			}
			put("scripts/python-pin.sh", string(script))
			put("scripts/pack-python.sh", c.pack)
			if c.latest != "" {
				put("latest.json", c.latest)
			}
			for build, list := range c.lists {
				put("builds/"+build+"/SHA256SUMS", list)
			}
			cmd := exec.Command("bash", filepath.Join(dir, "scripts", "python-pin.sh"))
			cmd.Env = append(os.Environ(), "PYTHON_LATEST=file://"+dir+"/latest.json", "PYTHON_BUILDS=file://"+dir+"/builds")
			out, err := cmd.Output()
			code := 0
			var ended *exec.ExitError
			if errors.As(err, &ended) {
				code = ended.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != c.code || !strings.Contains(string(out), c.says) {
				t.Fatalf("ended with %d, want %d saying %q:\n%s", code, c.code, c.says, out)
			}
		})
	}
}

// The real pin is one the nightly run can read, however pack-python.sh is laid out.
func TestPythonPinIsReadable(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(), "scripts", "pack-python.sh"))
	if err != nil {
		t.Fatal(err)
	}
	pins := strings.Count(string(data), " sha=")
	if !strings.Contains(string(data), "\nversion=3.") || !strings.Contains(string(data), "; build=20") || pins < 2 {
		t.Fatalf("scripts/python-pin.sh reads `version=…; build=…` and each `triple=…; … sha=… ;;` line (%d found)", pins)
	}
}
