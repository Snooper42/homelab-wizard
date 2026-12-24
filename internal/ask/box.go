package ask

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// The box's settings, in .env. None is in .env.example: the box itself sets them.
const (
	keyName   = "ASK_KEY"
	withName  = "ASK_WITH"
	modelName = "ASK_MODEL"
	limitName = "ASK_LIMIT"
)

// DefaultLimit is what a month may come to, in dollars, until another is set.
const DefaultLimit = 5

// ErrLimit is a month that has come to its limit.
var ErrLimit = errors.New("this month's limit is reached")

// Box is the Ask box of the homelab in Root.
type Box struct{ Root string }

// State is the box as a page draws it: never the key.
type State struct {
	// With is who answers, "" until a key is given or Ollama is picked.
	With string `json:"with"`
	Name string `json:"name"`
	// Ollama is whether the Ollama on this machine can be picked, with no key.
	Ollama bool `json:"ollama"`
	// Asked and Dollars are this month's, about; Limit is the most it may be.
	Asked   int     `json:"asked"`
	Dollars float64 `json:"dollars"`
	Limit   float64 `json:"limit"`
}

// month is data/ask.json: how many were asked and what they came to, never what.
type month struct {
	Month   string  `json:"month"`
	Asked   int     `json:"asked"`
	Dollars float64 `json:"dollars"`
}

func (b Box) env() map[string]string {
	f, err := envfile.Load(filepath.Join(b.Root, ".env"))
	if err != nil {
		return nil
	}
	return f.Map()
}

func (b Box) set(values map[string]string) error {
	f, err := envfile.Load(filepath.Join(b.Root, ".env"))
	if err != nil {
		return err
	}
	if !f.Exists() {
		return errors.New("start the homelab first")
	}
	for k, v := range values {
		if v == "" {
			f.Delete(k)
			continue
		}
		f.Set(k, v)
	}
	return f.Save()
}

func (b Box) asker(env map[string]string) (Asker, bool) {
	a := Asker{With: env[withName], Model: env[modelName], Key: env[keyName]}
	return a, a.With == Ollama || Names[a.With] != "" && a.Key != ""
}

func (b Box) path() string { return filepath.Join(b.Root, "data", "ask.json") }

func (b Box) month(now time.Time) month {
	m := month{}
	if data, err := lockedfile.Read(b.path()); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	if at := now.Format("2006-01"); m.Month != at {
		return month{Month: at}
	}
	return m
}

// count adds one question to the month.
func (b Box) count(now time.Time, dollars float64) error {
	return lockedfile.Update(b.path(), 0o600, func(old []byte) ([]byte, bool) {
		m := month{}
		_ = json.Unmarshal(old, &m)
		if at := now.Format("2006-01"); m.Month != at {
			m = month{Month: at}
		}
		m.Asked++
		m.Dollars += dollars
		data, err := json.Marshal(m)
		return append(data, '\n'), err == nil
	})
}

func limit(env map[string]string) float64 {
	if v, err := strconv.ParseFloat(env[limitName], 64); err == nil && v >= 0 && !math.IsInf(v, 0) {
		return v
	}
	return DefaultLimit
}

// Look is the box now.
func (b Box) Look(ctx context.Context, now time.Time) State {
	env := b.env()
	m := b.month(now)
	st := State{Asked: m.Asked, Dollars: m.Dollars, Limit: limit(env)}
	if a, ok := b.asker(env); ok {
		st.With, st.Name = a.With, Names[a.With]
		return st
	}
	// Offered only when it would answer: running here, with a model.
	if explain.Up(ctx) && explain.Here(ctx, explain.Base()) == nil {
		_, err := explain.Model(ctx, env["OLLAMA_MODEL"])
		st.Ollama = err == nil
	}
	return st
}

