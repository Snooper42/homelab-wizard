package companion

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// The app takes an ask once; with it closed the asker is told, and nothing is
// left to update it later.
func TestAskUpdate(t *testing.T) {
	root := t.TempDir()
	if err := AskUpdate(context.Background(), root, "iPad", 300*time.Millisecond); !errors.Is(err, ErrAppClosed) {
		t.Fatalf("no app open: %v", err)
	}
	if _, err := os.Stat(updateAskedPath(root)); !os.IsNotExist(err) {
		t.Fatal("the ask was left behind")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan UpdateAsked, 2)
	go FollowUpdateAsk(ctx, root, 20*time.Millisecond, func(a UpdateAsked) { got <- a })
	if err := AskUpdate(context.Background(), root, "Sam's\niPad", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if a := <-got; a.From != "Sam's iPad" {
		t.Errorf("asked by %q", a.From)
	}
	select {
	case a := <-got:
		t.Errorf("taken twice: %+v", a)
	case <-time.After(100 * time.Millisecond):
	}
}

// One left over (the app closed as it came), or one from the future, updates nothing.
func TestTakeUpdateAskTooOld(t *testing.T) {
	root := t.TempDir()
	for _, off := range []time.Duration{-updateAskFor - time.Second, 2 * time.Minute} {
		if err := os.MkdirAll(root+"/data", 0o700); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(off).UTC().Format(time.RFC3339Nano)
		if err := os.WriteFile(updateAskedPath(root), []byte(`{"at":"`+at+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if a, ok := TakeUpdateAsk(root, time.Now()); ok {
			t.Errorf("%v off was taken: %+v", off, a)
		}
	}
	if _, ok := TakeUpdateAsk(root, time.Now()); ok {
		t.Error("nothing asked, something taken")
	}
}
