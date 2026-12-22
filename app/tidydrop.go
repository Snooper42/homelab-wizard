package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Files dropped on Library's window (Wails' own file drop: real paths, never
// an upload through the page), or chosen with Choose files…, wait here until
// Organize files them (inbox.py organize). Each is kept by an ID: the page
// organizes IDs, so it can never make Library move a file nobody dropped or
// chose.

// TidyStaged is one file or folder waiting to be organized.
type TidyStaged struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Dir  bool   `json:"dir"`
	// Kind is the library it looks like it belongs in: music, movies, tv,
	// books or audiobooks; "" when nothing in it is media.
	Kind string `json:"kind"`
}

type stagedItem struct {
	TidyStaged
	path string
}

var staged struct {
	mu    sync.Mutex
	items []stagedItem
	next  int
}

// stageLimit is how many files wait at once: a drop of a whole drive is
// not what Organize is for.
const stageLimit = 200

// onFileDrop is Wails' drop; tests drop for it.
var onFileDrop = runtime.OnFileDrop

// multipleFilesDialog is the system's file picker; tests choose for it.
var multipleFilesDialog = runtime.OpenMultipleFilesDialog

// stage adds paths to what waits (a path already there once), and tells the
// window.
func (a *App) stage(paths []string) []TidyStaged {
	staged.mu.Lock()
	for _, p := range paths {
		p = filepath.Clean(p)
		info, err := os.Stat(p)
		if err != nil || len(staged.items) >= stageLimit || slices.ContainsFunc(staged.items, func(s stagedItem) bool { return s.path == p }) {
			continue
		}
		staged.next++
		size, kind := measure(p, info)
		staged.items = append(staged.items, stagedItem{TidyStaged{ID: "s" + strconv.Itoa(staged.next), Name: filepath.Base(p), Size: size, Dir: info.IsDir(), Kind: kind}, p})
	}
	out := stagedList()
	staged.mu.Unlock()
	if a.ctx != nil {
		emitEvent(a.ctx, "tidy:staged", out)
	}
	return out
}

func stagedList() []TidyStaged {
	out := make([]TidyStaged, len(staged.items))
	for i, s := range staged.items {
		out[i] = s.TidyStaged
	}
	return out
}

// TidyStaged is what waits to be organized.
func (a *App) TidyStaged() []TidyStaged {
	staged.mu.Lock()
	defer staged.mu.Unlock()
	return stagedList()
}

// TidyChooseFiles is Choose files…: the system's picker, its files staged.
func (a *App) TidyChooseFiles() ([]TidyStaged, error) {
	paths, err := multipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose music, films, shows or books to organize"})
	if err != nil {
		return nil, err
	}
	return a.stage(paths), nil
}

// TidyUnstage takes one off (its ×); "" takes them all off.
func (a *App) TidyUnstage(id string) []TidyStaged {
	staged.mu.Lock()
	staged.items = slices.DeleteFunc(staged.items, func(s stagedItem) bool { return id == "" || s.ID == id })
	out := stagedList()
	staged.mu.Unlock()
	return out
}

// chosenBios is the folder or zip TidyChooseBios last picked (staged.mu keeps it).
var chosenBios string

// TidyChooseBios is Add BIOS files…: the system's picker, for a zip or else a folder. It answers whether one was
// picked; the job then asks for it as library.ChosenBios.
func (a *App) TidyChooseBios(zip bool) (bool, error) {
	var p string
	var err error
	if zip {
		p, err = fileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a zip with BIOS files in it", Filters: []runtime.FileFilter{{DisplayName: "Zip files", Pattern: "*.zip"}}})
	} else {
		p, err = directoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder with BIOS files in it"})
	}
	if err != nil || p == "" {
		return false, err
	}
	staged.mu.Lock()
	chosenBios = p
	staged.mu.Unlock()
	return true, nil
}

// stagedPaths are the paths of the IDs, in order; an ID not waiting is an
// error, as is none.
func stagedPaths(ids []string) ([]string, error) {
	staged.mu.Lock()
	defer staged.mu.Unlock()
	var out []string
	if len(ids) == 1 && ids[0] == library.ChosenBios {
		if chosenBios == "" {
			return nil, errStagedGone
		}
		return []string{chosenBios}, nil
	}
	for _, id := range ids {
		i := slices.IndexFunc(staged.items, func(s stagedItem) bool { return s.ID == id })
		if i < 0 {
			return nil, errStagedGone
		}
		out = append(out, staged.items[i].path)
	}
	if len(out) == 0 {
		return nil, errStagedGone
	}
	return out, nil
}

type stagedErr string

func (e stagedErr) Error() string { return string(e) }

const errStagedGone = stagedErr("those files aren't waiting to be organized any more: drop them again")

var (
	audioExt    = extSet(".mp3 .flac .m4a .aac .ogg .opus .wav .alac .aiff .wma")
	spokenExt   = extSet(".m4b")
	videoExt    = extSet(".mkv .mp4 .m4v .avi .mov .wmv .webm .ts")
	bookExt     = extSet(".epub .mobi .azw3 .azw .pdf .cbz .cbr")
	episodeName = regexp.MustCompile(`(?i)\bs\d{1,2}e\d{1,3}\b|\b\d{1,2}x\d{2}\b`)
)

func extSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, e := range strings.Fields(s) {
		out[e] = true
	}
	return out
}

// measure is a staged path's size and the library it looks like it goes
// in, from its files' kinds (a folder: up to 2,000 of them).
func measure(p string, info fs.FileInfo) (int64, string) {
	count := map[string]int{}
	var size int64
	look := func(path string, n int64) {
		size += n
		ext := strings.ToLower(filepath.Ext(path))
		switch {
		case spokenExt[ext]:
			count["audiobooks"]++
		case audioExt[ext]:
			count["music"]++
		case videoExt[ext] && episodeName.MatchString(path):
			count["tv"]++
		case videoExt[ext]:
			count["movies"]++
		case bookExt[ext]:
			count["books"]++
		}
	}
	if !info.IsDir() {
		look(p, info.Size())
	} else {
		seen := 0
		_ = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if seen++; seen > 2000 {
				return filepath.SkipAll
			}
			if i, err := d.Info(); err == nil {
				look(path, i.Size())
			}
			return nil
		})
	}
	kind, most := "", 0
	for _, k := range library.OrganizeKinds[:5] {
		if count[k] > most {
			kind, most = k, count[k]
		}
	}
	return size, kind
}

// dropped is a drop on the window: it waits to be organized, unless this window mirrors another
// computer's homelab, where these files aren't (the host organizes what's dropped on its own).
func (a *App) dropped(paths []string) {
	if hostMirror.get() != nil {
		return
	}
	a.stage(paths)
}
