package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/kit"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// Check is one preflight check, in plain words, with its fix.
type Check struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Note  string `json:"note,omitempty"`
	Fix   string `json:"fix,omitempty"`
	Needs string `json:"needs,omitempty"` // which kinds can't run without it: "all", "video", "books"...
	// Install is what the screen's Install button fetches for it here ("ffmpeg", "python"), when it can.
	Install string `json:"install,omitempty"`
}

// Probe is how preflight looks at this machine; tests replace its parts.
type Probe struct {
	GOOS     string
	GOARCH   string
	LookPath func(string) (string, error)
	Output   func(ctx context.Context, name string, args ...string) (string, error)
	Stat     func(string) (os.FileInfo, error)
	// Runtime reports whether the container runtime answers.
	Runtime func(ctx context.Context) error
	// Bundled is the Python the app ships with, "" without one.
	Bundled func() string
	// Power reports whether this machine runs on battery now.
	Power func() (onBattery, known bool)
}

// DefaultProbe looks at this machine.
func DefaultProbe() Probe {
	return Probe{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, LookPath: exec.LookPath, Stat: os.Stat, Bundled: BundledPython,
		Output: func(ctx context.Context, name string, args ...string) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			out, err := procattr.Hide(exec.CommandContext(ctx, name, args...)).CombinedOutput()
			return string(out), err
		},
		Power: func() (bool, bool) { b, k := onBatteryKnown(); return b, k }}
}

var onBatteryKnown = func() (bool, bool) { return onBattery(), true }

// BundledPython is Library's own Python, which the app ships with (scripts/pack-python.sh) and nothing on this computer
// changes: in the app's Resources, for this processor. "" in a build without one.
func BundledPython() string {
	app := kit.App()
	if app == "" {
		return ""
	}
	py := filepath.Join(app, "Contents", "Resources", "python", runtime.GOARCH, "bin", "Homelab Wizard Library")
	if fi, err := os.Stat(py); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	return py
}

// Python finds Python 3.8 or newer: the app's own first; then on Windows the py launcher or python;
// on a Mac Homebrew's first, and Apple's only when its developer tools are
// installed (running /usr/bin/python3 without them opens an install prompt).
func (p Probe) Python(ctx context.Context) ([]string, string) {
	if p.Bundled != nil {
		// One that doesn't start (a Mac without Rosetta, a damaged copy) leaves the computer's own.
		if b := p.Bundled(); b != "" {
			if out, err := p.Output(ctx, b, "-c", "import sys; print('%d.%d' % sys.version_info[:2])"); err == nil && versionAtLeast(strings.TrimSpace(out), 3, 8) {
				return []string{b}, strings.TrimSpace(out)
			}
		}
	}
	var cands [][]string
	switch p.GOOS {
	case "windows":
		cands = [][]string{{"py", "-3"}, {"python"}, {"python3"}}
	case "darwin":
		for _, b := range []string{"/opt/homebrew/bin/python3", "/usr/local/bin/python3"} {
			if _, err := p.Stat(b); err == nil {
				cands = append(cands, []string{b})
			}
		}
		if _, err := p.Stat("/Library/Developer/CommandLineTools/usr/bin/python3"); err == nil {
			cands = append(cands, []string{"/usr/bin/python3"})
		} else if out, err := p.Output(ctx, "xcode-select", "-p"); err == nil && strings.TrimSpace(out) != "" {
			cands = append(cands, []string{"/usr/bin/python3"})
		}
	default:
		cands = [][]string{{"python3"}, {"python"}}
	}
	for _, c := range cands {
		// A full path was found by Stat already; /opt/... is one on a Mac
		// even when this runs elsewhere (Windows calls it relative).
		if !filepath.IsAbs(c[0]) && !strings.HasPrefix(c[0], "/") {
			if _, err := p.LookPath(c[0]); err != nil {
				continue
			}
		}
		out, err := p.Output(ctx, c[0], append(c[1:], "-c", "import sys; print('%d.%d' % sys.version_info[:2])")...)
		v := strings.TrimSpace(out)
		if err == nil && versionAtLeast(v, 3, 8) {
			return c, v
		}
	}
	return nil, ""
}

// musicPythons are the Pythons beets installs on (tools/media/requirements/music-3.N.txt), the one Install gets first.
var musicPythons = []string{"3.13", "3.14", "3.12", "3.11"}

