package docker

import (
	"context"
	"errors"
	"time"
)

// ErrFrozen is an engine that is open but gives no answer at all: asked
// without a limit, it holds whoever asks for good (the watchdog, and with it
// the nightly backup).
var ErrFrozen = errors.New("the engine doesn't answer")

// AnswerWait is how long a command or the watchdog gives the engine to answer
// a short read (its info, its containers), well past a slow start's; tests
// shorten it.
var AnswerWait = time.Minute

// Answer is what ask reads, or ErrFrozen when the engine hasn't answered it
// within wait, or the caller's own limit when that is shorter.
func Answer[T any](ctx context.Context, wait time.Duration, ask func(context.Context) (T, error)) (T, error) {
	within, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	v, err := ask(within)
	if err != nil && errors.Is(within.Err(), context.DeadlineExceeded) {
		err = ErrFrozen
	}
	return v, err
}
