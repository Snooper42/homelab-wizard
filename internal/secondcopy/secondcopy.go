// Package secondcopy keeps a plain copy of the folders the household picks
// from its media drive on another drive: the music, films and comics that are
// too big for the nightly backup. The originals are only ever read. What was
// deleted or replaced there is kept beside the copy for a while, and a drive
// that isn't the one picked, or a library that looks empty, stops it.
package secondcopy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

const (
	// Folder is where the copy is, on the drive picked.
	Folder = "Homelab second copy"
	// KeepDays is how long a file deleted or replaced in the library stays beside the copy.
	KeepDays = 30

	marker  = ".homelab-second-copy" // in Folder: this copy's ID, so another drive of the same name is never written to
	oldDir  = ".replaced"            // in Folder: a folder per day, of what was deleted or replaced
	partEnd = ".homelab-part"        // a file being copied
	day     = "2006-01-02"
	// A file system keeps times to 2 seconds at the coarsest (exFAT, FAT).
	sameTime = 2 * time.Second
	// More files gone than both of these at once is asked about first.
	fewGone   = 200
	gonePart  = 4 // a quarter
	mostNamed = 20
)

// ErrNotThere is a drive that isn't plugged in, or isn't the one picked.
var ErrNotThere = errors.New("isn't connected")

// Job is one run.
type Job struct {
	From    string   // the folder that holds the library's folders (MEDIA_ROOT)
	To      string   // the copy's folder (Folder, on the drive picked)
	ID      string   // what marker must say
	Folders []string // the folders in From to copy
	// LetGo lets the copy follow when many files are gone at once.
	LetGo bool
	// Free is the space left at a path; Progress hears how far it is.
	Free     func(path string) (uint64, error)
	Progress func(done, total int64, folder string)
	Now      time.Time
}

// Result is what a run did.
type Result struct {
	At      time.Time    `json:"at"`
	Files   int          `json:"files"` // in the copy now
	Size    int64        `json:"size"`
	Copied  int          `json:"copied"`
	Moved   int          `json:"moved"`             // renamed in the library, so renamed here
	SetBy   int          `json:"setBy"`             // deleted or replaced there, kept for KeepDays
	Held    []Gone       `json:"held,omitempty"`    // many gone at once: nothing of these was touched
	Failed  int          `json:"failed,omitempty"`  // couldn't be copied
	Named   []FailedFile `json:"named,omitempty"`   // the first few of them
	Skipped []string     `json:"skipped,omitempty"` // folders not read: empty or missing in the library
}

// Gone is a folder with many files gone from the library at once.
type Gone struct {
	Folder string `json:"folder"`
	Files  int    `json:"files"`
}

func (g Gone) ask() string {
	return fmt.Sprintf("%d files are gone from %s at once, so its copy was left as it was: see Backups", g.Files, g.Folder)
}

// FailedFile is a file that couldn't be copied, and why.
type FailedFile struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// NoRoomError is a drive too small for what there is to copy.
type NoRoomError struct{ Needs, Free int64 }

func (e *NoRoomError) Error() string { return "not enough room on the drive" }

// Start makes the copy's folder and marks it, or takes up the one already
// there, and returns its ID.
func Start(to string) (string, error) {
	if b, err := os.ReadFile(filepath.Join(to, marker)); err == nil && strings.TrimSpace(string(b)) != "" {
		return strings.TrimSpace(string(b)), nil
	}
	if entries, err := os.ReadDir(to); err == nil && len(entries) > 0 {
		return "", fmt.Errorf("%s has files that aren't a second copy", to)
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return "", err
	}
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	s := hex.EncodeToString(id)
	return s, os.WriteFile(filepath.Join(to, marker), []byte(s+"\n"), 0o644)
}

// FolderName reports whether name can be a folder to copy: one directly in
// the library, never a path that leads out of it.
func FolderName(name string) bool {
	return name != "" && name == filepath.Base(name) && filepath.IsLocal(name) && !strings.HasPrefix(name, ".")
}

type file struct {
	rel  string // as its own drive spells it
	size int64
	time time.Time
}

// key is a name as both drives agree on it: one drive may keep é as a letter
// and another as e with an accent.
func key(rel string) string { return norm.NFC.String(filepath.ToSlash(rel)) }

func same(a, b file) bool {
	d := a.time.Sub(b.time)
	return a.size == b.size && d <= sameTime && d >= -sameTime
}

// plan is what one folder needs.
type plan struct {
	name  string
	copy  []file          // new or changed
	gone  []file          // in the copy, not in the library
	moved map[string]file // the library's rel → where the copy has it
	had   map[string]file // the copy, by key
	size  int64           // of copy
	whole bool            // the library's folder was read to its end
}

