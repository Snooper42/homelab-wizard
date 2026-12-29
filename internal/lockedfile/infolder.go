package lockedfile

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// An app's folder is the app's: what is in it, links included, is not ours to
// trust. ReadIn and WriteIn take a file by its name in the folder dir, and
// never leave it: not by the name, and not by a link in there. dir itself may
// be a link (the apps' data on another drive).

// ReadIn reads name in dir. A link that leads out of dir is an error.
func ReadIn(dir, name string) ([]byte, error) {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := r.ReadFile(name)
	return data, Leaves(dir, name, err)
}

// CreateIn writes data to name in dir, making the folders it needs. A link on
// the way, or of that name, is followed while it stays in dir. how adds to
// how it is opened: os.O_EXCL for a file that must not be there yet.
func CreateIn(dir, name string, data []byte, mode os.FileMode, how int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return Leaves(dir, name, err)
	}
	f, err := r.OpenFile(name, os.O_CREATE|os.O_TRUNC|os.O_WRONLY|how, mode)
	if err != nil {
		return Leaves(dir, name, err)
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Leaves says in plain words that name in dir is a link out of it, when that
// is what err, os.Root's, is about; any other error is as it was.
func Leaves(dir, name string, err error) error {
	if err == nil || !strings.Contains(err.Error(), "path escapes from parent") { // os.Root's; it has no name to compare with
		return err
	}
	return leadsOut(fmt.Sprintf("%s in %s is a link that leads out of that folder, so it was left alone", filepath.ToSlash(name), dir))
}

type leadsOut string

func (e leadsOut) Error() string { return string(e) }

// LeadsOut is whether err is Leaves' refusal, of a link out of its folder.
func LeadsOut(err error) bool {
	var out leadsOut
	return errors.As(err, &out)
}

// WriteIn saves data as name in dir, whole, as Write does, making the folders
// it needs. A link of that name is replaced; one on the way that leads out of
// dir is an error.
func WriteIn(dir, name string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return Leaves(dir, name, err)
	}
	tmp := name + ".tmp" + rand.Text()
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Leaves(dir, name, err)
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = r.Chmod(tmp, mode)
	}
	if werr == nil {
		werr = renamed(func() error { return r.Rename(tmp, name) })
	}
	if werr != nil {
		_ = r.Remove(tmp)
	}
	return werr
}
