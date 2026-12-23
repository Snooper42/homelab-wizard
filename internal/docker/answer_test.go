package docker

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAnswer(t *testing.T) {
	const wait = 30 * time.Millisecond
	never := func(ctx context.Context) (string, error) { <-ctx.Done(); return "", errors.New("signal: killed") }
	if _, err := Answer(context.Background(), wait, never); !errors.Is(err, ErrFrozen) {
		t.Errorf("no answer: %v, want ErrFrozen", err)
	}
	refused := errors.New("connection refused")
	if _, err := Answer(context.Background(), wait, func(context.Context) (string, error) { return "", refused }); !errors.Is(err, refused) {
		t.Errorf("refused: %v", err)
	}
	if v, err := Answer(context.Background(), wait, func(context.Context) (string, error) { return "up", nil }); v != "up" || err != nil {
		t.Errorf("answered: %q, %v", v, err)
	}
	short, done := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer done()
	if _, err := Answer(short, time.Minute, never); !errors.Is(err, ErrFrozen) {
		t.Errorf("the caller's own limit passed: %v, want ErrFrozen", err)
	}
	// Whoever asked gave up: that is not the engine's doing.
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Answer(ctx, wait, never); errors.Is(err, ErrFrozen) {
		t.Error("a caller who left was told the engine is frozen")
	}
}
