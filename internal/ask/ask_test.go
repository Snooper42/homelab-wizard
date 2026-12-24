package ask

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var (
	today = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	cats  = []string{"Food", "Groceries", "Eating out", "Income"}
	good  = `{"what":"spent","categories":["eating out"],"payee":" ","from":"2026-12-17","to":"2026-12-31","compare":true}`
)

const (
	claudeKey = "sk-ant-api03-PLANTEDclaude0123456789"
	openaiKey = "sk-proj-PLANTEDopenai0123456789abc"
	googleKey = "AIzaPLANTEDgoogle0123456789abcdefghijkl"
)

// A key is found however it was copied, and it is known whose it is.
func TestAKeyIsKnownByItself(t *testing.T) {
	for pasted, want := range map[string]string{
		claudeKey:               Claude,
		"  " + openaiKey + "\n": OpenAI,
		`export GEMINI_API_KEY="` + googleKey + `"`: Google,
		"ANTHROPIC_API_KEY=" + claudeKey:            Claude,
	} {
		with, key, err := Read(pasted)
		if err != nil || with != want || !strings.Contains(pasted, key) || strings.ContainsAny(key, "\"= \n") {
			t.Errorf("%q is %s's %q (%v), want %s's", pasted, with, key, err, want)
		}
	}
	for _, pasted := range []string{"", "hello", "sk-short", "https://example.test/keys"} {
		if _, _, err := Read(pasted); !errors.Is(err, ErrNoKey) {
			t.Errorf("%q: %v", pasted, err)
		}
	}
}

// company is a stand-in for one company: its list of models, and what it
// answers a question with. Every request is kept.
type company struct {
	models, answer string
	code           int
	asked          []string
	heads          []http.Header
	paths          []string
}

func (c *company) start(t *testing.T, with string) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.heads = append(c.heads, r.Header.Clone())
		c.paths = append(c.paths, r.URL.String())
		if r.Method == http.MethodGet {
			if c.code == http.StatusUnauthorized {
				w.WriteHeader(c.code)
				_, _ = io.WriteString(w, `{"error":{"message":"Incorrect API key provided: `+openaiKey+`"}}`)
				return
			}
			_, _ = io.WriteString(w, c.models)
			return
		}
		body, _ := io.ReadAll(r.Body)
		c.asked = append(c.asked, string(body))
		if c.code != 0 {
			w.WriteHeader(c.code)
		}
		_, _ = io.WriteString(w, c.answer)
	}))
	t.Cleanup(s.Close)
	was := bases[with]
	bases[with] = s.URL
	t.Cleanup(func() { bases[with] = was })
}

func quoted(s string) string { b, _ := json.Marshal(s); return string(b) }

func companies() map[string]struct {
	key, header, model string
	company
} {
	type c = struct {
		key, header, model string
		company
	}
	return map[string]c{
		Claude: {claudeKey, "X-Api-Key", "claude-opus-9-10", company{
			models: `{"data":[{"id":"claude-opus-9-2"},{"id":"claude-sonnet-12-9"},{"id":"claude-opus-9-10"},{"id":"claude-opus-8-20300514"}]}`,
			answer: `{"stop_reason":"end_turn","content":[{"type":"thinking","thinking":""},{"type":"text","text":` + quoted(good) + `}],"usage":{"input_tokens":1000,"output_tokens":100}}`}},
		OpenAI: {openaiKey, "Authorization", "gpt-9.10-terra", company{
			models: `{"data":[{"id":"gpt-9.9-terra"},{"id":"gpt-9.10-terra"},{"id":"gpt-10.2-sol"},{"id":"gpt-9.10-terra-healthcare"}]}`,
			answer: `{"status":"completed","output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":` + quoted(good) + `}]}],"usage":{"input_tokens":1000,"output_tokens":100}}`}},
		Google: {googleKey, "X-Goog-Api-Key", "gemini-3.10-flash", company{
			models: `{"models":[{"name":"models/gemini-3.9-flash","supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-3.10-flash","supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-9-flash","supportedGenerationMethods":["embedContent"]}]}`,
			answer: `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"hm","thought":true},{"text":` + quoted(good) + `}]}}],"usageMetadata":{"promptTokenCount":1000,"candidatesTokenCount":60,"thoughtsTokenCount":40}}`}},
	}
}

