package backup

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// AppKeysFolder is where the nightly backup keeps the files only an app may
// read (a key or a setting it wrote as root, on Linux), inside
// recovery-staging/secrets: Duplicati and Kopia run as this account, so they
// find such a file in the app's folder and can't open it.
const AppKeysFolder = "app-keys"

// AppKeysMax is the biggest file copied so: these are keys and settings, and
// the Secrets job goes off-site whole.
const AppKeysMax = 1 << 20

// AppsFolder is a folder the apps keep data in, and its name in the copy.
type AppsFolder struct{ Name, Dir string }

// openFile is os.Open; tests replace it with one that may not read a file.
var openFile = os.Open

// anyoneMayRead is whether a file's mode lets every account read it, so it
// needs no look. Windows has no such mode and Go says yes to every file there:
// an app's files are the person's own on it, and none is copied so.
var anyoneMayRead = func(info fs.FileInfo) bool { return info.Mode().Perm()&0o004 != 0 }

// ReadFor writes a tar of names, relative to dir, to w, read by one that may
// read what this account may not.
type ReadFor func(dir string, names []string, w io.Writer) error

// onlyTheApp lists the files in dir this account may not read: those to copy,
// and what is not (a folder it can't look into, a big file).
func onlyTheApp(dir string) (files, left []string, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil // no such folder, or gone since its folder was read
		case errors.Is(err, fs.ErrPermission):
			left = append(left, rel)
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case err != nil:
			return err
		case !d.Type().IsRegular():
			return nil
		}
		info, err := d.Info()
		if err != nil || anyoneMayRead(info) {
			return nil // gone, or no need to open it
		}
		f, err := openFile(p)
		if err == nil {
			return f.Close()
		}
		if !errors.Is(err, fs.ErrPermission) {
			return nil // the backup job says what it finds wrong with it
		}
		if info.Size() > AppKeysMax {
			left = append(left, rel)
		} else {
			files = append(files, rel)
		}
		return nil
	})
	return files, left, err
}

// Unreadable is whether dir holds anything this account may not read: the
// backup jobs run as it too, so no night has that.
func Unreadable(dir string) (bool, error) {
	files, left, err := onlyTheApp(dir)
	return len(files)+len(left) > 0, err
}

// CopyAppKeys copies what only the apps may read in folders into dst, asking
// read for it, and only when there is any. dst is replaced as a whole; when
// one file doesn't come, the last night's copy stays. It returns how many it
// copied, and what it left, by name.
func CopyAppKeys(folders []AppsFolder, dst string, read ReadFor) (count int, left []string, err error) {
	tmp := dst + ".new"
	if err := os.RemoveAll(tmp); err != nil {
		return 0, nil, err
	}
	if err := lastCopyBack(dst); err != nil {
		return 0, nil, err
	}
	defer os.RemoveAll(tmp)
	for _, f := range folders {
		files, not, err := onlyTheApp(f.Dir)
		if err != nil {
			return 0, nil, err
		}
		for _, n := range not {
			left = append(left, path.Join(f.Name, n))
		}
		for names := range slices.Chunk(files, 100) { // a command line has an end
			n, err := takeKeys(f.Dir, filepath.Join(tmp, f.Name), names, read)
			if err != nil {
				return 0, left, err
			}
			count += n
		}
	}
	if count == 0 {
		return 0, left, os.RemoveAll(dst)
	}
	return count, left, replaceFolder(tmp, dst)
}

// takeKeys writes the tar read makes of names into the folder into: those
// names, whole, and nothing else.
func takeKeys(dir, into string, names []string, read ReadFor) (int, error) {
	if err := os.MkdirAll(into, 0o700); err != nil {
		return 0, err
	}
	r, err := os.OpenRoot(into)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := read(dir, names, pw)
		pw.CloseWithError(err)
		done <- err
	}()
	missing := slices.Clone(names)
	err = func() error {
		tr := tar.NewReader(pr)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				_, err = io.Copy(io.Discard, pr)
				return err
			}
			if err != nil {
				return err
			}
			name := path.Clean(h.Name)
			i := slices.Index(missing, name)
			if i < 0 {
				return fmt.Errorf("%s was not asked for", h.Name)
			}
			var from io.Reader = io.LimitReader(tr, h.Size)
			switch {
			case h.Typeflag == tar.TypeLink: // another name of one that came
				first, err := r.Open(filepath.FromSlash(path.Clean(h.Linkname)))
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				defer first.Close()
				from = first
			case h.Typeflag != tar.TypeReg || h.Size > AppKeysMax:
				return fmt.Errorf("%s changed while it was read", name)
			}
			if err := newFile(r, name, from); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			missing = slices.Delete(missing, i, i+1)
		}
	}()
	_ = pr.Close()
	if ran := <-done; err == nil {
		err = ran
	}
	if err == nil && len(missing) > 0 {
		err = fmt.Errorf("%s did not come", strings.Join(missing, ", "))
	}
	return len(names), err
}

// newFile writes a file this account alone may read, never over another.
func newFile(r *os.Root, name string, from io.Reader) error {
	name = filepath.FromSlash(name)
	if err := r.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := r.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, from)
	return errors.Join(err, f.Close())
}

// PutAppKeysBack puts the copies in src back into folders, each where its
// app's folder came back without it. A file that is there stays as it is.
func PutAppKeysBack(src string, folders []AppsFolder) (int, error) {
	count := 0
	for _, f := range folders {
		from := filepath.Join(src, f.Name)
		if _, err := os.Stat(from); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.MkdirAll(f.Dir, 0o755); err != nil {
			return count, err
		}
		r, err := os.OpenRoot(f.Dir) // a link in there doesn't lead out of it
		if err != nil {
			return count, err
		}
		kept, err := os.OpenRoot(from)
		if err != nil {
			r.Close()
			return count, err
		}
		err = fs.WalkDir(kept.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			if _, err := r.Lstat(filepath.FromSlash(rel)); err == nil {
				return nil
			}
			in, err := kept.Open(filepath.FromSlash(rel))
			if err != nil {
				return err
			}
			defer in.Close()
			if err := newFile(r, rel, in); err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			count++
			return nil
		})
		kept.Close()
		r.Close()
		if err != nil {
			return count, err
		}
	}
	return count, nil
}
