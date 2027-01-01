package imagecheck

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The last good list stays through no answer and an unreadable one, and nobody is asked more than it takes.
func TestTheLastGoodListIsKept(t *testing.T) {
	root, now := t.TempDir(), time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	asked := 0
	answer := func(data string, err error) func(context.Context) ([]byte, error) {
		return func(context.Context) ([]byte, error) { asked++; return []byte(data), err }
	}
	good := `{"version":1,"madeAt":"2027-01-02T06:00:00Z","images":[{"image":"docker.io/library/a:1"}]}`
	for _, step := range []struct {
		name  string
		after time.Duration
		data  string
		err   error
		ok    bool
		asked int
	}{
		{"no answer, and none kept", 0, "", errors.New("offline"), false, 1},
		{"not asked again at once", 30 * time.Minute, good, nil, false, 1},
		{"an hour later", time.Hour, good, nil, true, 2},
		{"kept that day", 10 * time.Hour, "", errors.New("not asked"), true, 2},
		{"the next day, no answer: the last one stays", 24 * time.Hour, "", errors.New("offline"), true, 3},
		{"a form it doesn't know: the last one stays", 26 * time.Hour, `{"version":2}`, nil, true, 4},
		{"the clock went back", -time.Hour, good, nil, true, 5},
	} {
		l, ok := Keep(t.Context(), root, now.Add(step.after), answer(step.data, step.err))
		if ok != step.ok || asked != step.asked || ok && len(l.Images) != 1 {
			t.Errorf("%s: %v (%d images), asked %d times; want %v, %d", step.name, ok, len(l.Images), asked, step.ok, step.asked)
		}
	}
}

// With nowhere to keep it, nobody is asked at every look.
func TestAListThatCannotBeKeptIsNotAskedFor(t *testing.T) {
	root := filepath.Join(t.TempDir(), "a file")
	if err := os.WriteFile(root, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := Keep(t.Context(), root, time.Now(), func(context.Context) ([]byte, error) {
		t.Error("asked")
		return nil, nil
	}); ok {
		t.Error("a list from nowhere")
	}
}
