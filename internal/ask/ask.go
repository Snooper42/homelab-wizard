// Package ask turns a question typed in the Ask box ("how much did I spend
// on eating out this week?") into what to add up: which categories, which
// days, spending or income. An AI company's model reads the question, or
// the Ollama on this machine does.
//
// The company sees the question, today's date and the names of the
// categories, never a transaction, an amount, an account or a person: the
// page adds it up from the transactions it already has.
//
// The key is in .env (ASK_KEY) and goes to the company it belongs to, in a
// header, and nowhere else.
package ask

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Who answers. The words are .env's (ASK_WITH).
const (
	Claude = "claude"
	OpenAI = "openai"
	Google = "google"
	Ollama = "ollama"
)

// Names are what the page calls them.
var Names = map[string]string{Claude: "Claude", OpenAI: "OpenAI", Google: "Google", Ollama: "Ollama"}

// Usage is what one answer took.
type Usage struct{ In, Out int }

// Question is what to add up. The page does the adding.
type Question struct {
	// What is spent, income, largest, payees, categories, or other for a
	// question the ledger can't answer.
	What string `json:"what"`
	// Categories are names from the list it was given; none, all of them.
	Categories []string `json:"categories"`
	// Payee is part of a payee's name, "" for any.
	Payee string `json:"payee"`
	From  string `json:"from"` // YYYY-MM-DD, both days counted
	To    string `json:"to"`
	// Compare sets it against the same stretch before.
	Compare bool `json:"compare"`
}

var whats = []string{"spent", "income", "largest", "payees", "categories", "other"}

var (
	ErrNoKey = errors.New("that isn't a Claude, OpenAI or Google key")
	// ErrBadKey is a key the company refuses.
	ErrBadKey = errors.New("that key doesn't work")
	// ErrNoCredit is a good key with nothing left to spend.
	ErrNoCredit = errors.New("that key has no credit left")
	ErrBusy     = errors.New("too many questions at once: try again in a minute")
	ErrOffline  = errors.New("no answer: is this computer online?")
	ErrUnclear  = errors.New("that didn't come out clear: try other words")
	ErrNoModel  = errors.New("that key has no model that can answer")
)