// Run brings the copy up to date.
func Run(ctx context.Context, j Job) (Result, error) {
	r := Result{At: j.Now}
	b, err := os.ReadFile(filepath.Join(j.To, marker))
	if err != nil || strings.TrimSpace(string(b)) != j.ID || j.ID == "" {
		return r, fmt.Errorf("the second copy's drive %w", ErrNotThere)
	}
	if fi, err := os.Stat(j.From); err != nil || !fi.IsDir() {
		return r, fmt.Errorf("the library's drive %w", ErrNotThere)
	}
	if err := clearOld(filepath.Join(j.To, oldDir), j.Now); err != nil {
		return r, err
	}
	var plans []*plan
	var need int64
	for _, name := range j.Folders {
		if !FolderName(name) {
			return r, fmt.Errorf("%q isn't a folder of the library", name)
		}
		p, err := j.look(ctx, name, &r)
		if err != nil {
			return r, err
		}
		if p == nil {
			r.Skipped = append(r.Skipped, name)
			continue
		}
		plans = append(plans, p)
		need += p.size
	}
	if j.Free != nil {
		free, err := j.Free(j.To)
		if err != nil {
			return r, err
		}
		// A little is left free: a full drive can't even be tidied.
		if spare := int64(1 << 30); need > 0 && need+spare > int64(min(free, 1<<62)) { // #nosec G115 -- kept under 1<<62
			return r, &NoRoomError{Needs: need + spare, Free: int64(min(free, 1<<62))} // #nosec G115 -- as above
		}
	}
	var done int64
	for _, p := range plans {
		if err := j.apply(ctx, p, &r, &done, need); err != nil {
			return r, err
		}
	}
	return r, nil
}

// look compares one folder with its copy; nil when the library has nothing
// there, which never empties the copy.
func (j Job) look(ctx context.Context, name string, r *Result) (*plan, error) {
	src, whole, err := files(ctx, filepath.Join(j.From, name), r)
	if err != nil {
		return nil, err
	}
	if len(src) == 0 {
		return nil, nil
	}
	had, hadWhole, err := files(ctx, filepath.Join(j.To, name), nil)
	if err != nil {
		return nil, err
	}
	if !hadWhole {
		return nil, fmt.Errorf("the copy of %s can't be read", name)
	}
	p := &plan{name: name, had: had, moved: map[string]file{}, whole: whole}
	// What a file that was only renamed or moved looks like: the same name's
	// end, size and time, and one alone of it.
	type look struct {
		base string
		size int64
		at   int64
	}
	lookOf := func(f file) look { return look{key(filepath.Base(f.rel)), f.size, f.time.Unix()} }
	byLook := map[look][]file{}
	for k, f := range had {
		if _, ok := src[k]; !ok {
			p.gone = append(p.gone, f)
			byLook[lookOf(f)] = append(byLook[lookOf(f)], f)
		}
	}
	taken := map[string]bool{}
	for k, f := range src {
		if h, ok := had[k]; ok {
			if !same(f, h) {
				p.copy = append(p.copy, f)
				p.size += f.size
			}
			continue
		}
		if was := byLook[lookOf(f)]; whole && f.size > 0 && len(was) == 1 && !taken[was[0].rel] {
			p.moved[f.rel] = was[0]
			taken[was[0].rel] = true
			continue
		}
		p.copy = append(p.copy, f)
		p.size += f.size
	}
	p.gone = slices.DeleteFunc(p.gone, func(f file) bool { return taken[f.rel] })
	byRel := func(a, b file) int { return strings.Compare(a.rel, b.rel) }
	slices.SortFunc(p.copy, byRel)
	slices.SortFunc(p.gone, byRel)
	return p, nil
}

