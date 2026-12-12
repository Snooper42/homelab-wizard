//go:build !windows

package backupcmd

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

func TestGiveToPUID(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "PUID=4242", "PGID=4343")
	h := &Cmd{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env")}}
	dir := t.TempDir()
	h.giveToPUID(dir)
	st, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	owner := st.Sys().(*syscall.Stat_t)
	// As root, the folder becomes the apps' account's; as anyone else it
	// stays the maker's, which is already that account.
	if os.Geteuid() == 0 && (owner.Uid != 4242 || owner.Gid != 4343) {
		t.Errorf("as root: owned by %d:%d, want 4242:4343", owner.Uid, owner.Gid)
	}
	if os.Geteuid() != 0 && int(owner.Uid) != os.Geteuid() {
		t.Errorf("as %d: owned by %d", os.Geteuid(), owner.Uid)
	}
}