// Paste keeps the key found in what was pasted, once it has answered.
func (b Box) Paste(ctx context.Context, pasted string, now time.Time) (State, error) {
	with, key, err := Read(pasted)
	if err != nil {
		return State{}, err
	}
	a, used, err := Test(ctx, with, key, now)
	if used != (Usage{}) {
		_ = b.count(now, a.Cost(used))
	}
	if err != nil {
		if Gone(err) {
			err = ErrNoModel
		}
		return State{}, err
	}
	if err := b.set(map[string]string{keyName: key, withName: with, modelName: a.Model}); err != nil {
		return State{}, err
	}
	return b.Look(ctx, now), nil
}

// PickOllama answers with the Ollama on this machine, with no key.
func (b Box) PickOllama(ctx context.Context, now time.Time) (State, error) {
	if err := explain.Here(ctx, explain.Base()); err != nil {
		return State{}, err
	}
	if _, err := explain.Model(ctx, b.env()["OLLAMA_MODEL"]); err != nil {
		return State{}, err
	}
	if err := b.set(map[string]string{withName: Ollama, keyName: "", modelName: ""}); err != nil {
		return State{}, err
	}
	return b.Look(ctx, now), nil
}

// Forget takes the key out of .env.
func (b Box) Forget(ctx context.Context, now time.Time) (State, error) {
	if err := b.set(map[string]string{withName: "", keyName: "", modelName: ""}); err != nil {
		return State{}, err
	}
	return b.Look(ctx, now), nil
}

// SetLimit is the most a month may come to, in dollars.
func (b Box) SetLimit(ctx context.Context, dollars float64, now time.Time) (State, error) {
	if math.IsNaN(dollars) || dollars < 0 || dollars > 1000 {
		return State{}, errors.New("a limit is from $0 to $1,000")
	}
	if err := b.set(map[string]string{limitName: strconv.FormatFloat(dollars, 'f', -1, 64)}); err != nil {
		return State{}, err
	}
	return b.Look(ctx, now), nil
}

// Ask reads one question with whoever was picked, within the month's limit.
func (b Box) Ask(ctx context.Context, question string, categories []string, now time.Time) (Question, error) {
	env := b.env()
	a, ok := b.asker(env)
	if !ok {
		return Question{}, errors.New("add a key first")
	}
	if a.With == Ollama {
		m, err := explain.Model(ctx, env["OLLAMA_MODEL"])
		if err != nil {
			return Question{}, err
		}
		a.Model = m
	} else if b.month(now).Dollars >= limit(env) {
		return Question{}, ErrLimit
	}
	q, used, err := a.Ask(ctx, question, trimmed(categories), now)
	if Gone(err) {
		// The model was retired: the newest one takes its place.
		if a.Model, err = a.pick(ctx); err != nil {
			return Question{}, err
		}
		if err = b.set(map[string]string{modelName: a.Model}); err != nil {
			return Question{}, err
		}
		q, used, err = a.Ask(ctx, question, trimmed(categories), now)
	}
	if err == nil || used != (Usage{}) {
		_ = b.count(now, a.Cost(used))
	}
	return q, err
}

// trimmed are the names worth sending: none empty, none a page of text.
func trimmed(categories []string) []string {
	out := make([]string, 0, len(categories))
	for _, c := range categories {
		if c = strings.Join(strings.Fields(c), " "); c != "" && len(c) <= 80 {
			out = append(out, c)
		}
	}
	return out
}

// Set is one change to the box; the first that is set is made.
type Set struct {
	Paste  string   `json:"paste,omitempty"`
	Ollama bool     `json:"ollama,omitempty"`
	Forget bool     `json:"forget,omitempty"`
	Limit  *float64 `json:"limit,omitempty"`
}

// Change makes one change.
func (b Box) Change(ctx context.Context, set Set, now time.Time) (State, error) {
	switch {
	case set.Forget:
		return b.Forget(ctx, now)
	case set.Ollama:
		return b.PickOllama(ctx, now)
	case set.Limit != nil:
		return b.SetLimit(ctx, *set.Limit, now)
	}
	return b.Paste(ctx, set.Paste, now)
}
