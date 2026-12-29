// Package move packs a homelab into one file on the machine it leaves and
// unpacks it on the one it moves to: the settings, every app's data
// folders, and the newest database dumps and volume archives. The photos
// and media stay on their drive, which moves with them.
package move

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ManifestName is the bundle's first entry, and where move in keeps it.
const ManifestName = "homelab-move.json"

// startedName holds the manifest while Unpack writes the files: ManifestName
// takes its place once they are all there, so a move cut short is never
// taken for one to carry on with half its files.
const startedName = "homelab-move-started.json"

// Manifest says where a bundle came from and what ran there.
type Manifest struct {
	Made    time.Time `json:"made"`
	From    string    `json:"from"`    // the machine it left
	Version string    `json:"version"` // the homelab's version there
	Apps    []string  `json:"apps"`    // the apps that ran, to start again
}

// Folders are what a bundle holds, relative to the homelab folder.
var Folders = []string{".env", "data", "appdata", "stacks/custom", "recovery-staging/secrets"}

// Newest are the folders whose subfolders each keep only their newest
// file in a bundle (dumps and archives, one per app or volume).
var Newest = []string{"recovery-staging/databases", "recovery-staging/volumes"}

// skip are paths a bundle leaves out: things made again on the new
// machine, Tidy Up's records of this one's files, and what belongs to this
// one's running processes, which on the
// new one would stand for a job that is not there: a job's place in the
// queue (data/turns), a record's lock (*.lock), and a save half made
// (*.tmp…).
func skip(rel string) bool {
	if rel == filepath.Join("data", ManifestName) || rel == filepath.Join("data", startedName) {
		return true
	}
	if turns := filepath.Join("data", "turns"); rel == turns || strings.HasPrefix(rel, turns+string(filepath.Separator)) {
		return true
	}
	// Tidy Up's records name paths on the computer they were made on (its
	// Trash, what it filed today, its own Downloads): media.TrashLogPath,
	// FiledLogPath and NeedsPath. Another computer's would have Undo or
	// Needs a look act on files here.
	for _, tidy := range []string{"media-trash.jsonl", "media-filed.jsonl", "media-needs.json"} {
		if rel == filepath.Join("data", tidy) {
			return true
		}
	}
	base := filepath.Base(rel)
	return strings.HasPrefix(rel, "data"+string(filepath.Separator)) &&
		(strings.HasSuffix(base, ".lock") || strings.Contains(base, ".tmp"))
}

// Result is what Pack wrote.
type Result struct {
	Files  int
	Size   int64
	AsRoot int      // of Files, those this account may not read
	unread []string // what is not packed, as this account may not read it
}

// open is os.Open; tests replace it with one that may not read a file.
var open = os.Open

// Pack writes the bundle for the homelab at root to w. All of it or an
// error that names what this account may not read: a bundle without a file
// would only be found out on the new machine, with the old one wiped.
func Pack(root string, m Manifest, w io.Writer) (Result, error) {
	return PackWith(root, m, w, nil)
}

// PackWith is Pack, with what this account may not read asked of asRoot.
func PackWith(root string, m Manifest, w io.Writer, asRoot AsRoot) (Result, error) {
	var r Result
	tw := tar.NewWriter(w)
	data, _ := json.MarshalIndent(m, "", "  ")
	if err := tw.WriteHeader(&tar.Header{Name: ManifestName, Mode: 0o600, Size: int64(len(data)), ModTime: m.Made, Typeflag: tar.TypeReg}); err != nil {
		return r, err
	}
	if _, err := tw.Write(data); err != nil {
		return r, err
	}
	var paths []string
	for _, f := range Folders {
		paths = append(paths, filepath.Join(root, f))
	}
	for _, f := range Newest {
		subs, err := os.ReadDir(filepath.Join(root, f))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return r, fmt.Errorf("the newest dumps, in %s: %w", f, err)
		}
		for _, s := range subs {
			if !s.IsDir() {
				continue
			}
			n, err := newestFile(filepath.Join(root, f, s.Name()))
			if err != nil {
				return r, fmt.Errorf("the newest dumps, in %s: %w", f, err)
			}
			if n != "" {
				paths = append(paths, n)
			}
		}
	}
	for _, p := range paths {
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			rel, _ := filepath.Rel(root, path)
			if errors.Is(err, fs.ErrNotExist) {
				return nil // gone since its folder was read
			}
			if err != nil {
				r.unread = append(r.unread, filepath.ToSlash(rel))
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if skip(rel) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return addEntry(tw, path, filepath.ToSlash(rel), d, &r)
		})
		if err != nil {
			return r, err
		}
	}
	var why error
	if len(r.unread) > 0 && asRoot != nil {
		why = r.addAsRoot(tw, asRoot)
	}
	if n := len(r.unread); n > 0 {
		err := fmt.Errorf("%d file(s) or folder(s) could not be read, so no move file was made: %s. Let your account read them, then move out again", n, some(r.unread))
		if why != nil {
			err = fmt.Errorf("%w (%w)", err, why)
		}
		return r, err
	}
	if why != nil {
		return r, why
	}
	return r, tw.Close()
}

func addEntry(tw *tar.Writer, path, name string, d fs.DirEntry, r *Result) error {
	info, err := d.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return nil // gone since its folder was read
	}
	if err != nil {
		r.unread = append(r.unread, name)
		return nil
	}
	link := ""
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		if link, err = os.Readlink(path); err != nil {
			r.unread = append(r.unread, name)
			return nil
		}
	case !info.IsDir() && !info.Mode().IsRegular():
		return nil // sockets and pipes are made again by their apps
	}
	h, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	h.Name = name
	h.Uname, h.Gname = "", ""
	if info.IsDir() {
		h.Name += "/"
		return tw.WriteHeader(h)
	}
	if !info.Mode().IsRegular() {
		return tw.WriteHeader(h)
	}
	f, err := open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		r.unread = append(r.unread, name)
		return nil
	}
	defer f.Close()
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	n, err := io.Copy(tw, f)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	r.Files++
	r.Size += n
	return nil
}

