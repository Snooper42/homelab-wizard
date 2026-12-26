//go:build !darwin || cgo

// Package tray is the menu bar item (macOS) or tray icon (Windows, Linux):
// how the homelab is doing, quick links to its apps, a backup, and a way
// back into Homelab Wizard. One at a time: inside the background agent on a
// Mac (Beside), else as its own process.
package tray

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/crash"
	"github.com/Snooper42/homelab-wizard/internal/engine"
	"github.com/Snooper42/homelab-wizard/internal/settings"
)

// Commit and Repo are the build this tray belongs to and where its builds
// are published, set with -ldflags "-X .../internal/tray.Commit=..."; empty in a
// local build, which is never offered an app update.
var Commit, Repo, Version string

// lookEvery is how old the app's last look for updates (found.json) may be
// before the tray looks itself: with the window closed, the same 15
// minutes as the app's.
const lookEvery = 15 * time.Minute

// slots is how many lines the Open an app submenu has room for: the
// categories' names and their apps.
const slots = 48

// lookSlots is how many lines say what needs a look, one per app.
const lookSlots = 3

// Run shows the item until Quit. openWizard opens the app on a screen
// ("choose" or "status").
func Run(openWizard func(screen string)) {
	if root := core.Root(); root != "" {
		_ = crash.Watch(filepath.Join(root, "scripts", "logs"), "tray", Version)
	}
	show(openWizard, 0, func() {})
}

// run is the item itself, until it is quit, and quit ends it; tests stand in for run, and an item inside the app's own
// window process (InWindow) has its own two: there systray.Quit would quit the app, asking first.
var (
	run  = systray.Run
	quit = systray.Quit
)

// show is the item until Quit; ended runs once as it goes. An item already
// there has wait to go first (it was just asked to quit); false when it
// stays, and nothing was shown.
func show(openWizard func(screen string), wait time.Duration, ended func()) bool {
	// A socket in this account's own folder (core.ListenTray): another
	// account can neither quit this item nor start first and keep it away.
	l, err := core.ListenTray()
	for end := time.Now().Add(wait); errors.Is(err, core.ErrTrayRunning) && time.Now().Before(end); l, err = core.ListenTray() {
		time.Sleep(200 * time.Millisecond)
	}
	switch {
	case errors.Is(err, core.ErrTrayRunning):
		return false // another one is running
	case err != nil:
		// No socket (said in the log): the item still shows, and homelab
		// quit cannot reach it.
		fmt.Fprintln(os.Stderr, "homelab-tray: no quit socket:", err)
	default:
		defer l.Close()
		go quitWhenAsked(l)
	}
	// macOS ending the process (a logout) calls ended itself, and nothing
	// after it runs. Quit there only stops the item, and run returns.
	var once sync.Once
	bye := func() { once.Do(ended) }
	run(func() { onReady(openWizard) }, bye)
	bye()
	return true
}

// quitWhenAsked quits the tray when a "quit" line arrives on its address
// (core.QuitTray, from homelab quit).
func quitWhenAsked(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		_ = c.SetReadDeadline(time.Now().Add(time.Second))
		buf := make([]byte, 16)
		n, _ := c.Read(buf)
		c.Close()
		if strings.TrimSpace(string(buf[:n])) == "quit" {
			quit()
			return
		}
	}
}

// setIcon draws the icon in the colour picked in Appearance, or the usual
// one: a template on the Mac, which macOS colours to suit the menu bar.
// attention adds the dot that says something needs a look, except on the
// Mac's template icon, where the Dock's count says it.
func setIcon(a Appearance, attention bool) {
	ink, picked := a.IconInk()
	switch {
	case runtime.GOOS == "darwin" && !picked:
		icon := iconPNG(templateInk, false)
		systray.SetTemplateIcon(icon, icon)
	case !picked:
		ink = blueInk
		fallthrough
	default:
		if runtime.GOOS == "windows" {
			systray.SetIcon(ico(iconPNG(ink, attention)))
		} else {
			systray.SetIcon(iconPNG(ink, attention))
		}
	}
}

func onReady(openWizard func(string)) {
	if !inWindow {
		hideDockIcon()
	}
	m := newMenu(core.Root())
	// A change the engine reports refreshes the menu at once; the minute's
	// tick is for what it does not report (backups, alerts, updates).
	changed := make(chan struct{}, 1)
	go engine.Follow(context.Background(), m.root, func(c engine.Change) {
		// The agent's Status after the change: the menu draws it without
		// asking again.
		m.pushed.Store(c.Status)
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	go func() {
		m.refresh()
		tick := time.NewTicker(time.Minute)
		// The icon's colour follows Settings › Appearance within a moment.
		looks := time.NewTicker(2 * time.Second)
		for {
			select {
			case <-looks.C:
				m.lookAgain()
			case <-tick.C:
				m.refresh()
			case <-changed:
				m.refresh()
			case <-m.summary.ClickedCh:
				m.clicked(m.summary, openWizard)
			case <-m.open.ClickedCh:
				m.clicked(m.open, openWizard)
			case <-m.alert.ClickedCh:
				m.clicked(m.alert, openWizard)
			case <-m.failing.ClickedCh:
				m.clicked(m.failing, openWizard)
			case <-m.lastBackup.ClickedCh:
				m.clicked(m.lastBackup, openWizard)
			case <-m.looks[0].ClickedCh:
				m.clicked(m.looks[0], openWizard)
			case <-m.looks[1].ClickedCh:
				m.clicked(m.looks[1], openWizard)
			case <-m.looks[2].ClickedCh:
				m.clicked(m.looks[2], openWizard)
			case <-m.every.ClickedCh:
				m.clicked(m.every, openWizard)
			case <-m.update.ClickedCh:
				m.clicked(m.update, openWizard)
			case <-m.backupNow.ClickedCh:
				m.clicked(m.backupNow, openWizard)
			case <-m.updateNow.ClickedCh:
				m.clicked(m.updateNow, openWizard)
			case <-m.pause.ClickedCh:
				m.clicked(m.pause, openWizard)
			case <-m.awake.ClickedCh:
				m.clicked(m.awake, openWizard)
			case <-m.quit.ClickedCh:
				// Quit stops the whole homelab, so the app asks first;
				// homelab quit then quits this item too.
				openWizard("quit")
			}
		}
	}()
}

// KeepAwake reports whether the homelab keeps this machine awake on power:
// KEEP_AWAKE in the homelab at root, on unless it says false.
func KeepAwake(root string) bool {
	return !strings.EqualFold(strings.TrimSpace(core.Env(root)["KEEP_AWAKE"]), "false")
}

// SetKeepAwake turns KEEP_AWAKE on or off, as Settings does; the awake job
// follows it within a minute.
func SetKeepAwake(root string, on bool) error {
	return settings.Save(root, map[string]string{"KEEP_AWAKE": strconv.FormatBool(on)})
}

// openURL opens an app's address in the default browser: http or https
// only, so nothing else (a file, another app's scheme, text that would read
// as an option) reaches the system's opener.
func openURL(u string) {
	if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		return
	}
	switch goos {
	case "darwin":
		_ = start(exec.Command("open", u))
	case "windows":
		_ = start(exec.Command("rundll32", "url.dll,FileProtocolHandler", u))
	default:
		_ = start(exec.Command("xdg-open", u))
	}
}

// goos and start are the system and how a program starts; tests replace them.
var (
	goos  = runtime.GOOS
	start = (*exec.Cmd).Start
)
