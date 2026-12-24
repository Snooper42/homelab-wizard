package main

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/dropin"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Drop anything: files dropped on any page but Library, or chosen, wait here
// until Add sends a copy to the app that keeps their kind (internal/dropin).
// As in tidydrop.go, each is kept by an ID: the page can only add what
// somebody dropped or chose.

// immichKeyName is where the key pasted for Immich is kept, in .env.
const immichKeyName = "IMMICH_API_KEY"

// DropFile is one file or folder waiting to be added.
type DropFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Files is how many are in a folder; 0 for a file.
	Files int `json:"files"`
	// To are the app IDs it can go to, installed ones only, best first.
	To []string `json:"to"`
	// Wants is the app that would keep it, when none here does.
	Wants string `json:"wants"`
}

// DropBox is what waits, and what is needed to add it.
type DropBox struct {
	Files []DropFile `json:"files"`
	// NeedsKey: Immich is here, and has given no key yet.
	NeedsKey bool `json:"needsKey"`
	// ImmichURL is where its keys are made.
	ImmichURL string `json:"immichUrl"`
}

// DropStep is how far a folder being added is.
type DropStep struct {
	ID   string `json:"id"`
	Done int    `json:"done"`
}

type dropItem struct {
	DropFile
	path string
	to   []string // installed or not
}

var drops struct {
	mu    sync.Mutex
	items []dropItem
	next  int
	stop  context.CancelFunc
}

var dropNames = map[string]string{dropin.Paperless: "Paperless-ngx", dropin.Immich: "Immich", dropin.Library: "Library"}

// droppedAnywhere is a drop on the window: it waits here, and the page says
// where it can go (on Library's own page: straight to Library's list). Not on
// a mirror, whose files aren't on the homelab's computer.
func (a *App) droppedAnywhere(paths []string) {
	if hostMirror.get() != nil {
		return
	}
	a.dropAdd(paths)
	if a.ctx != nil {
		emitEvent(a.ctx, "drop:files", a.DropBox())
	}
}

func (a *App) dropAdd(paths []string) {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	for _, p := range paths {
		p = filepath.Clean(p)
		info, err := os.Stat(p)
		if err != nil || len(drops.items) >= stageLimit || slices.ContainsFunc(drops.items, func(d dropItem) bool { return d.path == p }) {
			continue
		}
		to, files, size := dropin.Places(p, info)
		if !info.IsDir() {
			files = 0
		}
		drops.next++
		drops.items = append(drops.items, dropItem{DropFile{ID: "d" + strconv.Itoa(drops.next), Name: filepath.Base(p), Size: size, Files: files}, p, to})
	}
}

// dropApps are the web addresses of the apps here that take files, by ID.
func (a *App) dropApps() map[string]string {
	a.shownMu.Lock()
	apps := slices.Clone(a.shown)
	a.shownMu.Unlock()
	if len(apps) == 0 && a.ctx != nil {
		if st, err := a.Status(); err == nil {
			apps = st.Apps
		}
	}
	out := map[string]string{dropin.Library: ""}
	for _, s := range apps {
		if s.State != "missing" && (s.ID == dropin.Paperless || s.ID == dropin.Immich) {
			out[s.ID] = s.URL
		}
	}
	return out
}

// DropBox is what waits to be added.
func (a *App) DropBox() DropBox {
	apps := a.dropApps()
	box := DropBox{Files: []DropFile{}, ImmichURL: apps[dropin.Immich]}
	if _, ok := apps[dropin.Immich]; ok {
		box.NeedsKey = core.Env(a.root)[immichKeyName] == ""
	}
	drops.mu.Lock()
	defer drops.mu.Unlock()
	for _, d := range drops.items {
		f := d.DropFile
		f.To = []string{}
		for _, id := range d.to {
			if _, ok := apps[id]; ok {
				f.To = append(f.To, id)
			}
		}
		if len(f.To) == 0 && len(d.to) > 0 {
			f.Wants = dropNames[d.to[0]]
		}
		box.Files = append(box.Files, f)
	}
	return box
}