func home(t *testing.T) Box {
	t.Helper()
	t.Setenv("OLLAMA_HOST", "127.0.0.1:1") // Nothing answers there.
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("TZ=UTC\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Box{Root: root}
}

// One paste is all it takes, whoever's key it is: the newest model that
// suits is picked, the key answers once, and only then is it kept.
func TestOnePasteAndItAnswers(t *testing.T) {
	for with, c := range companies() {
		t.Run(with, func(t *testing.T) {
			b := home(t)
			c.start(t, with)
			st, err := b.Paste(t.Context(), c.key, today)
			if err != nil || st.With != with || st.Name != Names[with] || st.Asked != 1 || st.Dollars <= 0 || st.Limit != DefaultLimit {
				t.Fatalf("%+v, %v", st, err)
			}
			if got := b.env(); got["ASK_KEY"] != c.key || got["ASK_MODEL"] != c.model || got["TZ"] != "UTC" {
				t.Fatalf(".env holds %v", got)
			}
			q, err := b.Ask(t.Context(), "more on eating out than last week?", cats, today)
			if err != nil {
				t.Fatal(err)
			}
			// The name as they spell it, and no day after today.
			if q.What != "spent" || len(q.Categories) != 1 || q.Categories[0] != "Eating out" || q.Payee != "" || q.From != "2026-12-17" || q.To != "2026-12-23" || !q.Compare {
				t.Errorf("%+v", q)
			}
			if st := b.Look(t.Context(), today); st.Asked != 2 {
				t.Errorf("counted %d", st.Asked)
			}
			// The key goes in its header and nowhere else.
			for i, h := range c.heads {
				if !strings.Contains(h.Get(c.header), c.key) {
					t.Errorf("request %d without the key", i)
				}
				if strings.Contains(c.paths[i], "PLANTED") {
					t.Errorf("the key is in the address: %s", c.paths[i])
				}
			}
			last := c.asked[len(c.asked)-1]
			if strings.Contains(last, "PLANTED") || !strings.Contains(last, "more on eating out than last week?") || !strings.Contains(last, "Groceries") {
				t.Errorf("sent: %s", last)
			}
			if runtime.GOOS != "windows" {
				for _, f := range []string{".env", "data/ask.json"} {
					if fi, err := os.Stat(filepath.Join(b.Root, f)); err != nil || fi.Mode().Perm() != 0o600 {
						t.Errorf("%s: %v %v", f, fi, err)
					}
				}
			}
			if data, _ := os.ReadFile(b.path()); strings.Contains(string(data), "eating") || strings.Contains(string(data), "PLANTED") {
				t.Errorf("data/ask.json: %s", data)
			}
			// Taken back out, nothing of it is left.
			if st, err := b.Forget(t.Context(), today); err != nil || st.With != "" {
				t.Fatalf("%+v, %v", st, err)
			}
			if data, _ := os.ReadFile(filepath.Join(b.Root, ".env")); strings.Contains(string(data), "ASK_") {
				t.Errorf(".env still says %s", data)
			}
		})
	}
}

// OpenAI is told not to keep the question.
func TestOpenAIKeepsNothing(t *testing.T) {
	c := companies()[OpenAI]
	c.start(t, OpenAI)
	if _, _, err := (Asker{OpenAI, "gpt-9.10-terra", openaiKey}).Ask(t.Context(), "how much?", cats, today); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.asked[0], `"store":false`) {
		t.Error(c.asked[0])
	}
}