// MusicPython is a Python here that beets installs on: v, the one Library runs on, or another beside it.
// tools/media/music_setup.py (pinned_python) looks in the same places.
func (p Probe) MusicPython(ctx context.Context, v string) string {
	if slices.Contains(musicPythons, v) {
		return v
	}
	for _, want := range musicPythons {
		var cands [][]string
		if p.GOOS == "windows" {
			cands = [][]string{{"py", "-" + want}, {filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Python", "Python"+strings.ReplaceAll(want, ".", ""), "python.exe")}}
		} else {
			cands = [][]string{{"python" + want}}
			for _, d := range []string{"/opt/homebrew/bin/", "/usr/local/bin/", "/home/linuxbrew/.linuxbrew/bin/"} {
				cands = append(cands, []string{d + "python" + want})
			}
		}
		for _, c := range cands {
			if strings.ContainsAny(c[0], `/\`) {
				if _, err := p.Stat(c[0]); err != nil {
					continue
				}
			} else if _, err := p.LookPath(c[0]); err != nil {
				continue
			}
			out, err := p.Output(ctx, c[0], append(c[1:], "-c", "import sys, venv, ensurepip; print('%d.%d' % sys.version_info[:2])")...)
			if err == nil && strings.TrimSpace(out) == want {
				return want
			}
		}
	}
	return ""
}

// musicPythonCheck: beets needs a newer Python than the rest of Library. Said only when there's none, with Install where
// a package manager is here; its own container has its own.
func (p Probe) musicPythonCheck(ctx context.Context, v string, env map[string]string) (Check, bool) {
	if v == "" || env["TIDY_MUSIC_ENGINE"] == "container" || p.MusicPython(ctx, v) != "" {
		return Check{}, false
	}
	c := Check{ID: "music-python", Name: "Python " + musicPythons[0], Note: "Music needs a newer Python than " + v, Needs: "music",
		Fix: "Music needs it: get it from python.org, or your package manager"}
	if m, ok := PythonManager(p); ok {
		c.Install = "python"
		c.Fix = fmt.Sprintf("Music needs it: Install runs %s for you", m.Shown)
	}
	return c, true
}

func versionAtLeast(v string, major, minor int) bool {
	a, b, ok := strings.Cut(v, ".")
	if !ok {
		return false
	}
	ma, mi := atoi(a), atoi(b)
	return ma > major || ma == major && mi >= minor
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// LocalEngine reports whether Python has beets (the app's own does), or can make the venv it installs into.
func (p Probe) LocalEngine(ctx context.Context, py []string) bool {
	if py == nil {
		return false
	}
	_, err := p.Output(ctx, py[0], append(py[1:], "-c", "import importlib.util as u; u.find_spec('beets') or (__import__('venv'), __import__('ensurepip'))")...)
	return err == nil
}

// GPU reports a graphics card Tdarr's node can use: NVIDIA (nvidia-smi),
// or Intel/AMD through /dev/dri on Linux. A Mac's GPU isn't reachable from
// a container, so Tdarr transcodes there on the processor.
func (p Probe) GPU(ctx context.Context) (bool, string) {
	if _, err := p.LookPath("nvidia-smi"); err == nil {
		if out, err := p.Output(ctx, "nvidia-smi", "--query-gpu=name", "--format=csv,noheader"); err == nil && strings.TrimSpace(out) != "" {
			return true, strings.TrimSpace(strings.Split(out, "\n")[0])
		}
	}
	if p.GOOS == "linux" {
		if _, err := p.Stat("/dev/dri/renderD128"); err == nil {
			return true, "Intel or AMD graphics (/dev/dri)"
		}
	}
	return false, ""
}

// Preflight checks what Tidy Up needs before a run.
func Preflight(ctx context.Context, p Probe, env map[string]string, home string) []Check {
	var out []Check
	py, v := p.Python(ctx)
	pyFix := map[string]string{
		"darwin":  "Install Python 3: brew install python (or the installer from python.org)",
		"windows": "Install Python 3 from python.org or the Microsoft Store (winget install Python.Python.3.12)",
	}[p.GOOS]
	if pyFix == "" {
		pyFix = "Install Python 3 with your package manager (sudo apt install python3 python3-venv)"
	}
	out = append(out, Check{ID: "python", Name: "Python 3", OK: py != nil, Note: ifs(py != nil, "Python "+v, "Not found"), Fix: ifs(py == nil, pyFix, ""), Needs: "all"})
	if c, ok := p.musicPythonCheck(ctx, v, env); ok {
		out = append(out, c)
	}

	root := expand(or(env["MEDIA_ROOT"], "/Volumes/Media"), home)
	_, err := p.Stat(root)
	drive := filepath.Base(root)
	if vol := filepath.VolumeName(root); vol != "" && len(root) <= 3 {
		drive = vol
	}
	out = append(out, Check{ID: "drive", Name: "The " + drive + " drive", OK: err == nil, Note: ifs(err == nil, root, root+" isn't there"),
		Fix: ifs(err != nil, "Plug in the media drive (or set MEDIA_ROOT in Settings)", ""), Needs: "all"})

	rtErr := error(nil)
	if p.Runtime != nil {
		rtErr = p.Runtime(ctx)
	}
	rtName := host.For(p.GOOS).Runtime
	out = append(out, Check{ID: "runtime", Name: rtName, OK: rtErr == nil, Note: ifs(rtErr == nil, "Running", "Not running"),
		Fix: ifs(rtErr != nil, "Start "+rtName+": it pauses Navidrome and Calibre-Web while files move, and runs Tdarr", "")})

	gpu, name := p.GPU(ctx)
	out = append(out, Check{ID: "gpu", Name: "Graphics for transcoding", OK: true,
		Note: ifs(gpu, name+": Tdarr transcodes on it", "None found: Tdarr transcodes on the processor (slower, same result)")})

	if p.Power != nil {
		onBat, known := p.Power()
		out = append(out, Check{ID: "power", Name: "Power", OK: !onBat, Note: ifs(!known, "Plugged in (no battery)", ifs(onBat, "On battery", "Plugged in")),
			Fix: ifs(onBat, "Plug in: big jobs wait for power, and stop on battery", ""), Needs: "heavy"})
	}

	// ffmpeg the way this system installs it, not every system's way at once.
	ffFix := map[string]string{
		"darwin":  "Install ffmpeg: brew install ffmpeg in Terminal (Homebrew is at brew.sh)",
		"windows": "Install ffmpeg: winget install Gyan.FFmpeg in a terminal",
	}[p.GOOS]
	if ffFix == "" {
		ffFix = "Install ffmpeg with your package manager (sudo apt install ffmpeg; on a Steam Deck, Homebrew or Nix)"
	}
	for _, t := range []struct{ id, bin, name, fix, needs string }{
		{"ffmpeg", "ffmpeg", "ffmpeg and ffprobe", ffFix, "video"},
		{"ffsubsync", "ffsubsync", "ffsubsync (subtitle timing)", "pip install ffsubsync: subtitles are kept either way, aligned only with it", ""},
		{"m4b-tool", "m4b-tool", "m4b-tool", "Optional: ffmpeg merges audiobooks without it", ""},
		{"calibredb", "calibredb", "Calibre's tools", "Install the Calibre app (Calibre-Web doesn't include its tools)", "books"},
		// Used for filing comics when it's here; without it Library writes ComicInfo.xml and opens a .cbr itself.
		{"comictagger", "comictagger", "ComicTagger", "Optional: Library files comics without it", ""},
	} {
		_, err := p.LookPath(t.bin)
		note := "Installed"
		install := ""
		if t.id == "ffmpeg" {
			// After one on PATH: winget's links (a window opened before winget ran), then the copy Install fetched.
			for _, d := range ffmpegElsewhere(p.GOOS) {
				if err != nil {
					if _, e := p.Stat(filepath.Join(d, exe(p.GOOS, "ffprobe"))); e == nil {
						_, err = p.Stat(filepath.Join(d, exe(p.GOOS, "ffmpeg")))
					}
				}
			}
			if err != nil {
				if _, e := p.Stat(filepath.Join(BinDir(home), exe(p.GOOS, "ffprobe"))); e == nil {
					if _, err = p.Stat(filepath.Join(BinDir(home), exe(p.GOOS, "ffmpeg"))); err == nil {
						note = "Installed by Homelab Wizard"
					}
				}
			}
			// None: Install, with the package manager that's here (it keeps ffmpeg updated), or else a pinned build.
			if m, ok := FFmpegManager(p); ok && err != nil {
				install = "ffmpeg"
				t.fix = fmt.Sprintf("Install runs %s for you (%s is installed here), no terminal needed", m.Shown, m.Name)
			} else if pin, ok := FFmpegPin(p.GOOS, p.GOARCH); ok && err != nil {
				install = "ffmpeg"
				t.fix = fmt.Sprintf("Install gets ffmpeg %s from %s (about %d MB, %s), checked before it runs; or %s", pin.Version, pin.Source, (pin.Size()+(1<<19))>>20, pin.Licence, lowerFirst(t.fix))
			}
		}
		if t.id == "comictagger" && err != nil && p.GOOS == "darwin" {
			_, err = p.Stat(ComicTaggerApp) // the app from ComicTagger's releases
		}
		if t.id == "calibredb" {
			err = nil
			if _, ok := CalibreDir(p, env, home); !ok {
				err = os.ErrNotExist
			}
		}
		out = append(out, Check{ID: t.id, Name: t.name, OK: err == nil, Note: ifs(err == nil, note, "Not installed"),
			Fix: ifs(err != nil, t.fix, ""), Needs: t.needs, Install: install})
	}
	return out
}

// ComicTaggerApp is where ComicTagger's Mac app keeps its command (tools/media/comics_file.py looks there too).
const ComicTaggerApp = "/Applications/ComicTagger.app/Contents/MacOS/ComicTagger"

// Blocking is the first failed check that kind needs, or nil.
func Blocking(checks []Check, kind string, heavy bool) *Check {
	for i, c := range checks {
		if c.OK {
			continue
		}
		switch c.Needs {
		case "all":
		case "heavy":
			if !heavy {
				continue
			}
		case "video":
			if kind != "movies" && kind != "tv" && kind != "audiobooks" {
				continue
			}
		case "":
			continue
		default:
			if c.Needs != kind {
				continue
			}
		}
		return &checks[i]
	}
	return nil
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func ifs(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

// TrashName is where deleted files go on goos, in its own word.
func TrashName(goos string) string {
	if goos == "windows" {
		return "the Recycle Bin"
	}
	return "the Trash"
}