// DropChoose is Choose files…: the system's picker.
func (a *App) DropChoose() (DropBox, error) {
	paths, err := multipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose files to add"})
	if err != nil {
		return DropBox{}, err
	}
	a.dropAdd(paths)
	return a.DropBox(), nil
}

// DropOff takes one off (its ×); "" takes them all off.
func (a *App) DropOff(id string) DropBox {
	dropGone(id)
	return a.DropBox()
}

func dropGone(id string) {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	drops.items = slices.DeleteFunc(drops.items, func(d dropItem) bool { return id == "" || d.ID == id })
}

// DropSend adds one to an app it can go to: a copy, the file itself left
// where it is. Library's own wait in Library, which files them.
func (a *App) DropSend(id, to string) (dropin.Sent, error) {
	drops.mu.Lock()
	i := slices.IndexFunc(drops.items, func(d dropItem) bool { return d.ID == id })
	if i < 0 {
		drops.mu.Unlock()
		return dropin.Sent{}, errors.New("that file isn't waiting any more: drop it again")
	}
	item := drops.items[i]
	drops.mu.Unlock()
	apps := a.dropApps()
	if _, here := apps[to]; !here || !slices.Contains(item.to, to) {
		return dropin.Sent{}, errors.New("it can't go there")
	}
	if to == dropin.Library {
		a.dropped([]string{item.path})
		dropGone(id)
		return dropin.Sent{Added: 1}, nil
	}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	drops.mu.Lock()
	drops.stop = cancel
	drops.mu.Unlock()
	s, err := a.sender(apps)
	if err != nil {
		return dropin.Sent{}, err
	}
	s.Step = func(n int) { emitEvent(a.ctx, "drop:step", DropStep{id, n}) }
	sent, err := s.Send(ctx, item.path, to)
	if ctx.Err() != nil && a.ctx.Err() == nil {
		return sent, errors.New("stopped")
	}
	if err == nil {
		dropGone(id)
	}
	return sent, err
}

// DropStop stops the one being added, after the file it is on.
func (a *App) DropStop() {
	drops.mu.Lock()
	defer drops.mu.Unlock()
	if drops.stop != nil {
		drops.stop()
	}
}

// DropKey keeps the key pasted for Immich, once Immich has taken it.
func (a *App) DropKey(pasted string) (DropBox, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	s := dropin.Sender{ImmichURL: a.dropApps()[dropin.Immich]}
	if s.ImmichURL == "" {
		return DropBox{}, errors.New("Immich isn't running")
	}
	key, err := s.CheckKey(ctx, pasted)
	if err != nil {
		return DropBox{}, err
	}
	env, err := envfile.Load(filepath.Join(a.root, ".env"))
	if err != nil {
		return DropBox{}, err
	}
	env.Set(immichKeyName, key)
	if err := env.Save(); err != nil {
		return DropBox{}, err
	}
	return a.DropBox(), nil
}

// sender is where each app takes files: Paperless's consume folder as its
// compose file has it, Immich's address and key.
func (a *App) sender(apps map[string]string) (dropin.Sender, error) {
	env := core.Env(a.root)
	s := dropin.Sender{ImmichURL: apps[dropin.Immich], ImmichKey: env[immichKeyName]}
	c, err := core.Catalog(a.root)
	if err != nil {
		return s, err
	}
	if p, ok := c.Get(dropin.Paperless); ok {
		home, _ := os.UserHomeDir()
		for _, v := range p.Volumes {
			if r, err := v.Resolve(compose.MapLookup(maps.Clone(env)), p.File.Dir, home); err == nil && r.Bind && filepath.Base(v.Target) == "consume" {
				s.Consume = r.Source
			}
		}
	}
	return s, nil
}
