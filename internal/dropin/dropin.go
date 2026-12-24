// Package dropin is Drop anything: a file dropped on the window goes to the
// app that keeps its kind. A document goes to Paperless-ngx (a copy in its
// consume folder), a photo or a video from a phone to Immich (its API), and
// music, films, shows and books to Library, which files them with
// Undo. Nothing here moves, changes or deletes the file that was dropped.
package dropin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Where a file can go, by app ID; Library is this app's own.
const (
	Paperless = "paperless"
	Immich    = "immich-server"
	Library   = "library"
)

func exts(s string) map[string]bool {
	out := map[string]bool{}
	for _, e := range strings.Fields(s) {
		out["."+e] = true
	}
	return out
}

var (
	// What Paperless reads by itself: Office files and saved emails want two
	// more apps beside it. A kind it doesn't read would lie in its folder.
	documentExt = exts("pdf txt csv tif tiff")
	photoExt    = exts("jpg jpeg heic heif png webp gif bmp avif jxl dng cr2 cr3 nef nrw arw raf orf rw2 pef srw insp")
	clipExt     = exts("mov mp4 m4v 3gp mts m2ts insv")
	mediaExt    = exts("mp3 flac m4a aac ogg opus wav alac aiff wma m4b mkv mp4 m4v avi mov wmv webm ts epub mobi azw3 azw cbz cbr pdf")
	// A picture Paperless reads too: a receipt or a letter photographed.
	paperPhoto = exts("jpg jpeg png webp gif bmp heic")
	// The names phones and cameras give a clip; any other video is a film or an episode.
	clipName = regexp.MustCompile(`(?i)^(img|vid|pxl|mvi|dsc[nf]?|gopr|gh\d\d|dji|mov)[-_ ]?\d|^\d{8}[-_]\d{6}|^(whatsapp video|screen recording)`)
)

// Places are where p can go, best first; none when nothing here keeps it. A
// folder goes where most of its files do (up to 2,000 are looked at).
func Places(p string, info fs.FileInfo) (to []string, files int, size int64) {
	if !info.IsDir() {
		return places(p), 1, info.Size()
	}
	if bundles[strings.ToLower(filepath.Ext(p))] {
		return nil, 0, 0
	}
	count := map[string]int{}
	_ = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != p && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if files++; files > limit {
			return filepath.SkipAll
		}
		if i, err := d.Info(); err == nil {
			size += i.Size()
		}
		// Its first place, twice as much as the others it could go to.
		for n, t := range places(path) {
			count[t]++
			if n == 0 {
				count[t]++
			}
		}
		return nil
	})
	files = min(files, limit)
	for t := range count {
		to = append(to, t)
	}
	sort.Slice(to, func(i, j int) bool {
		if count[to[i]] != count[to[j]] {
			return count[to[i]] > count[to[j]]
		}
		return to[i] < to[j]
	})
	return to, files, size
}

const limit = 2000

// A Mac shows these as one thing, and their files are not for taking one by one.
var bundles = exts("photoslibrary app musiclibrary tvlibrary imovielibrary fcpbundle logicx band rtfd pages numbers key")

func places(path string) []string {
	name := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(name))
	if strings.HasPrefix(name, ".") {
		return nil
	}
	var to []string
	add := func(yes bool, id string) {
		if yes && !slices.Contains(to, id) {
			to = append(to, id)
		}
	}
	add(clipExt[ext] && clipName.MatchString(name), Immich)
	add(documentExt[ext], Paperless)
	add(photoExt[ext], Immich)
	add(mediaExt[ext], Library)
	add(clipExt[ext], Immich)
	add(paperPhoto[ext], Paperless)
	return to
}

// Sender takes copies to the apps.
type Sender struct {
	Consume   string // Paperless's consume folder on this machine
	ImmichURL string
	ImmichKey string
	Client    Doer
	// Step hears how many of a folder's files went so far.
	Step func(files int)
}

// Sent is what became of one dropped file or folder.
type Sent struct {
	Added int `json:"added"` // files the app took
	Had   int `json:"had"`   // files it had already
	// Skipped are a folder's files the app doesn't keep.
	Skipped int `json:"skipped"`
}

// Send takes path, a file or a folder, to the app. A folder's files go one
// by one, those the app doesn't keep left out.
func (s Sender) Send(ctx context.Context, path, to string) (Sent, error) {
	var one func(context.Context, string) (had bool, err error)
	switch to {
	case Paperless:
		one = s.paperless
	case Immich:
		one = s.immich
	default:
		return Sent{}, fmt.Errorf("nothing can be added to %q", to)
	}
	info, err := os.Stat(path)
	if err != nil {
		return Sent{}, errGone
	}
	var sent Sent
	if !info.IsDir() {
		had, err := one(ctx, path)
		if err != nil {
			return sent, err
		}
		if had {
			sent.Had = 1
		} else {
			sent.Added = 1
		}
		return sent, nil
	}
	seen := 0
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if d.IsDir() {
			if p != path && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if seen++; seen > limit {
			return fmt.Errorf("over %d files: add the folder's own folders one at a time", limit)
		}
		if !slices.Contains(places(p), to) {
			sent.Skipped++
			return nil
		}
		had, err := one(ctx, p)
		if err != nil {
			return fmt.Errorf("%s: %w", d.Name(), err)
		}
		if had {
			sent.Had++
		} else {
			sent.Added++
		}
		if s.Step != nil {
			s.Step(sent.Added + sent.Had)
		}
		return nil
	})
	return sent, err
}

var errGone = errors.New("the file isn't there any more")

// paperless puts a copy in its consume folder, whole at once: copied beside
// the folder first, so Paperless never reads half a file.
func (s Sender) paperless(ctx context.Context, path string) (bool, error) {
	if fi, err := os.Stat(s.Consume); err != nil || !fi.IsDir() {
		return false, errors.New("Paperless-ngx has no folder to take files from: start it once")
	}
	in, err := os.Open(path)
	if err != nil {
		return false, errGone
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(s.Consume), ".dropin-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name()) // gone already, once renamed
	_, err = io.Copy(tmp, ctxReader{ctx, in})
	if err = errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return false, err
	}
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	for n := 1; ; n++ {
		to := filepath.Join(s.Consume, name)
		if n > 1 {
			to = filepath.Join(s.Consume, fmt.Sprintf("%s %d%s", strings.TrimSuffix(name, ext), n, ext))
		}
		if _, err := os.Lstat(to); err == nil {
			continue // one by that name still waits there
		}
		return false, os.Rename(tmp.Name(), to)
	}
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