func (j Job) apply(ctx context.Context, p *plan, r *Result, done *int64, total int64) error {
	from, to := filepath.Join(j.From, p.name), filepath.Join(j.To, p.name)
	old := filepath.Join(j.To, oldDir, j.Now.Format(day), p.name)
	r.Files += len(p.had)
	for _, f := range p.had {
		r.Size += f.size
	}
	fail := func(rel string, err error) {
		r.Failed++
		if len(r.Named) < mostNamed {
			r.Named = append(r.Named, FailedFile{Path: filepath.ToSlash(filepath.Join(p.name, rel)), Why: why(err)})
		}
	}
	for rel, was := range p.moved {
		if err := place(filepath.Join(to, was.rel), filepath.Join(to, rel)); err != nil {
			fail(rel, err)
			continue
		}
		r.Moved++
	}
	switch {
	case !p.whole:
		// Part of the library couldn't be read: what looks gone may not be.
	case len(p.gone) > fewGone && len(p.gone)*gonePart > len(p.had) && !j.LetGo:
		r.Held = append(r.Held, Gone{Folder: p.name, Files: len(p.gone)})
	default:
		for _, f := range p.gone {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := place(filepath.Join(to, f.rel), free(filepath.Join(old, f.rel))); err != nil {
				fail(f.rel, err)
				continue
			}
			r.SetBy++
			r.Files--
			r.Size -= f.size
		}
	}
	for _, f := range p.copy {
		if j.Progress != nil {
			j.Progress(*done, total, p.name)
		}
		was, changed := p.had[key(f.rel)]
		dst := filepath.Join(to, f.rel)
		if changed {
			dst = filepath.Join(to, was.rel) // spelled as the copy's drive spells it
		}
		err := copyOne(ctx, filepath.Join(from, f.rel), dst, f, func() error {
			if !changed {
				if _, err := os.Lstat(dst); err == nil {
					return errors.New("the drive has another file under this name")
				}
				return nil
			}
			return place(dst, free(filepath.Join(old, was.rel)))
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if gone := notThere(j); err != nil && gone != nil {
			return gone
		}
		*done += f.size
		if err != nil {
			fail(f.rel, err)
			continue
		}
		r.Copied++
		r.Size += f.size
		if changed {
			r.SetBy++
			r.Size -= was.size
		} else {
			r.Files++
		}
	}
	if j.Progress != nil {
		j.Progress(*done, total, p.name)
	}
	dropEmpty(to)
	return nil
}

// notThere is a drive unplugged while it ran, so that it is said once and
// not for each file.
func notThere(j Job) error {
	if _, err := os.Stat(filepath.Join(j.To, marker)); err != nil {
		return fmt.Errorf("the second copy's drive %w any more", ErrNotThere)
	}
	if _, err := os.Stat(j.From); err != nil {
		return fmt.Errorf("the library's drive %w any more", ErrNotThere)
	}
	return nil
}

// files are the regular files under dir by key, without hidden ones and
// links. whole is false when part of it couldn't be read; r hears which.
func files(ctx context.Context, dir string, r *Result) (out map[string]file, whole bool, err error) {
	out, whole = map[string]file{}, true
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if p == dir && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			whole = false
			if r != nil {
				r.Failed++
				if rel, rerr := filepath.Rel(filepath.Dir(dir), p); rerr == nil && len(r.Named) < mostNamed {
					r.Named = append(r.Named, FailedFile{Path: filepath.ToSlash(rel), Why: why(err)})
				}
			}
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasSuffix(d.Name(), partEnd) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) { // gone between the two is gone
				whole = false
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out[key(rel)] = file{rel: rel, size: fi.Size(), time: fi.ModTime()}
		return nil
	})
	return out, whole, err
}

// copyOne copies src beside dst, whole and on the disk, before ready clears
// dst's place and it takes its name.
func copyOne(ctx context.Context, src, dst string, f file, ready func() error) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	part := dst + partEnd
	out, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = out.Close()
			_ = os.Remove(part)
		}
	}()
	n, err := io.Copy(out, &stops{ctx, in})
	if err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	now, err := os.Stat(src)
	if err != nil {
		return err
	}
	if n != now.Size() || !now.ModTime().Equal(f.time) {
		return errors.New("it changed while it was copied: the next run takes it")
	}
	if err = os.Chtimes(part, f.time, f.time); err != nil {
		return err
	}
	if err = ready(); err != nil {
		return err
	}
	return os.Rename(part, dst)
}

// stops ends a long file's copy when the run is stopped.
type stops struct {
	ctx context.Context
	r   io.Reader
}

func (s *stops) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.r.Read(p)
}

// place moves a file of the copy, never over another.
func place(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return errors.New("the drive has another file under this name")
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.Rename(from, to)
}

// free is path, or the first of "path (2)", "path (3)"… with nothing there:
// a file replaced twice in a day keeps both.
func free(path string) string {
	ext := filepath.Ext(path)
	for i, p := 2, path; ; i++ {
		if _, err := os.Lstat(p); err != nil {
			return p
		}
		p = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(path, ext), i, ext)
	}
}

// clearOld removes the days older than KeepDays: only folders it named
// itself, by their date.
func clearOld(dir string, now time.Time) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		at, err := time.ParseInLocation(day, e.Name(), now.Location())
		if err != nil || !e.IsDir() || !at.AddDate(0, 0, KeepDays+1).Before(now) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// dropEmpty removes the folders a move or a deletion left empty.
func dropEmpty(dir string) {
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != dir {
			dirs = append(dirs, p)
		}
		return nil
	})
	slices.Reverse(dirs) // the deepest first
	for _, d := range dirs {
		_ = os.Remove(d) // fails on one with anything in it
	}
}

// why is an error without the long path in front of it.
func why(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err.Error()
	}
	return err.Error()
}
