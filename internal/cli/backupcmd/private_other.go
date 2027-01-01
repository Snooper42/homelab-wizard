//go:build !windows

package backupcmd

import "os"

// onlyThisAccount lets no other account of this computer open dir, or so
// anything in it.
func onlyThisAccount(dir string) error { return os.Chmod(dir, 0o700) } // #nosec G302 -- a folder
