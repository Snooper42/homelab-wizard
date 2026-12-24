package dropin

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
)

// Uploads are files on their way from a phone, in parts: each waits in a
// folder of its own until Send has taken a copy to its app, then goes. One
// left half-way goes after an hour. Only the homelab's owner reads them.
type Uploads struct{ Dir string }

// UploadsIn is where root's wait.
func UploadsIn(root string) Uploads { return Uploads{filepath.Join(root, "data", "uploads")} }

const (
	// MaxUpload is the most one file sent from a phone may weigh.
	MaxUpload = 4 << 30
	// Room left on the drive beside a file and the app's copy of it.
	uploadRoom = 5 << 30
	uploadIdle = time.Hour
	uploadMany = 20
)

var uploadID = regexp.MustCompile(`^[0-9a-f]{32}$`)

var errUploadGone = errors.New("that file isn't waiting any more: add it again")

// Part is one part of a file: where it goes in it, and the whole file's name, size and date.
type Part struct {
	ID       string `json:"id"` // "" for a file's first part
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	At       int64  `json:"at"`
	Data     []byte `json:"data"`
	Modified int64  `json:"modified"` // Unix milliseconds
}

// Take keeps a part and returns the file's ID. A part sent twice (its answer
// was lost) replaces itself.
func (u Uploads) Take(p Part) (string, error) {
	if p.ID == "" {
		return u.first(p)
	}
	path, err := u.Path(p.ID)
	if err != nil {
		return "", err
	}
	return p.ID, write(path, p)
}

func (u Uploads) first(p Part) (string, error) {
	name, err := fileName(p.Name)
	if err != nil {
		return "", err
	}
	switch {
	case p.Size <= 0:
		return "", errors.New("it's empty")
	case p.Size > MaxUpload:
		return "", errors.New("too large to send: at most 4 GB")
	}
	if err := os.MkdirAll(u.Dir, 0o700); err != nil {
		return "", err
	}
	if u.clear() >= uploadMany {
		return "", errors.New("too many files are on their way: try again in a while")
	}
	for _, v := range diskspace.Check([]diskspace.Location{{Name: "uploads", Path: u.Dir}}) {
		if v.Free < uint64(2*p.Size+uploadRoom) { // #nosec G115 -- Size is between 0 and MaxUpload
			return "", errors.New("the computer has no room for it")
		}
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b[:])
	if err := os.Mkdir(filepath.Join(u.Dir, id), 0o700); err != nil {
		return "", err
	}
	if err := write(filepath.Join(u.Dir, id, name), p); err != nil {
		u.Off(id)
		return "", err
	}
	return id, nil
}

func write(path string, p Part) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 -- fileName's, in a folder made here
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	end := p.At + int64(len(p.Data))
	if p.At < 0 || p.At > info.Size() || end < p.At || end > p.Size || end > MaxUpload || len(p.Data) == 0 {
		return errors.New("a part of it went missing: add it again")
	}
	if _, err := f.WriteAt(p.Data, p.At); err != nil {
		return err
	}
	if err := errors.Join(f.Truncate(end), f.Close()); err != nil {
		return err
	}
	if end == p.Size && p.Modified > 0 {
		when, now := time.UnixMilli(p.Modified), time.Now()
		return errors.Join(os.Chtimes(path, when, when), os.Chtimes(filepath.Dir(path), now, now))
	}
	return nil
}

// Path is the file kept as id.
func (u Uploads) Path(id string) (string, error) {
	if !uploadID.MatchString(id) {
		return "", errUploadGone
	}
	in, err := os.ReadDir(filepath.Join(u.Dir, id))
	if err != nil || len(in) != 1 || !in[0].Type().IsRegular() {
		return "", errUploadGone
	}
	return filepath.Join(u.Dir, id, in[0].Name()), nil
}

// Off lets go of what was sent as id: this copy of it, never the phone's.
func (u Uploads) Off(id string) {
	if uploadID.MatchString(id) {
		_ = os.RemoveAll(filepath.Join(u.Dir, id))
	}
}

// clear lets go of what was left half-way, and counts the rest.
func (u Uploads) clear() (left int) {
	in, _ := os.ReadDir(u.Dir)
	for _, d := range in {
		info, err := d.Info()
		if err != nil || !uploadID.MatchString(d.Name()) {
			continue
		}
		last := info.ModTime()
		if path, err := u.Path(d.Name()); err == nil {
			// A finished file has the date it had on the phone: its folder's says when it was whole.
			if f, err := os.Stat(path); err == nil && f.ModTime().After(last) {
				last = f.ModTime()
			}
		}
		if time.Since(last) > uploadIdle {
			u.Off(d.Name())
			continue
		}
		left++
	}
	return left
}

// fileName is the name a phone gave a file, as one it may have here.
func fileName(name string) (string, error) {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ':' {
			return '-'
		}
		return r
	}, strings.TrimSpace(strings.ToValidUTF8(name, "")))
	if name == "" || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("a file can't be named %q", name)
	}
	if ext := filepath.Ext(name); len(name) > 200 && len(ext) < 20 {
		stem := []rune(strings.TrimSuffix(name, ext))
		for len(string(stem)) > 200-len(ext) {
			stem = stem[:len(stem)-1]
		}
		name = string(stem) + ext
	}
	if len(name) > 200 {
		return "", errors.New("its name is too long")
	}
	return name, nil
}

// PlacesFor are where a file of this name can go from a phone: Library's
// kinds are filed at the computer, so not there.
func PlacesFor(name string) (to []string, library bool) {
	name, err := fileName(name)
	if err != nil {
		return nil, false
	}
	for _, id := range places(name) {
		if id == Library {
			library = true
			continue
		}
		to = append(to, id)
	}
	return to, library
}
