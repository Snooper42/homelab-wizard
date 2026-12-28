package move

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// system is what a computer's disk can't hold that another's can.
type system struct {
	windows   bool // no links without a right most accounts lack, and names it refuses
	foldsCase bool // Notes.md and notes.md are one file
}

// here is this computer's, with root's disk asked about upper and lower case.
func here(r *os.Root) system {
	s := system{windows: runtime.GOOS == "windows"}
	const probe = ".homelab-Case"
	if f, err := r.OpenFile(probe, os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		f.Close()
		_, err := r.Lstat(strings.ToLower(probe))
		s.foldsCase = err == nil
		_ = r.Remove(probe)
	}
	return s
}

// apps are the folders each app's own container writes in. A link there can
// name a path in that container (/config/…), which the app could make itself.
var apps = []string{"data/appdata/", "appdata/"}

// fits reads the names in the bundle, writing nothing, and says in one go
// everything that can't be unpacked here. Stopped halfway through instead,
// each try would find only the next.
func fits(bundle io.Reader, s system) error {
	tr := tar.NewReader(bundle)
	folded := map[string]string{}
	var refused, twice []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(h.Name, "/")
		if s.windows && !windowsName(name) {
			refused = append(refused, name)
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return fmt.Errorf("the move file holds %q, outside the homelab folder", h.Name)
		}
		if skip(filepath.FromSlash(name)) {
			continue
		}
		if h.Typeflag == tar.TypeSymlink && !inside(name, h.Linkname) && (s.windows || !inApps(name)) {
			return fmt.Errorf("the move file holds a link, %q, to outside the homelab folder", name)
		}
		if s.foldsCase {
			low := strings.ToLower(name)
			if first, ok := folded[low]; ok && first != name {
				twice = append(twice, first+" and "+name)
			}
			folded[low] = name
		}
	}
	var why []string
	if len(refused) > 0 {
		why = append(why, "Windows can't hold these names: "+some(refused))
	}
	if len(twice) > 0 {
		why = append(why, "this computer takes these for one file: "+some(twice))
	}
	if len(why) > 0 {
		return errors.New(strings.Join(why, "; ") + ". Nothing was unpacked. Rename them on the old computer, then move out again")
	}
	return nil
}

func inApps(name string) bool {
	for _, a := range apps {
		if strings.HasPrefix(name, a) {
			return true
		}
	}
	return false
}

// target is where a link in the bundle points, by its name in the bundle.
func target(name, link string) string { return path.Join(path.Dir(name), link) }

// inside reports whether a link points into the homelab folder.
func inside(name, link string) bool {
	if link == "" || path.IsAbs(link) || strings.ContainsAny(link, `\:`) {
		return false
	}
	t := target(name, link)
	return t != ".." && !strings.HasPrefix(t, "../")
}

// windowsName reports whether Windows can hold every part of name.
func windowsName(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if strings.ContainsAny(part, `<>:"|?*\`) || strings.HasSuffix(part, ".") && part != "." && part != ".." || strings.HasSuffix(part, " ") {
			return false
		}
		for _, c := range part {
			if c < ' ' {
				return false
			}
		}
		base, _, _ := strings.Cut(strings.ToUpper(part), ".")
		switch base = strings.TrimRight(base, " "); base {
		case "CON", "PRN", "AUX", "NUL":
			return false
		}
		if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9' {
			return false
		}
	}
	return true
}

// copyLinks puts a copy where each link was, for a computer that can't make
// links: links are their names, each with where it points. It returns those
// it copied; one that points at nothing holds nothing, and is left out.
func copyLinks(r *os.Root, links map[string]string) ([]string, error) {
	var copied []string
	left := map[string]string{} // each link still to copy, and what it leads to
	for name := range links {
		// One that leads round in a circle, or to a folder it is itself in, has
		// nothing to copy.
		if from, ok := follow(name, links); ok && name != from && !strings.HasPrefix(name, from+"/") {
			left[name] = from
		}
	}
	for len(left) > 0 {
		var now []string
		for name, from := range left {
			// A folder with links of its own waits until they are copies.
			if !holds(from, left) {
				now = append(now, name)
			}
		}
		if len(now) == 0 {
			return copied, fmt.Errorf("the move file's links lead into each other: %s", some(slices.Sorted(maps.Keys(left))))
		}
		for _, name := range now {
			err := copyInside(r, left[name], name)
			delete(left, name)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return copied, fmt.Errorf("the move file's %s: %w", name, err)
			}
			copied = append(copied, name)
		}
	}
	return copied, nil
}

// holds reports whether one of left is inside dir.
func holds(dir string, left map[string]string) bool {
	for name := range left {
		if strings.HasPrefix(name, dir+"/") {
			return true
		}
	}
	return false
}

// follow is what a link leads to in the end, through other links; false for
// links that lead round in a circle.
func follow(name string, links map[string]string) (string, bool) {
	for range len(links) + 1 {
		next, ok := links[name]
		if !ok {
			return name, true
		}
		name = target(name, next)
	}
	return "", false
}

func copyInside(r *os.Root, from, to string) error {
	info, err := r.Stat(filepath.FromSlash(from))
	if err != nil {
		return err
	}
	if !info.IsDir() {
		f, err := r.Open(filepath.FromSlash(from))
		if err != nil {
			return err
		}
		defer f.Close()
		return writeFile(r, filepath.FromSlash(to), info.Mode().Perm(), info.ModTime(), f)
	}
	return fs.WalkDir(r.FS(), from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := to + strings.TrimPrefix(p, from)
		if d.IsDir() {
			return r.MkdirAll(filepath.FromSlash(dst), 0o755)
		}
		return copyInside(r, p, dst)
	})
}

// some are the first few names, and how many more there are.
func some(names []string) string {
	if len(names) > 5 {
		return fmt.Sprintf("%s, and %d more", strings.Join(names[:5], ", "), len(names)-5)
	}
	return strings.Join(names, ", ")
}
