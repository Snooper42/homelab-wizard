//go:build !darwin || cgo

package tray

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"
	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/host"
)

// menu is the tray's menu, as in the mockup the owner approved: how the
// homelab is, at a glance (a dot and the apps running, then how many need
// a look); only what needs a look (each app, the watchdog, an alert, the
// last backup, an update); then Open Homelab Wizard, the apps by category,
// the jobs, Keep … awake, and Quit.
type menu struct {
	root      string
	look      Appearance
	attention bool

	summary, status                          *systray.MenuItem
	looks                                    [lookSlots]*systray.MenuItem
	failing, alert, lastBackup, update       *systray.MenuItem
	open, header, every                      *systray.MenuItem
	backupNow, updateNow, pause, awake, quit *systray.MenuItem

	mu      sync.Mutex
	items   []*systray.MenuItem
	targets []string // each line's address in Open an app; "" opens Status
	dots    map[*systray.MenuItem]Dot

	paused              atomic.Bool
	backingUp, updating atomic.Bool
	found               Found                      // the last look for updates
	pushed              atomic.Pointer[api.Status] // the agent's Status with the last change, for the next refresh
	checked             time.Time                  // the last good reading
	cat                 *catalog.Catalog
	catRead             time.Time
}

func newMenu(root string) *menu {
	m := &menu{root: root, look: LoadAppearance(), dots: map[*systray.MenuItem]Dot{}}
	setIcon(m.look, m.attention)
	systray.SetTooltip("Homelab Wizard")
	// The first line reads as a heading and opens Status; the one under
	// it is its grey subtitle. Every line up to the first separator has a
	// mark, so their words line up.
	m.summary = systray.AddMenuItem("Checking…", "Click for Status")
	m.setDot(m.summary, DotOff)
	m.status = systray.AddMenuItem("", "")
	m.status.Disable()
	m.setDot(m.status, DotNone)
	m.status.Hide()
	for i := range m.looks {
		m.looks[i] = systray.AddMenuItem("", "Click for Status")
		m.looks[i].Hide()
	}
	m.failing = systray.AddMenuItem("", "Checks the watchdog alerted about; click for Status")
	m.failing.Hide()
	m.alert = systray.AddMenuItem("", "The newest alert from the last 12 hours; click for Status")
	m.alert.Hide()
	m.lastBackup = systray.AddMenuItem("", "The nightly backup; click for Backups")
	m.lastBackup.Hide()
	m.update = systray.AddMenuItem("", "Opens Homelab Wizard and updates it: the homelab files, then the app")
	m.update.Hide()
	systray.AddSeparator()
	m.open = systray.AddMenuItem("Open Homelab Wizard", "")
	m.header = systray.AddMenuItem("Open an app", "")
	m.items, m.targets = make([]*systray.MenuItem, slots), make([]string, slots)
	for i := range m.items {
		m.items[i] = m.header.AddSubMenuItem("", "")
		m.items[i].Hide()
		go func(i int) {
			for range m.items[i].ClickedCh {
				m.mu.Lock()
				target := m.targets[i]
				m.mu.Unlock()
				if target != "" {
					openURL(target)
				} else {
					m.every.ClickedCh <- struct{}{}
				}
			}
		}(i)
	}
	m.header.AddSeparator()
	m.every = m.header.AddSubMenuItem(everyApp(), "Status, with every app and what it is doing")
	systray.AddSeparator()
	m.backupNow = systray.AddMenuItem("Back up now", "Dump databases and copy .env (homelab backup)")
	m.updateNow = systray.AddMenuItem("Update apps now", "Update every app the nightly update would, now (homelab update --all)")
	m.pause = systray.AddMenuItem("Pause nightly updates", "Each night at 4:00 the apps with a newer image update, after a backup")
	// Ticked while the homelab keeps this machine awake on power
	// (KEEP_AWAKE, on unless turned off), so it is never a surprise.
	m.awake = systray.AddMenuItemCheckbox(host.Current().KeepAwakeItem(), "The apps stay reachable; the screen still turns off (KEEP_AWAKE in Settings)", KeepAwake(root))
	systray.AddSeparator()
	m.quit = systray.AddMenuItem("Quit Homelab Wizard…", "Stops the homelab: the apps, the background jobs, and this item; asks first")
	return m
}

// everyApp is the submenu's last line, which opens Status: on a Mac it
// says where, elsewhere an ellipsis does, as the mockup has it.
func everyApp() string {
	if runtime.GOOS == "darwin" {
		return "Every app, in Homelab Wizard"
	}
	return "Every app…"
}

// setDot shows d beside item, when it changed: an .ico on Windows, a PNG
// elsewhere.
func (m *menu) setDot(item *systray.MenuItem, d Dot) {
	if old, ok := m.dots[item]; ok && old == d {
		return
	}
	m.dots[item] = d
	icon := dotPNG(d)
	if runtime.GOOS == "windows" {
		icon = ico(icon)
	}
	item.SetIcon(icon)
}

