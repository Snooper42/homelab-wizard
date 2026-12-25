//go:build darwin && menubar

package main

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>

static int holdAwake(IOPMAssertionID *id) {
	return IOPMAssertionCreateWithName(kIOPMAssertionTypePreventSystemSleep, kIOPMAssertionLevelOn,
		CFSTR("Homelab Wizard keeps the homelab's apps reachable"), id);
}
*/
import "C"

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/tray"
)

// The app's own agent (release.yml builds it with -tags menubar) shows the
// menu bar item and holds sleep off itself, so what runs all the time on a
// Mac is one program. Every other build of the CLI has neither.
func init() {
	jobscmd.MenuBar = true
	jobscmd.HoldAwake = func() (func(), error) {
		var id C.IOPMAssertionID
		if r := C.holdAwake(&id); r != 0 {
			return nil, fmt.Errorf("macOS would not hold off sleep (%#x)", uint32(r))
		}
		return func() { C.IOPMAssertionRelease(id) }, nil
	}
}

// around runs a command; the agent with the menu bar item beside it. macOS
// draws only from a process's main thread, so the agent takes another.
func around(ctx context.Context, stop context.CancelFunc, args []string, command func() int) int {
	if !slices.Contains(args, "agent") {
		return command()
	}
	ended := make(chan int, 1)
	go func() { ended <- command() }()
	show := make(chan struct{})
	guard := core.TrayGuard{Dir: core.TrayDir()}
	go func() {
		if !guard.Wait(ctx, 2*time.Second) {
			return
		}
		core.QuitTray() // the item of an older version, or the app's own helper
		close(show)
	}()
	select {
	case code := <-ended:
		return code
	case <-show:
	}
	// The agent ending (its restart, an update) ends the item with it.
	away := make(chan struct{})
	var quitting atomic.Bool
	go func() {
		code := <-ended
		guard.Done()
		close(away)
		if !quitting.Load() {
			os.Exit(code)
		}
	}()
	time.AfterFunc(time.Minute, guard.Done)
	go guard.Taken(ctx, 2*time.Second)
	if !tray.Beside(func() {
		// Asked to quit (homelab quit), or macOS is ending the process: the
		// agent puts its parts away first. That end is a clean one, which
		// launchd leaves until the next login.
		quitting.Store(true)
		guard.Done()
		stop()
		select {
		case <-away:
		case <-time.After(10 * time.Second):
		}
	}) {
		// Another item is there and stays: the agent goes on without one,
		// until it ends by itself (above).
		guard.Done()
		select {}
	}
	return 0
}
