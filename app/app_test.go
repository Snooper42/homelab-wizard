package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// window stands in for the Wails window: it records the events the App
// sends, and answers its dialogs and clipboard.
type window struct {
	mu     sync.Mutex
	events map[string][]any
	opened []string
	pick   string // what a file or folder dialog returns
	clip   string
	quit   bool
	// The window's size and place.
	minimised bool
	size, pos [2]int
}

func (w *window) sent(name string) []any {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.events[name])
}

func (w *window) quitting() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.quit
}

func (w *window) lines(name string) string {
	var out []string
	for _, e := range w.sent(name) {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return strings.Join(out, "\n")
}

// testApp is the App with a homelab folder made from this repository's
// catalog, the docker package's fake as the runtime, a homelab launcher
// that says what it was asked, and a window that records.
func testApp(t *testing.T, ctrs ...docker.FakeContainer) (*App, *window) {
	t.Helper()
	// The close's question in the close itself, as on the Mac; TestWindowsAsksAfterTheClose takes the PC's way.
	wasOff := askOffClose
	askOffClose = false
	t.Cleanup(func() { askOffClose = wasOff })
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR", "AppData", "LocalAppData"} {
		t.Setenv(k, home)
	}
	t.Setenv("HOMELAB_ROOT", "")
	t.Setenv("DOCKER_API", "off") // the fake runtime below, never a real engine's socket
	root := filepath.Join(home, "Homelab")
	copyCatalog(t, root)
	launcher(t, root)

	w := &window{events: map[string][]any{}}
	saved := []any{emitEvent, openURL, directoryDialog, fileDialog, saveDialog, messageDialog, clipboardSet, clipboardGet, quitApp, core.NewClient}
	savedWindow := []any{windowIsMinimised, windowIsFullscreen, windowIsMaximised, windowGetSize, windowGetPosition, windowSetSize, windowSetPosition, screenGetAll}
	t.Cleanup(func() {
		windowIsMinimised = savedWindow[0].(func(context.Context) bool)
		windowIsFullscreen = savedWindow[1].(func(context.Context) bool)
		windowIsMaximised = savedWindow[2].(func(context.Context) bool)
		windowGetSize = savedWindow[3].(func(context.Context) (int, int))
		windowGetPosition = savedWindow[4].(func(context.Context) (int, int))
		windowSetSize = savedWindow[5].(func(context.Context, int, int))
		windowSetPosition = savedWindow[6].(func(context.Context, int, int))
		screenGetAll = savedWindow[7].(func(context.Context) ([]runtime.Screen, error))
		emitEvent = saved[0].(func(context.Context, string, ...interface{}))
		openURL = saved[1].(func(context.Context, string))
		directoryDialog = saved[2].(func(context.Context, runtime.OpenDialogOptions) (string, error))
		fileDialog = saved[3].(func(context.Context, runtime.OpenDialogOptions) (string, error))
		saveDialog = saved[4].(func(context.Context, runtime.SaveDialogOptions) (string, error))
		messageDialog = saved[5].(func(context.Context, runtime.MessageDialogOptions) (string, error))
		clipboardSet = saved[6].(func(context.Context, string) error)
		clipboardGet = saved[7].(func(context.Context) (string, error))
		quitApp = saved[8].(func(context.Context))
		core.NewClient = saved[9].(func() (*docker.Client, error))
	})
	emitEvent = func(_ context.Context, name string, data ...interface{}) {
		w.mu.Lock()
		defer w.mu.Unlock()
		var v any
		if len(data) > 0 {
			v = data[0]
		}
		w.events[name] = append(w.events[name], v)
	}
	openURL = func(_ context.Context, u string) { w.opened = append(w.opened, u) }
	directoryDialog = func(context.Context, runtime.OpenDialogOptions) (string, error) { return w.pick, nil }
	fileDialog = directoryDialog
	saveDialog = func(context.Context, runtime.SaveDialogOptions) (string, error) { return w.pick, nil }
	messageDialog = func(context.Context, runtime.MessageDialogOptions) (string, error) { return "Keep running", nil }
	clipboardSet = func(_ context.Context, s string) error { w.clip = s; return nil }
	clipboardGet = func(context.Context) (string, error) { return w.clip, nil }
	quitApp = func(context.Context) { w.mu.Lock(); w.quit = true; w.mu.Unlock() }
	windowIsMinimised = func(context.Context) bool { return w.minimised }
	windowIsFullscreen = func(context.Context) bool { return false }
	windowIsMaximised = func(context.Context) bool { return false }
	windowGetSize = func(context.Context) (int, int) { return w.size[0], w.size[1] }
	windowGetPosition = func(context.Context) (int, int) { return w.pos[0], w.pos[1] }
	windowSetSize = func(_ context.Context, x, y int) { w.size = [2]int{x, y} }
	windowSetPosition = func(_ context.Context, x, y int) { w.pos = [2]int{x, y} }
	screenGetAll = func(context.Context) ([]runtime.Screen, error) {
		sc := runtime.Screen{IsCurrent: true}
		sc.Size.Width, sc.Size.Height = 1920, 1080
		return []runtime.Screen{sc}, nil
	}
	fake := &docker.FakeRunner{Containers: ctrs}
	core.NewClient = func() (*docker.Client, error) { return &docker.Client{Runner: fake, Bin: "docker"}, nil }

	return &App{ctx: context.Background(), root: root}, w
}

