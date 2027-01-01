package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/core"
)

// Home and the app's page offer Undo, not Start, for an app whose rollback was cut short, until it is undone.
func TestStatusSaysARollbackWasCutShort(t *testing.T) {
	root := cutForReal(t)
	half := func() bool {
		t.Helper()
		st, err := core.Status(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(st.Apps, func(a api.AppStatus) bool { return a.ID == "ntfy" })
		return i >= 0 && st.Apps[i].HalfPutBack
	}
	cutApp(t, root, false, time.Now().Add(-time.Hour))
	if !half() {
		t.Error("not said")
	}
	if out, code := homelabCmd(t, root, "", "rollback", "ntfy", "--undo", "--apply"); code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if half() {
		t.Error("still said after it was undone")
	}
}
