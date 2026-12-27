package carecmd

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func ollamaCmd() (*Cmd, *strings.Builder) {
	var out strings.Builder
	return &Cmd{Homelab: &cli.Homelab{UI: &ui.UI{Out: &out}, Host: host.For("darwin")}}, &out
}

// fakeOllama answers as Ollama does; what it is asked to get goes to asked.
func fakeOllama(t *testing.T, answer string, asked *string) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/pull" {
			b, _ := io.ReadAll(r.Body)
			*asked = string(b)
			io.WriteString(w, answer)
		}
	}))
	t.Cleanup(s.Close)
	t.Setenv("OLLAMA_HOST", s.URL)
}

func TestOllamaModelIsDownloadedAndSaysHowFar(t *testing.T) {
	var asked string
	fakeOllama(t, `{"status":"pulling manifest"}
{"status":"pulling a","total":1000,"completed":10}
{"status":"pulling a","total":1000,"completed":50}
{"status":"pulling a","total":1000,"completed":520}
{"status":"pulling a","total":1000,"completed":1000}
{"status":"pulling license","total":20,"completed":3}
{"status":"success"}
`, &asked)
	h, out := ollamaCmd()
	h.UI.Progress = true // as the app runs it: its bar moves by these
	if err := h.Ollama(context.Background(), []string{"model", "--apply"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, `"model":"llama3.2"`) {
		t.Errorf("asked for %s", asked)
	}
	got := out.String()
	if strings.Count(got, `"percent"`) != 4 || !strings.Contains(got, `"percent":52`) || !strings.Contains(got, `"percent":100`) || !strings.Contains(got, "llama3.2 is ready") {
		t.Errorf("said:\n%s", got)
	}
}

func TestOllamaModelThatStopsIsNotReady(t *testing.T) {
	for answer, why := range map[string]string{
		`{"status":"pulling a","total":1000,"completed":520}`:       "stopped before the end",
		`{"error":"pull model manifest: file does not exist"}`:      "file does not exist",
		"{\"status\":\"pulling\"}\n{\"error\":\"no space left\"}\n": "no space left",
	} {
		var asked string
		fakeOllama(t, answer, &asked)
		h, out := ollamaCmd()
		err := h.Ollama(context.Background(), []string{"model", "--apply"})
		if err == nil || !strings.Contains(err.Error(), why) || strings.Contains(out.String(), "is ready") {
			t.Errorf("%s: %v\n%s", answer, err, out)
		}
	}
}

func TestOllamaModelAsksForNothingItShouldNot(t *testing.T) {
	var asked string
	fakeOllama(t, `{"status":"success"}`, &asked)
	h, _ := ollamaCmd()
	for _, name := range []string{"https://example.com/model", "../model", "a/b/c", "Model Name", "registry.example.com:5000/a"} {
		if err := h.Ollama(context.Background(), []string{"model", name, "--apply"}); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	// Without --apply and nobody to say yes, it only shows what it would do.
	_ = h.Ollama(context.Background(), []string{"model"})
	if asked != "" {
		t.Errorf("asked Ollama for %s", asked)
	}
	t.Setenv("OLLAMA_HOST", "http://127.0.0.1:1")
	if err := h.Ollama(context.Background(), []string{"model", "--apply"}); err == nil {
		t.Error("no Ollama, and no error")
	}
}

func TestOllamaInstallOnAMac(t *testing.T) {
	saved := ollamaOnMac
	t.Cleanup(func() { ollamaOnMac = saved })
	for _, c := range []struct {
		name, brew string
		app, comes bool
		ran        []string
		fails      string
	}{
		{"with Homebrew", "/b/brew", false, true, []string{"/b/brew install ollama", "/b/brew services start ollama"}, ""},
		{"its app is there, closed", "/b/brew", true, true, []string{"open -g -a Ollama"}, ""},
		{"no Homebrew", "", false, false, nil, "https://ollama.com/download"},
		{"it never answers", "/b/brew", false, false, []string{"/b/brew install ollama", "/b/brew services start ollama"}, "doesn't answer yet"},
	} {
		var ran []string
		ollamaOnMac = macOllama{brew: func() string { return c.brew }, app: func() bool { return c.app },
			up: func(context.Context) bool { return c.comes && len(ran) == len(c.ran) },
			run: func(_ context.Context, _ io.Writer, args []string) error {
				ran = append(ran, strings.Join(args, " "))
				return nil
			}, wait: 5}
		h, _ := ollamaCmd()
		err := h.ollamaInstall(context.Background(), true, "darwin")
		if !slices.Equal(ran, c.ran) || (err != nil) != (c.fails != "") || (err != nil && !strings.Contains(err.Error(), c.fails)) {
			t.Errorf("%s: ran %q, %v", c.name, ran, err)
		}
	}
	// A step that fails stops it, and elsewhere nothing is run at all.
	n := 0
	ollamaOnMac = macOllama{brew: func() string { return "/b/brew" }, app: func() bool { return false }, up: func(context.Context) bool { return false },
		run: func(context.Context, io.Writer, []string) error { n++; return errors.New("exit status 1") }, wait: 5}
	h, _ := ollamaCmd()
	if err := h.ollamaInstall(context.Background(), true, "darwin"); err == nil || n != 1 {
		t.Errorf("a failed install went on: %d run, %v", n, err)
	}
	if err := h.ollamaInstall(context.Background(), true, "linux"); err == nil || n != 1 {
		t.Errorf("Linux: %d run, %v", n, err)
	}
}
