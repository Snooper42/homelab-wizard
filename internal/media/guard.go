package media

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// The music guard: a drive can lose a few bytes of a song without anybody touching it, and the next
// backup then keeps the damaged copy. Each song is read now and then and compared with how it read
// before. A song with the same size and date that reads differently changed by itself. The songs are only
// ever read.

// SongTypes are the audio files Library knows.
var SongTypes = []string{".mp3", ".m4a", ".m4b", ".flac", ".ogg", ".opus", ".wav", ".aac", ".alac", ".aiff", ".wma"}

// guardEvery is how long a song that read well is left before it is read again.
const guardEvery = 30 * 24 * time.Hour

// guarded is one song as it last read well.
type guarded struct {
	Size int64  `json:"n"`
	Date int64  `json:"d"` // the file's own, Unix seconds
	Sum  string `json:"s,omitempty"`
	At   int64  `json:"at"`
	// Bad is how it reads now, when that isn't Sum: another sum, or "unreadable".
	Bad string `json:"bad,omitempty"`
}

type guardRecord struct {
	Last  time.Time          `json:"last,omitzero"`
	Songs map[string]guarded `json:"songs"` // by path under the library
}

const unreadable = "unreadable"

func guardPath(root string) string { return filepath.Join(root, "data", "music-guard.json") }

func loadGuard(root string) guardRecord {
	b, _ := lockedfile.Read(guardPath(root))
	return parseGuard(b)
}

func parseGuard(b []byte) guardRecord {
	var g guardRecord
	if json.Unmarshal(b, &g) != nil || g.Songs == nil {
		g.Songs = map[string]guarded{}
	}
	return g
}

func updateGuard(root string, change func(*guardRecord)) error {
	if err := os.MkdirAll(filepath.Dir(guardPath(root)), 0o755); err != nil {
		return err
	}
	return lockedfile.Update(guardPath(root), 0o600, func(old []byte) ([]byte, bool) {
		g := parseGuard(old)
		change(&g)
		b, err := json.Marshal(g)
		return b, err == nil
	})
}

// GuardLast is when the songs were last looked at.
func GuardLast(root string) time.Time { return loadGuard(root).Last }

// DamagedSongs are the songs that changed by themselves, by path under the library.
func DamagedSongs(root string) []string {
	var out []string
	for p, s := range loadGuard(root).Songs {
		if s.Bad != "" {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// SongsFine takes the songs that read differently as they are now: someone listened, and they play.
func SongsFine(root string) error {
	return updateGuard(root, func(g *guardRecord) {
		for p, s := range g.Songs {
			if s.Bad == "" {
				continue
			}
			if s.Bad == unreadable {
				delete(g.Songs, p) // nothing to compare with: read afresh next time
				continue
			}
			s.Sum, s.Bad = s.Bad, ""
			g.Songs[p] = s
		}
	})
}

// GuardMusic reads songs for up to budget: those that read differently last time, then those never read,
// then those read longest ago. It stops when stop says so (a job wants the drive). A library that isn't
// there changes nothing.
func GuardMusic(ctx context.Context, root, library string, now time.Time, budget time.Duration, stop func() bool) error {
	songs, whole := listSongs(library)
	if len(songs) == 0 {
		return nil
	}
	was := loadGuard(root).Songs
	type due struct {
		path string
		is   guarded
		rank int64
	}
	var todo []due
	for p, is := range songs {
		old, known := was[p]
		switch {
		case !known || old.Size != is.Size || old.Date != is.Date:
			todo = append(todo, due{p, is, 0})
		case old.Bad != "":
			todo = append(todo, due{p, old, -1})
		case now.Sub(time.Unix(old.At, 0)) >= guardEvery:
			todo = append(todo, due{p, old, old.At})
		}
	}
	slices.SortFunc(todo, func(a, b due) int { return cmp.Or(cmp.Compare(a.rank, b.rank), strings.Compare(a.path, b.path)) })
	began, read := time.Now(), map[string]guarded{}
	for _, d := range todo {
		if ctx.Err() != nil || stop() || time.Since(began) >= budget {
			break
		}
		if s, ok := readSong(ctx, filepath.Join(library, d.path), d.is); ok {
			s.At = now.Unix()
			read[d.path] = s
		}
	}
	if _, err := os.Stat(library); err != nil {
		return nil // the drive went away part-way: what was read then says nothing about the songs
	}
	return updateGuard(root, func(g *guardRecord) {
		g.Last = now
		for p, s := range read {
			// Somebody said it's fine while it was being read.
			if n := g.Songs[p]; s.Bad != "" && s.Bad == n.Sum {
				continue
			}
			g.Songs[p] = s
		}
		if whole {
			for p := range g.Songs {
				if _, ok := songs[p]; !ok {
					delete(g.Songs, p)
				}
			}
		}
	})
}

// listSongs is every song in the library, and whether all of it could be listed. Links and hidden folders
// are left out.
func listSongs(library string) (map[string]guarded, bool) {
	songs, whole := map[string]guarded{}, true
	_ = filepath.WalkDir(library, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			whole = false
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") && p != library {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !slices.Contains(SongTypes, strings.ToLower(filepath.Ext(p))) {
			return nil
		}
		fi, err := d.Info()
		rel, rerr := filepath.Rel(library, p)
		if err != nil || rerr != nil {
			whole = false
			return nil
		}
		songs[rel] = guarded{Size: fi.Size(), Date: fi.ModTime().Unix()}
		return nil
	})
	return songs, whole
}

// readSong reads one song against how it last read well; false when that says nothing (it was edited,
// moved or locked meanwhile). One that reads differently is read twice before it is said.
func readSong(ctx context.Context, path string, s guarded) (guarded, bool) {
	same := func() bool {
		fi, err := os.Stat(path)
		return err == nil && fi.Size() == s.Size && fi.ModTime().Unix() == s.Date
	}
	sum, err := sumFile(ctx, path)
	if err != nil || s.Sum != "" && sum != s.Sum {
		if ctx.Err() != nil || errors.Is(err, fs.ErrPermission) {
			return s, false
		}
		again, err2 := sumFile(ctx, path)
		if ctx.Err() != nil || !same() {
			return s, false
		}
		switch {
		case err2 != nil:
			s.Bad = unreadable
			return s, true
		case s.Sum != "" && again != s.Sum:
			s.Bad = again
			return s, true
		}
		sum = again
	}
	if !same() {
		return s, false
	}
	s.Sum, s.Bad = sum, ""
	return s, true
}

func sumFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path) // #nosec G304 -- a song in the household's own library, only read
	if err != nil {
		return "", err
	}
	defer f.Close()
	h, buf := sha256.New(), make([]byte, 1<<20)
	for ctx.Err() == nil {
		n, err := f.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)[:16]), nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", ctx.Err()
}
