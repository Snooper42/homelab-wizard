package cli

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// CopyTree copies the files under src into dst, keeping their folders, and
// their modes or, private, readable by this account alone; a missing src
// copies nothing. Links are left out, and a file is opened within src, so a
// restored backup cannot copy in a file from outside it.
func CopyTree(src, dst string, private bool) error {
	if _, err := os.Stat(src); os.IsNotExist(err) {
		return nil
	}
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := filepath.Join(dst, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		in, err := root.Open(rel)
		if err != nil {
			return err
		}
		defer in.Close()
		mode := info.Mode().Perm()
		if private {
			mode = 0o600
		}
		out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}