// newestFile is the newest regular file in dir, "" for none.
func newestFile(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var files []fs.FileInfo
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			files = append(files, info)
		}
	}
	if len(files) == 0 {
		return "", nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().After(files[j].ModTime()) })
	return filepath.Join(dir, files[0].Name()), nil
}

// ReadManifest reads a bundle's manifest, its first entry.
func ReadManifest(path string) (Manifest, error) {
	var m Manifest
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()
	tr := tar.NewReader(f)
	h, err := tr.Next()
	if err != nil || h.Name != ManifestName {
		return m, fmt.Errorf("%s is not a homelab move file (homelab move out makes one)", filepath.Base(path))
	}
	return m, json.NewDecoder(tr).Decode(&m)
}

// LoadKept reads the manifest move in keeps in data/homelab-move.json
// until the move is done.
func LoadKept(path string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(data, &m)
}

// Started is the manifest of a move whose files are only partly unpacked in
// root; ok is false when there is none.
func Started(root string) (m Manifest, ok bool) {
	m, err := LoadKept(filepath.Join(root, "data", startedName))
	return m, err == nil
}

// Unpack writes the bundle into root, keeping the manifest as
// data/homelab-move.json. Names that would land outside root are refused,
// and nothing is written through a link to outside it (os.Root): a move
// file could otherwise hold a link to another folder, then a file inside
// the link. What this computer can't hold is found before anything is
// written. copied are the links that became copies, on Windows.
func Unpack(path, root string) (m Manifest, n int, copied []string, err error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return m, 0, nil, err
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return m, 0, nil, err
	}
	defer r.Close()
	return unpack(path, r, here(r))
}

func unpack(path string, r *os.Root, s system) (m Manifest, n int, copied []string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return m, 0, nil, err
	}
	defer f.Close()
	if err := fits(f, s); err != nil {
		return m, 0, nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return m, 0, nil, err
	}
	links := map[string]string{}
	keep := func(name string, when time.Time) error {
		data, _ := json.MarshalIndent(m, "", "  ")
		return writeFile(r, filepath.Join("data", name), 0o600, when, strings.NewReader(string(data)))
	}
	var made time.Time
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return m, n, nil, err
		}
		name := filepath.FromSlash(strings.TrimSuffix(h.Name, "/"))
		if h.Name == ManifestName {
			if err := json.NewDecoder(tr).Decode(&m); err != nil {
				return m, n, nil, fmt.Errorf("the move file's manifest: %w", err)
			}
			if err := keep(startedName, h.ModTime); err != nil {
				return m, n, nil, err
			}
			made = h.ModTime
			continue
		}
		if !filepath.IsLocal(name) {
			return m, n, nil, fmt.Errorf("the move file holds %q, outside the homelab folder", h.Name)
		}
		// What Pack leaves out, a move file someone else made can hold: a
		// ticket or a lock would stand for a job that is not running here
		// and hold this machine's jobs up.
		if skip(name) {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err = clearWay(r, name); err == nil {
				err = r.MkdirAll(name, fs.FileMode(h.Mode)&fs.ModePerm|0o700) // #nosec G115 -- masked to the permission bits
			}
		case tar.TypeSymlink:
			if s.windows {
				links[strings.TrimSuffix(h.Name, "/")] = h.Linkname
				continue
			}
			if err = clearWay(r, name); err == nil {
				_ = r.MkdirAll(filepath.Dir(name), 0o755)
				_ = r.Remove(name)
				err = r.Symlink(h.Linkname, name)
			}
		case tar.TypeReg:
			err = writeFile(r, name, fs.FileMode(h.Mode)&fs.ModePerm, h.ModTime, tr) // #nosec G115 -- masked to the permission bits
			if err == nil {
				n++
			}
		}
		if err != nil {
			return m, n, nil, fmt.Errorf("the move file's %s: %w", h.Name, err)
		}
	}
	if m.Made.IsZero() {
		return m, n, nil, errors.New("the move file has no manifest (homelab move out makes one)")
	}
	if copied, err = copyLinks(r, links); err != nil {
		return m, n, copied, err
	}
	if err := keep(ManifestName, made); err != nil {
		return m, n, copied, err
	}
	return m, n, copied, r.Remove(filepath.Join("data", startedName))
}

// clearWay makes sure name is reached through no link, whether the bundle
// made it or it was here before: a folder on the way that is one is refused,
// and one at name itself is taken away, not followed. os.Root stops a link
// to outside r; one to elsewhere inside it (.env, say) it would follow.
func clearWay(r *os.Root, name string) error {
	for i := range len(name) {
		if !os.IsPathSeparator(name[i]) {
			continue
		}
		if info, err := r.Lstat(name[:i]); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a link, and nothing is unpacked through one", name[:i])
		}
	}
	if info, err := r.Lstat(name); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return r.Remove(name)
	}
	return nil
}

// writeFile writes name inside r.
func writeFile(r *os.Root, name string, mode fs.FileMode, when time.Time, src io.Reader) error {
	if err := clearWay(r, name); err != nil {
		return err
	}
	if err := r.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := r.OpenFile(name, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode|0o200)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	_ = r.Chmod(name, mode)
	return r.Chtimes(name, when, when)
}