// A key that doesn't work, has no credit, or isn't one is said in a few
// words, without the company's own (which can quote the key), and not kept.
func TestABadKeyIsSaidAndNotKept(t *testing.T) {
	for name, tc := range map[string]struct {
		code   int
		answer string
		want   error
	}{
		"refused":       {http.StatusUnauthorized, "", ErrBadKey},
		"no credit":     {http.StatusBadRequest, `{"error":{"message":"Your credit balance is too low"}}`, ErrNoCredit},
		"quota":         {http.StatusTooManyRequests, `{"error":{"code":"insufficient_quota"}}`, ErrNoCredit},
		"busy":          {http.StatusTooManyRequests, `{}`, ErrBusy},
		"no such model": {http.StatusNotFound, `{}`, ErrNoModel},
		"redirected":    {http.StatusFound, `{}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			b := home(t)
			c := companies()[OpenAI]
			c.code, c.answer = tc.code, tc.answer
			c.start(t, OpenAI)
			_, err := b.Paste(t.Context(), openaiKey, today)
			if err == nil || tc.want != nil && !errors.Is(err, tc.want) || strings.Contains(err.Error(), "PLANTED") {
				t.Fatalf("said %v, want %v", err, tc.want)
			}
			if b.env()["ASK_KEY"] != "" {
				t.Error("kept it")
			}
		})
	}
	b := home(t)
	if _, err := b.Paste(t.Context(), "not a key", today); !errors.Is(err, ErrNoKey) {
		t.Error(err)
	}
}

// What a model makes up never reaches the page: a day that isn't one, a
// category they don't have, an answer cut short.
func TestAnAnswerIsHeldToTheirCategoriesAndDays(t *testing.T) {
	for name, text := range map[string]string{
		"not JSON":           `spent`,
		"unknown kind":       `{"what":"delete","categories":[],"payee":"","from":"2026-12-01","to":"2026-12-23"}`,
		"a made-up category": `{"what":"spent","categories":["Yachts"],"payee":"","from":"2026-12-01","to":"2026-12-23"}`,
		"no such day":        `{"what":"spent","categories":[],"payee":"","from":"2026-02-31","to":"2026-12-23"}`,
		"back to front":      `{"what":"spent","categories":[],"payee":"","from":"2026-12-20","to":"2026-12-01"}`,
		"only the future":    `{"what":"spent","categories":[],"payee":"","from":"2027-01-01","to":"2027-01-31"}`,
	} {
		if q, err := read(text, cats, today); !errors.Is(err, ErrUnclear) {
			t.Errorf("%s: %+v, %v", name, q, err)
		}
	}
	if q, err := read(`{"what":"other","categories":["Yachts"],"from":"","to":""}`, cats, today); err != nil || q.What != "other" || len(q.Categories) != 0 {
		t.Errorf("%+v, %v", q, err)
	}
	// Refused or cut short: asked once more, then said.
	c := companies()[Claude]
	c.answer = `{"stop_reason":"max_tokens","content":[],"usage":{"input_tokens":10,"output_tokens":5}}`
	c.start(t, Claude)
	_, used, err := (Asker{Claude, "claude-opus-9-10", claudeKey}).Ask(t.Context(), "how much?", cats, today)
	if !errors.Is(err, ErrUnclear) || len(c.asked) != 2 || used != (Usage{20, 10}) {
		t.Errorf("%v after %d, %+v", err, len(c.asked), used)
	}
}

// At its limit the box asks nobody; a new month starts from nothing.
func TestTheMonthsLimitHolds(t *testing.T) {
	b := home(t)
	c := companies()[Claude]
	c.start(t, Claude)
	if _, err := b.Paste(t.Context(), claudeKey, today); err != nil {
		t.Fatal(err)
	}
	if st, err := b.SetLimit(t.Context(), 0.001, today); err != nil || st.Limit != 0.001 {
		t.Fatalf("%+v, %v", st, err)
	}
	n := len(c.asked)
	if _, err := b.Ask(t.Context(), "how much?", cats, today); !errors.Is(err, ErrLimit) || len(c.asked) != n {
		t.Errorf("%v, asked %d more", err, len(c.asked)-n)
	}
	next := today.AddDate(0, 1, 0)
	if st := b.Look(t.Context(), next); st.Asked != 0 || st.Dollars != 0 {
		t.Errorf("January starts at %+v", st)
	}
	if _, err := b.Ask(t.Context(), "how much?", cats, next); err != nil {
		t.Error(err)
	}
	if _, err := b.SetLimit(t.Context(), -1, today); err == nil {
		t.Error("a limit below nothing was kept")
	}
}

// A model the company retired is replaced by the newest, and kept.
func TestARetiredModelIsReplaced(t *testing.T) {
	b := home(t)
	c := companies()[Claude]
	c.start(t, Claude)
	if _, err := b.Paste(t.Context(), claudeKey, today); err != nil {
		t.Fatal(err)
	}
	inner := bases[Claude]
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "claude-opus-1-0") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, inner+r.URL.String(), strings.NewReader(string(body)))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(w, resp.Body)
	}))
	defer s.Close()
	bases[Claude] = s.URL
	defer func() { bases[Claude] = inner }()
	if err := b.set(map[string]string{modelName: "claude-opus-1-0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Ask(t.Context(), "how much?", cats, today); err != nil || b.env()[modelName] != "claude-opus-9-10" {
		t.Errorf("%v, now %s", err, b.env()[modelName])
	}
}

// The Ollama on this machine is offered when it runs, and needs no key.
func TestOllamaNeedsNoKey(t *testing.T) {
	var asked string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat" {
			body, _ := io.ReadAll(r.Body)
			asked = string(body)
			_, _ = io.WriteString(w, `{"message":{"content":`+quoted(good)+`}}`)
			return
		}
		_, _ = io.WriteString(w, `{"version":"1","models":[{"name":"llama3.2:latest"}]}`)
	}))
	defer s.Close()
	b := home(t)
	if b.Look(t.Context(), today).Ollama {
		t.Error("offered while it isn't running")
	}
	t.Setenv("OLLAMA_HOST", strings.TrimPrefix(s.URL, "http://"))
	if !b.Look(t.Context(), today).Ollama {
		t.Fatal("not offered")
	}
	st, err := b.PickOllama(t.Context(), today)
	if err != nil || st.With != Ollama {
		t.Fatalf("%+v, %v", st, err)
	}
	if _, err := b.SetLimit(t.Context(), 0, today); err != nil {
		t.Fatal(err)
	}
	// It costs nothing, so no limit stops it.
	if q, err := b.Ask(t.Context(), "how much on eating out?", cats, today); err != nil || q.What != "spent" || !strings.Contains(asked, "llama3.2") {
		t.Errorf("%+v, %v, %s", q, err, asked)
	}
	if st := b.Look(t.Context(), today); st.Dollars != 0 || st.Asked != 1 {
		t.Errorf("%+v", st)
	}
}

func TestNothingAskedWithoutAKeyOrAQuestion(t *testing.T) {
	b := home(t)
	if _, err := b.Ask(context.Background(), "how much?", cats, today); err == nil {
		t.Error("answered without a key")
	}
	for _, q := range []string{"  ", strings.Repeat("a", MaxQuestion+1)} {
		if _, _, err := (Asker{Claude, "m", claudeKey}).Ask(t.Context(), q, cats, today); err == nil {
			t.Errorf("sent %d characters", len(q))
		}
	}
}
