package lockedfile

import (
	"crypto/rand"
	"os"
	"path/filepath"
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
	return r.ReadFile(name)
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
		return err
	}
	tmp := name + ".tmp" + rand.Text()
	f, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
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
