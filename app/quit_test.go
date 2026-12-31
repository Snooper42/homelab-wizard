package main

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/turn"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Quitting asks once whether to stop the homelab; Quit and Stop runs
// homelab quit and closes, Cancel keeps the window. The tray's Quit
// Homelab Wizard… asks the same, and an app update's restart never asks.
func TestQuitAsksOnce(t *testing.T) {
	a, w := testApp(t, running("homelab_security", "ntfy"))
	ran := filepath.Join(a.root, "ran.txt")
	if goruntime.GOOS == "windows" {
		os.WriteFile(filepath.Join(a.root, "homelab.cmd"), []byte("@echo off\r\necho %* >> \""+ran+"\"\r\n"), 0o755)
	} else {
		os.WriteFile(filepath.Join(a.root, "homelab"), []byte("#!/bin/sh\necho \"$*\" >> '"+ran+"'\n"), 0o755)
	}
	if _, err := a.Status(); err != nil {
		t.Fatal(err)
	}
	var asked []runtime.MessageDialogOptions
	answer := "Cancel"
	messageDialog = func(_ context.Context, o runtime.MessageDialogOptions) (string, error) {
		asked = append(asked, o)
		return answer, nil
	}
	if !a.beforeClose(context.Background()) || len(asked) != 1 {
		t.Fatalf("Cancel did not keep the window (asked %d times)", len(asked))
	}
	q := asked[0]
	if q.Title != "Quit Homelab Wizard and stop the homelab?" || !slices.Equal(q.Buttons, []string{"Quit and Stop", "Cancel"}) || !strings.HasPrefix(q.Message, "Your 1 app goes offline, on "+host.Current().Machine+" and on your phones") {
		t.Fatalf("the question: %+v", q)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("Cancel ran a command")
	}

	// From the tray: the same question, and Quit and Stop quits.
	answer = "Quit and Stop"
	a.quitIfAsked()
	if !w.quitting() || len(asked) != 2 {
		t.Fatalf("Quit and Stop from the tray: quit %v, asked %d times", w.quitting(), len(asked))
	}
	var got []byte
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if got, _ = os.ReadFile(ran); len(got) > 0 {
			break
		}
	}
	if !strings.Contains(string(got), "quit --apply") {
		t.Fatalf("Quit and Stop ran %q, not homelab quit --apply", got)
	}
	// Wails then closes the window: asked once only.
	if a.beforeClose(context.Background()) || len(asked) != 2 {
		t.Fatalf("closing after Quit and Stop asked again (%d)", len(asked))
	}
	if a.Screen() != "" {
		t.Fatal("Screen")
	}
}

// Quit and Stop ends what the homelab is in the middle of, the agent's nightly backup too: the question names it, from
// the window and the tray, and either answer still works. With no job, nothing is added.
func TestQuitNamesTheJobItWouldEnd(t *testing.T) {
	a, w := testApp(t, running("homelab_security", "ntfy"))
	said, answer := "", "Cancel"
	messageDialog = func(_ context.Context, o runtime.MessageDialogOptions) (string, error) {
		said = o.Message
		return answer, nil
	}
	for what, want := range map[string]string{
		"a backup":           "A backup is still running and would be left half done.",
		"the nightly update": "The nightly update is still running",
		"Updating Immich":    "“Updating Immich” is still running",
	} {
		release, err := turn.Hold(context.Background(), a.root, what)
		if err != nil {
			t.Fatal(err)
		}
		if !a.beforeClose(context.Background()) || !strings.HasPrefix(said, want) || !strings.Contains(said, "offline, on "+host.Current().Machine) {
			t.Errorf("during %s: %q", what, said)
		}
		release()
	}
	if !a.beforeClose(context.Background()) || strings.Contains(said, "still running") {
		t.Errorf("with no job: %q", said)
	}
	release, err := turn.Hold(context.Background(), a.root, "a backup")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	answer = "Quit and Stop"
	a.quitIfAsked()
	if !strings.HasPrefix(said, "A backup is still running") || !w.quitting() {
		t.Errorf("from the tray, quit %v: %q", w.quitting(), said)
	}
}

