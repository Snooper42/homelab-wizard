package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTheAgentShowsTheItemWhenAsked(t *testing.T) {
	g := TrayGuard{Dir: t.TempDir()}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	shown := make(chan bool, 1)
	go func() { shown <- g.Wait(ctx, 10*time.Millisecond) }()
	select {
	case <-shown:
		t.Fatal("shown before anything asked for it")
	case <-time.After(100 * time.Millisecond):
	}
	if !AskForTray(g.Dir, 10*time.Second) || !<-shown {
		t.Fatal("asked for, and no agent took it")
	}
	// Opening the app again: the item is there, and no helper is started beside it.
	go g.Taken(ctx, 10*time.Millisecond)
	if !AskForTray(g.Dir, 10*time.Second) {
		t.Error("asked again while shown, the agent did not answer")
	}
	// It came up well, so the agent's next start may show it, at login too.
	g.Done()
	if err := os.WriteFile(filepath.Join(g.Dir, trayAtLogin), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !g.Wait(ctx, time.Millisecond) {
		t.Error("not shown at login")
	}
}

// An item that took the agent down with it: the agent starts without it, and the app's own helper shows it.
func TestAnItemThatEndedTheAgentIsLeftOut(t *testing.T) {
	g := TrayGuard{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(g.Dir, trayAtLogin), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !g.Wait(context.Background(), time.Millisecond) {
		t.Fatal("not shown at login")
	}
	if g.Wait(context.Background(), time.Millisecond) {
		t.Error("tried again right after it took the agent down")
	}
	if AskForTray(g.Dir, 300*time.Millisecond) {
		t.Error("said an agent took the request with none there")
	}
	if _, err := os.Stat(filepath.Join(g.Dir, trayWanted)); err == nil {
		t.Error("a request nobody took is left behind")
	}
	// The next day it is tried again.
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(g.Dir, trayStarting), old, old); err != nil {
		t.Fatal(err)
	}
	if !g.Wait(context.Background(), time.Millisecond) {
		t.Error("never tried again")
	}
}

// What the app leaves for the agent is what the agent looks for, in this account's own folder, and with no such folder
// (no home) nothing is asked and nothing is written elsewhere.
func TestTheTrayAtLoginMark(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, home)
	}
	if TrayAtLoginAsked() {
		t.Fatal("asked for before anyone did")
	}
	if err := os.MkdirAll(TrayDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(TrayAtLoginFile(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !TrayAtLoginAsked() {
		t.Error("the mark is there and not seen")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if !(TrayGuard{Dir: TrayDir()}).Wait(ctx, time.Millisecond) {
		t.Error("the agent looks for another mark than the app leaves")
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, "")
	}
	if f := TrayAtLoginFile(); f != "" || TrayAtLoginAsked() {
		t.Errorf("with no folder of this account's own, the mark is %q", f)
	}
}