// catalogNow is the homelab's catalog, read again every ten minutes, for
// the apps' categories.
func (m *menu) catalogNow() *catalog.Catalog {
	if m.cat == nil || time.Since(m.catRead) > 10*time.Minute {
		if c, err := core.Catalog(m.root); err == nil {
			m.cat, m.catRead = c, time.Now()
		}
	}
	return m.cat
}

// refresh reads the homelab again and shows it.
func (m *menu) refresh() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// The app's last look for updates; with the window closed it is not
	// kept fresh, so the tray looks itself.
	m.found = LoadFound()
	if Commit != "" && time.Now().Round(0).Sub(m.found.Looked.Round(0)) >= lookEvery {
		m.found = look(ctx, m.root)
		_ = SaveFound(m.found)
	}
	now := time.Now()
	r := read(ctx, m.root, m.catalogNow(), m.found, now, m.pushed.Swap(nil))
	if r.Read {
		m.checked = now
	}
	if r.Attention != m.attention {
		m.attention = r.Attention
		setIcon(m.look, m.attention)
	}
	m.summary.SetTitle(r.Summary)
	m.setDot(m.summary, r.Dot)
	if r.Read {
		m.summary.Enable()
	} else {
		m.summary.Disable() // why it cannot read the homelab: nothing to open
	}
	if m.checked.IsZero() {
		m.status.Hide()
	} else {
		m.status.SetTitle(StatusLine(r.Needs, m.checked, now))
		m.status.Show()
	}
	for i, item := range m.looks {
		if i < len(r.Looks) {
			item.SetTitle(r.Looks[i])
			m.setDot(item, DotLook)
			item.Show()
		} else {
			item.Hide()
		}
	}
	if r.Updates != nil {
		m.paused.Store(r.Updates.Paused)
		m.pause.SetTitle(UpdatesTitle(*r.Updates))
	}
	for _, l := range []struct {
		item  *systray.MenuItem
		title string
		dot   Dot
	}{{m.failing, r.Failing, DotLook}, {m.alert, r.Alert, DotLook}, {m.lastBackup, r.Backup, r.BackupDot}, {m.update, r.Update, DotUpdate}} {
		if l.title != "" {
			l.item.SetTitle(l.title)
			m.setDot(l.item, l.dot)
			l.item.Show()
		} else {
			l.item.Hide()
		}
	}
	if r.FailingTip != "" {
		m.failing.SetTooltip(r.FailingTip)
	}
	tip := "Homelab: " + r.Summary
	if r.Savings != "" {
		tip += " · saves " + r.Savings + "/yr"
	}
	systray.SetTooltip(tip)
	m.awake.SetTitle(host.Current().KeepAwakeItem())
	if KeepAwake(m.root) {
		m.awake.Check()
	} else {
		m.awake.Uncheck()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, item := range m.items {
		if i < len(r.Entries) {
			e := r.Entries[i]
			m.targets[i] = e.URL
			item.SetTitle(e.Title)
			m.setDot(item, e.Dot)
			if e.Header {
				item.Disable()
			} else {
				item.Enable()
			}
			item.Show()
		} else {
			m.targets[i] = ""
			item.Hide()
		}
	}
	if len(r.Entries) > 0 {
		m.header.Show()
	} else {
		m.header.Hide()
	}
}

// lookAgain follows a colour picked in Settings › Appearance.
func (m *menu) lookAgain() {
	if now := LoadAppearance(); now != m.look {
		m.look = now
		setIcon(m.look, m.attention)
	}
}

// clicked does what a click on item asks.
func (m *menu) clicked(item *systray.MenuItem, openWizard func(string)) {
	switch item {
	case m.summary, m.open, m.alert, m.failing, m.looks[0], m.looks[1], m.looks[2], m.every:
		openWizard("status")
	case m.lastBackup:
		openWizard("backups")
	case m.update:
		openWizard("update")
	case m.backupNow:
		if m.backingUp.CompareAndSwap(false, true) {
			go func() {
				defer m.backingUp.Store(false)
				runBackup(m.backupNow, m.root)
			}()
		}
	case m.updateNow:
		if m.updating.CompareAndSwap(false, true) {
			go func() {
				defer m.updating.Store(false)
				runUpdateAll(m.updateNow, m.root)
			}()
		}
	case m.awake:
		on := !m.awake.Checked()
		if err := SetKeepAwake(m.root, on); err != nil {
			m.awake.SetTitle(shorten("Keep awake: "+err.Error(), 70))
			return
		}
		if on {
			m.awake.Check()
		} else {
			m.awake.Uncheck()
		}
	case m.pause:
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		s, err := core.SetUpdatesPaused(ctx, m.root, !m.paused.Load())
		cancel()
		if err != nil {
			m.pause.SetTitle(shorten("Updates: "+err.Error(), 70))
		} else {
			m.paused.Store(s.Paused)
			m.pause.SetTitle(UpdatesTitle(s))
		}
	}
}
