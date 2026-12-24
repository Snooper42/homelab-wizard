package servecmd

import (
	"context"
	"testing"
	"time"
)

// The report says it's still at it while it's made, and nothing after: the answer is written by then.
func TestStillAtSaysSoUntilTheWorkEnds(t *testing.T) {
	said := make(chan int, 100)
	stillAt(context.Background(), time.Millisecond, func(n int) { said <- n }, func() {
		for want := 1; want <= 3; want++ {
			if n := <-said; n != want {
				t.Fatalf("still(%d), want %d", n, want)
			}
		}
	})
	for len(said) > 0 {
		<-said
	}
	time.Sleep(20 * time.Millisecond)
	if len(said) != 0 {
		t.Error("it went on saying so after the work ended")
	}
}

// A browser that left (its request ended) is told nothing more, with the work still running.
func TestStillAtStopsWithItsCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	stillAt(ctx, time.Hour, func(int) { calls++ }, func() {})
	if calls != 0 {
		t.Errorf("called %d times", calls)
	}
}
