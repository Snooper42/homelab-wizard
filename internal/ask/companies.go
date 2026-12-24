package ask

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/explain"
)

// Where each company answers. Tests put a server of their own here.
var bases = map[string]string{
	Claude: "https://api.anthropic.com",
	OpenAI: "https://api.openai.com",
	Google: "https://generativelanguage.googleapis.com",
}

// client never follows a redirect: the key goes to the address it is for.
var client = &http.Client{
	Timeout:       60 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// maxOut leaves room for the thinking done before the few words of the answer.
const maxOut = 4000

func (a Asker) headers() map[string]string {
	switch a.With {
	case Claude:
		return map[string]string{"x-api-key": a.Key, "anthropic-version": "2026-10-21"}
	case OpenAI:
		return map[string]string{"Authorization": "Bearer " + a.Key}
	case Google:
		return map[string]string{"x-goog-api-key": a.Key}
	}
	return nil
}

func (a Asker) claude(ctx context.Context, system, question string) (string, Usage, error) {
	var got struct {
		StopReason string `json:"stop_reason"`
		Content    []struct{ Type, Text string }
		Usage      struct {
			In  int `json:"input_tokens"`
			Out int `json:"output_tokens"`
		}
	}
	err := a.call(ctx, http.MethodPost, "/v1/messages", map[string]any{
		"model": a.Model, "max_tokens": maxOut, "system": system,
		"messages":      []any{map[string]any{"role": "user", "content": question}},
		"output_config": map[string]any{"effort": "low", "format": map[string]any{"type": "json_schema", "schema": schema()}},
	}, &got)
	used := Usage{got.Usage.In, got.Usage.Out}
	if err != nil {
		return "", used, err
	}
	// Anything but a finished answer (cut short, refused, off the schema) is no answer.
	if got.StopReason != "end_turn" {
		return "", used, ErrUnclear
	}
	text := ""
	for _, c := range got.Content {
		if c.Type == "text" {
			text = c.Text // The last one is the answer.
		}
	}
	return text, used, nil
}

func (a Asker) openai(ctx context.Context, system, question string) (string, Usage, error) {
	var got struct {
		Status string
		Output []struct {
			Type    string
			Content []struct{ Type, Text string }
		}
		Usage struct {
			In  int `json:"input_tokens"`
			Out int `json:"output_tokens"`
		}
	}
	err := a.call(ctx, http.MethodPost, "/v1/responses", map[string]any{
		"model": a.Model, "instructions": system, "input": question, "max_output_tokens": maxOut,
		// Left out, OpenAI keeps the question to be read back later.
		"store":     false,
		"reasoning": map[string]any{"effort": "low"},
		"text":      map[string]any{"format": map[string]any{"type": "json_schema", "name": "question", "strict": true, "schema": schema()}},
	}, &got)
	used := Usage{got.Usage.In, got.Usage.Out}
	if err != nil {
		return "", used, err
	}
	if got.Status != "completed" {
		return "", used, ErrUnclear
	}
	text := ""
	for _, o := range got.Output {
		for _, c := range o.Content {
			if o.Type == "message" && c.Type == "output_text" {
				text = c.Text
			}
		}
	}
	return text, used, nil
}

func (a Asker) google(ctx context.Context, system, question string) (string, Usage, error) {
	part := func(text string) []any { return []any{map[string]any{"text": text}} }
	var got struct {
		Candidates []struct {
			FinishReason string
			Content      struct {
				Parts []struct {
					Text    string
					Thought bool
				}
			}
		}
		UsageMetadata struct{ PromptTokenCount, CandidatesTokenCount, ThoughtsTokenCount int }
	}
	err := a.call(ctx, http.MethodPost, "/v1beta/models/"+a.Model+":generateContent", map[string]any{
		"systemInstruction": map[string]any{"parts": part(system)},
		"contents":          []any{map[string]any{"role": "user", "parts": part(question)}},
		"generationConfig":  map[string]any{"responseMimeType": "application/json", "responseJsonSchema": schema(), "maxOutputTokens": maxOut},
	}, &got)
	m := got.UsageMetadata
	used := Usage{m.PromptTokenCount, m.CandidatesTokenCount + m.ThoughtsTokenCount}
	if err != nil {
		return "", used, err
	}
	if len(got.Candidates) == 0 || got.Candidates[0].FinishReason != "STOP" {
		return "", used, ErrUnclear
	}
	text := ""
	for _, p := range got.Candidates[0].Content.Parts {
		if !p.Thought {
			text += p.Text
		}
	}
	return text, used, nil
}

// ollama asks the Ollama that explains logs: on this machine only, as there.
func (a Asker) ollama(ctx context.Context, system, question string) (string, Usage, error) {
	if err := explain.Here(ctx, explain.Base()); err != nil {
		return "", Usage{}, err
	}
	var got struct {
		Message struct{ Content string }
	}
	err := a.call(ctx, http.MethodPost, "/api/chat", map[string]any{
		"model": a.Model, "stream": false, "format": schema(), "options": map[string]any{"temperature": 0},
		"messages": []any{map[string]any{"role": "system", "content": system}, map[string]any{"role": "user", "content": question}},
	}, &got)
	return got.Message.Content, Usage{}, err
}

func read(text string, categories []string, today time.Time) (Question, error) {
	var q Question
	if json.Unmarshal([]byte(text), &q) != nil {
		return Question{}, ErrUnclear
	}
	return q, q.check(categories, today)
}

// pick is the newest of the models that suit a one-line question, from the
// company's own list: none is named here that could be retired.
func (a Asker) pick(ctx context.Context) (string, error) {
	switch a.With {
	case Claude:
		var got struct{ Data []struct{ ID string } }
		if err := a.call(ctx, http.MethodGet, "/v1/models?limit=100", nil, &got); err != nil {
			return "", err
		}
		ids := make([]string, 0, len(got.Data))
		for _, m := range got.Data {
			ids = append(ids, m.ID)
		}
		return newest(ids, regexp.MustCompile(`^claude-opus-(\d+)-(\d{1,2})$`), regexp.MustCompile(`^claude-sonnet-(\d+)-(\d{1,2})$`))
	case OpenAI:
		var got struct{ Data []struct{ ID string } }
		if err := a.call(ctx, http.MethodGet, "/v1/models", nil, &got); err != nil {
			return "", err
		}
		ids := make([]string, 0, len(got.Data))
		for _, m := range got.Data {
			ids = append(ids, m.ID)
		}
		return newest(ids, regexp.MustCompile(`^gpt-(\d+)(?:\.(\d+))?-terra$`), regexp.MustCompile(`^gpt-(\d+)(?:\.(\d+))?-sol$`), regexp.MustCompile(`^gpt-([5-9]|\d{2})(?:\.(\d+))?(?:-mini)?$`))
	case Google:
		var ids []string
		page := ""
		for range 5 {
			var got struct {
				Models []struct {
					Name                       string
					SupportedGenerationMethods []string
				}
				NextPageToken string
			}
			if err := a.call(ctx, http.MethodGet, "/v1beta/models?pageSize=200"+page, nil, &got); err != nil {
				return "", err
			}
			for _, m := range got.Models {
				if slices.Contains(m.SupportedGenerationMethods, "generateContent") {
					ids = append(ids, strings.TrimPrefix(m.Name, "models/"))
				}
			}
			if got.NextPageToken == "" {
				break
			}
			page = "&pageToken=" + url.QueryEscape(got.NextPageToken)
		}
		if slices.Contains(ids, "gemini-flash-latest") {
			return "gemini-flash-latest", nil
		}
		return newest(ids, regexp.MustCompile(`^gemini-(\d+)(?:\.(\d+))?-flash$`))
	case Ollama:
		return explain.Model(ctx, a.Model)
	}
	return "", ErrNoKey
}

// newest is the highest version of the first family that has any.
func newest(ids []string, families ...*regexp.Regexp) (string, error) {
	for _, re := range families {
		best, major, minor := "", -1, -1
		for _, id := range ids {
			m := re.FindStringSubmatch(id)
			if m == nil {
				continue
			}
			x, _ := strconv.Atoi(m[1])
			y, _ := strconv.Atoi(m[2])
			if x > major || x == major && y > minor {
				best, major, minor = id, x, y
			}
		}
		if best != "" {
			return best, nil
		}
	}
	return "", ErrNoModel
}

// call is one request. What a company says of an error can quote the key or
// the question, so its words are never passed on: only what kind it is.
func (a Asker) call(ctx context.Context, method, path string, body, into any) error {
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(data)
	}
	base := bases[a.With]
	if a.With == Ollama {
		base = explain.Base()
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, r)
	if err != nil {
		return errors.New(a.hide(err.Error()))
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range a.headers() {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrOffline
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ErrOffline
	}
	if resp.StatusCode == http.StatusOK {
		if json.Unmarshal(data, into) != nil {
			return ErrUnclear
		}
		return nil
	}
	said := strings.ToLower(string(data))
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(said, w) })
	}
	switch code := resp.StatusCode; {
	case code == http.StatusPaymentRequired, has("credit balance", "insufficient_quota", "billing_error"):
		return ErrNoCredit
	case code == http.StatusUnauthorized, code == http.StatusForbidden, has("api key not valid", "api_key_invalid"):
		return ErrBadKey
	case code == http.StatusTooManyRequests:
		return ErrBusy
	case code == http.StatusNotFound:
		return errGone
	default:
		return fmt.Errorf("%s isn't answering (%d): try again later", cmp.Or(Names[a.With], "It"), code)
	}
}

// errGone is a model the company no longer has: another is picked.
var errGone = errors.New("the model is gone")

// Gone is whether an answer failed because its model was retired.
func Gone(err error) bool { return errors.Is(err, errGone) }