// DEV-22: on the PC, × and Quit did nothing. There the question is asked once the close is held back: the close
// returns at once, the question shows, a second × while it is open adds none, Cancel keeps the window, and Quit and
// Stop quits, the close Wails asks again then going through without a question.
func TestWindowsAsksAfterTheClose(t *testing.T) {
	a, w := testApp(t, running("homelab_security", "ntfy"))
	askOffClose = true
	if _, err := a.Status(); err != nil {
		t.Fatal(err)
	}
	asked := make(chan runtime.MessageDialogOptions, 4)
	answers := make(chan string)
	messageDialog = func(_ context.Context, o runtime.MessageDialogOptions) (string, error) {
		asked <- o
		return <-answers, nil
	}
	if !a.beforeClose(context.Background()) {
		t.Fatal("the close went through before the question")
	}
	q := <-asked
	if q.Title != "Quit Homelab Wizard and stop the homelab?" {
		t.Fatalf("the question: %+v", q)
	}
	if !a.beforeClose(context.Background()) || len(asked) != 0 {
		t.Fatal("a second × while the question is open asked again")
	}
	answers <- "No" // Windows' own buttons: Yes and No
	for end := time.Now().Add(5 * time.Second); a.asking.Load() && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if w.quitting() || a.quitting.Load() {
		t.Fatal("No quit")
	}
	quit := make(chan bool, 1)
	quitApp = func(ctx context.Context) { quit <- !a.beforeClose(ctx) } // Wails' Quit asks beforeClose again
	a.beforeClose(context.Background())
	<-asked
	answers <- "Yes"
	select {
	case closed := <-quit:
		if !closed {
			t.Fatal("after Yes, the close Wails asks again was held")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Yes did not quit")
	}
	if len(asked) != 0 {
		t.Fatal("asked again after Yes")
	}
}

// Showing another computer's homelab, quitting asks only whether to close this window: it says that homelab keeps
// running, and never stops it (DEV-22: "never offer to stop the Mac's homelab from the PC").
func TestQuittingAMirrorNeverStopsTheHost(t *testing.T) {
	a, w := testApp(t, running("homelab_security", "ntfy"))
	ran := filepath.Join(a.root, "ran.txt")
	if goruntime.GOOS == "windows" {
		os.WriteFile(filepath.Join(a.root, "homelab.cmd"), []byte("@echo off\r\necho %* >> \""+ran+"\"\r\n"), 0o755)
	} else {
		os.WriteFile(filepath.Join(a.root, "homelab"), []byte("#!/bin/sh\necho \"$*\" >> '"+ran+"'\n"), 0o755)
	}
	hostMirror.set(&mirrorConf{URL: "https://mac.example:8099", Token: "t", Host: "Mac mini", Via: "tailscale"})
	t.Cleanup(func() { hostMirror.set(nil) })
	var asked []runtime.MessageDialogOptions
	messageDialog = func(_ context.Context, o runtime.MessageDialogOptions) (string, error) {
		asked = append(asked, o)
		return "Quit", nil
	}
	if a.beforeClose(context.Background()) || len(asked) != 1 {
		t.Fatalf("Quit kept the window (asked %d)", len(asked))
	}
	q := asked[0]
	if q.Title != "Quit Homelab Wizard?" || q.Message != "The homelab on Mac mini keeps running." || !slices.Equal(q.Buttons, []string{"Quit", "Cancel"}) {
		t.Fatalf("the question: %+v", q)
	}
	if strings.Contains(q.Title+q.Message, "stop") {
		t.Fatal("offers to stop the host's homelab")
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("ran homelab quit while showing another computer's homelab")
	}
	_ = w
}