func copyCatalog(t *testing.T, root string) {
	t.Helper()
	_, file, _, _ := goruntime.Caller(0)
	repo := filepath.Join(filepath.Dir(file), "..")
	for _, name := range []string{"compose.yaml", ".env.example", "VERSION", "compose", "stacks", "dockerfiles"} {
		src := filepath.Join(repo, name)
		filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(repo, p)
			if d.IsDir() {
				return os.MkdirAll(filepath.Join(root, rel), 0o755)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
			return os.WriteFile(filepath.Join(root, rel), data, 0o644)
		})
	}
	os.WriteFile(filepath.Join(root, ".env"), []byte("TZ=UTC\nHELPER_EMAIL=\n"), 0o600)
}

// launcher writes the homelab folder's launcher as one that prints what it
// was asked, a progress step, and for --json digest a summary; recovery-kit
// and fail fail, and (not on Windows) media movies scan --check says why on
// its output, as the real one says ffmpeg is missing. The app runs it as it runs the real one.
func launcher(t *testing.T, root string) {
	t.Helper()
	if goruntime.GOOS == "windows" {
		os.WriteFile(filepath.Join(root, "homelab.cmd"), []byte("@echo off\r\n"+
			"echo ran %*\r\n"+
			"if \"%1\"==\"recovery-kit\" exit /b 1\r\n"+
			"if \"%1\"==\"fail\" exit /b 1\r\n"+
			"if \"%1\"==\"--json\" echo {\"type\":\"digest\",\"data\":{\"title\":\"Homelab this week: all well\",\"body\":\"ok\",\"problems\":0}}\r\n"+
			"echo {\"schema\":1,\"type\":\"step\",\"data\":{\"n\":1,\"total\":2,\"text\":\"Updating\"}}\r\n"), 0o755)
		return
	}
	os.WriteFile(filepath.Join(root, "homelab"), []byte(`#!/bin/sh
echo "ran $*"
case "$*" in *"movies scan --check"*) echo '  ✗ ffmpeg and ffprobe: Not installed. Install ffmpeg: brew install ffmpeg in Terminal'; exit 1 ;; esac
case "$1" in
rebuild) [ "$DUPLICATI_SECRETS_PASSPHRASE" = sesame ] || { echo '  ✗ Homelab Secrets: the passphrase does not open it'; exit 1; } ;;
recovery-kit|fail) exit 1 ;;
--json) echo '{"type":"digest","data":{"title":"Homelab this week: all well","body":"ok","problems":0}}' ;;
esac
echo '{"schema":1,"type":"step","data":{"n":1,"total":2,"text":"Updating"}}'
`), 0o755)
}

func running(project, service string) docker.FakeContainer {
	return docker.FakeContainer{Name: project + "-" + service + "-1", Image: "img/" + service, Running: true, Project: project, Service: service}
}

// Opening the app keeps what homelab resume said, so an agent it could not
// start leaves a trace (the owner's Mac, 29 Oct: the agent was stopped and
// nothing said why).
func TestResumeKeepsWhatItSaid(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("the fake CLI is a shell script")
	}
	root := t.TempDir()
	cli := "#!/bin/sh\necho '! com.homelab.agent: launchctl kickstart: refused'\nexit 1\n"
	if err := os.WriteFile(filepath.Join(root, "homelab"), []byte(cli), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := resume(root); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("resume = %v, want its failure with what it said", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "scripts", "logs", "resume.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"homelab resume", "launchctl kickstart: refused", "failed: exit status 1"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("resume.log has no %q:\n%s", want, got)
		}
	}
}