// Each company's keys, wherever they stand in what was pasted: a line of a
// file or a quoted one is read too.
var keys = []struct {
	with string
	re   *regexp.Regexp
}{
	{Claude, regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`)},
	{Google, regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{30,}|\bAQ\.[A-Za-z0-9_-]{20,}`)},
	{OpenAI, regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`)},
}

// Read finds the key in what was pasted, and whose it is.
func Read(pasted string) (with, key string, err error) {
	for _, k := range keys {
		if got := k.re.FindString(pasted); got != "" {
			return k.with, got, nil
		}
	}
	return "", "", ErrNoKey
}

const (
	// MaxQuestion is the longest question, in bytes.
	MaxQuestion = 500
	// maxCategories are the most names sent.
	maxCategories = 300
)

func instructions(categories []string, today time.Time) string {
	return `You turn one question about a household's own spending into what to add up. You never see the money and never answer the question itself.
Today is ` + today.Format("Monday, 2006-01-02") + `.
Their categories: ` + strings.Join(categories, "; ") + `.

Fill in:
- what: "spent" for how much was spent; "income" for money that came in; "largest" for the biggest payments; "payees" for where or with whom most was spent; "categories" for what most was spent on; "other" for anything that isn't about past spending or income, such as advice, a balance, or something unrelated.
- categories: the names from their list that the question means, spelled as in the list. A group's name covers those under it. An empty list for all spending.
- payee: the shop or company the question names ("Netflix"), else "". Only when no category means the same.
- from, to: the first and last day, as YYYY-MM-DD, both counted, never after today. "This week" and "the past week" are the 7 days ending today; "this month" starts on its 1st; "last month" is the whole month before. No time named: this month.
- compare: true when they ask for more or less, up or down, or against the time before.`
}

// schema is the answer's shape, in the JSON Schema all three companies and
// Ollama read: every field required, none beside them.
func schema() map[string]any {
	text := map[string]any{"type": "string"}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"what":       map[string]any{"type": "string", "enum": whats},
			"categories": map[string]any{"type": "array", "items": text},
			"payee":      text,
			"from":       text,
			"to":         text,
			"compare":    map[string]any{"type": "boolean"},
		},
		"required":             []string{"what", "categories", "payee", "from", "to", "compare"},
		"additionalProperties": false,
	}
}

// Asker is who answers: whose model, which one, and with which key.
type Asker struct {
	With, Model, Key string
}

// Ask reads a question. Usage is what it took, also when the answer was no use.
func (a Asker) Ask(ctx context.Context, question string, categories []string, today time.Time) (Question, Usage, error) {
	question = strings.TrimSpace(question)
	if question == "" {
		return Question{}, Usage{}, errors.New("ask something")
	}
	if len(question) > MaxQuestion {
		return Question{}, Usage{}, errors.New("that's a long one: ask in a sentence or two")
	}
	categories = categories[:min(len(categories), maxCategories)]
	var used Usage
	for range 2 { // One that came back broken is asked once more.
		text, u, err := a.send(ctx, instructions(categories, today), question)
		used.In += u.In
		used.Out += u.Out
		if err == nil {
			var q Question
			if q, err = read(text, categories, today); err == nil {
				return q, used, nil
			}
		}
		if !errors.Is(err, ErrUnclear) {
			return Question{}, used, err
		}
	}
	return Question{}, used, ErrUnclear
}

func (a Asker) send(ctx context.Context, system, question string) (string, Usage, error) {
	switch a.With {
	case Claude:
		return a.claude(ctx, system, question)
	case OpenAI:
		return a.openai(ctx, system, question)
	case Google:
		return a.google(ctx, system, question)
	case Ollama:
		return a.ollama(ctx, system, question)
	}
	return "", Usage{}, ErrNoKey
}

// check holds the model to what it was asked: a day is a day, none is after
// today, and a category is one they have.
func (q *Question) check(categories []string, today time.Time) error {
	if !slices.Contains(whats, q.What) {
		return ErrUnclear
	}
	if q.What == "other" {
		*q = Question{What: "other", Categories: []string{}}
		return nil
	}
	from, err1 := time.Parse(time.DateOnly, q.From)
	to, err2 := time.Parse(time.DateOnly, q.To)
	if err1 != nil || err2 != nil || to.Before(from) {
		return ErrUnclear
	}
	if now := today.Format(time.DateOnly); q.To > now {
		if q.To = now; q.From > now {
			return ErrUnclear
		}
	}
	known := []string{}
	for _, c := range q.Categories {
		i := slices.IndexFunc(categories, func(k string) bool { return strings.EqualFold(k, strings.TrimSpace(c)) })
		// A category they don't have would read as "nothing spent".
		if i < 0 {
			return ErrUnclear
		}
		if !slices.Contains(known, categories[i]) {
			known = append(known, categories[i])
		}
	}
	q.Categories, q.Payee = known, strings.TrimSpace(q.Payee)
	return nil
}

// Test is a key put to work once: who it belongs to, the model picked, and
// a real question answered, so that a key without credit says so now.
func Test(ctx context.Context, with, key string, today time.Time) (Asker, Usage, error) {
	a := Asker{With: with, Key: key}
	model, err := a.pick(ctx)
	if err != nil {
		return a, Usage{}, err
	}
	a.Model = model
	_, used, err := a.Ask(ctx, "How much did I spend on groceries this month?", []string{"Groceries", "Eating out"}, today)
	return a, used, err
}

// price is a model family's, in dollars for a million tokens in and out, to
// say about what the month came to (each company's bill is the true one).
var price = []struct {
	with, has string
	in, out   float64
}{
	{Claude, "opus", 4, 20}, {Claude, "sonnet", 2, 10}, {Claude, "", 5, 25},
	{OpenAI, "terra", 1, 5}, {OpenAI, "sol", 2, 10}, {OpenAI, "mini", 0.75, 4.5}, {OpenAI, "", 5, 30},
	{Google, "flash", 0.75, 3.75}, {Google, "", 4, 20},
}

// Cost is about what an answer cost, in dollars. Ollama's are free.
func (a Asker) Cost(u Usage) float64 {
	for _, p := range price {
		if p.with == a.With && strings.Contains(a.Model, p.has) {
			return (float64(u.In)*p.in + float64(u.Out)*p.out) / 1e6
		}
	}
	return 0
}

// hide takes the key out of a text, whatever it is for.
func (a Asker) hide(text string) string {
	if a.Key == "" {
		return text
	}
	return strings.ReplaceAll(text, a.Key, "…")
}
