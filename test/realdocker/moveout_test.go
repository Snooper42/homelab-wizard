//go:build realdocker

package realdocker

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	engine "github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/move"
)

// The container move out reads the apps' own keys with goes once it is done,
// and when packing is cut short: by a full disk, or by whoever ran it.
func TestMoveOutsContainerNeverStays(t *testing.T) {
	pull(t, "alpine:3")
	client, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	key := filepath.Join(root, "data", "appdata", "made-up", "key")
	if err := os.MkdirAll(filepath.Dir(key), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(key, 400<<20); err != nil { // so it is still being read when cut short
		t.Fatal(err)
	}
	if err := os.Chmod(key, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(key); err == nil {
		f.Close()
		t.Fatal("this account reads every file: run it as an ordinary one")
	}
	pack := func(ctx context.Context, w io.Writer) error {
		r, err := move.PackWith(root, move.Manifest{Made: time.Now()}, w, func(names []string, w io.Writer) error {
			return backupcmd.ReadAsRoot(ctx, client, root, names, w)
		})
		if err == nil && r.AsRoot != 1 {
			t.Errorf("the container read %d files, not 1", r.AsRoot)
		}
		return err
	}
	if err := pack(t.Context(), io.Discard); err != nil {
		t.Errorf("packing: %v", err)
	}
	noMoveOutContainer(t)
	if err := pack(t.Context(), &after{left: 1 << 20, do: func() error { return errors.New("no space left") }}); err == nil || !strings.Contains(err.Error(), "no space left") {
		t.Errorf("a full disk: %v", err)
	}
	noMoveOutContainer(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := pack(ctx, &after{left: 1 << 20, do: func() error { cancel(); return nil }}); err == nil {
		t.Error("cut short, it said it packed everything")
	}
	noMoveOutContainer(t)
}

// after takes left bytes, then answers each write with do.
type after struct {
	left int
	do   func() error
}

func (a *after) Write(p []byte) (int, error) {
	if a.left -= len(p); a.left < 0 {
		if err := a.do(); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// noMoveOutContainer: none is there, running or stopped.
func noMoveOutContainer(t *testing.T) {
	t.Helper()
	if left := docker(t, "ps", "-a", "--filter", "name=homelab-reads-keys-", "--format", "{{.Names}} {{.Status}}"); left != "" {
		t.Errorf("move out left its container: %s", left)
	}
}

// movedWhole checks a move file against the stopped homelab it was made of:
// what this account may not read is in it, byte for byte. It names files and
// checksums, never what is in them.
func (l *lab) movedWhole(t *testing.T, ids []string, pack, said string) {
	t.Helper()
	if strings.Contains(said, "left out") {
		t.Error("move out left files out")
	}
	noMoveOutContainer(t)
	if st, err := os.Stat(pack); err != nil {
		t.Fatal(err)
	} else if st.Mode().Perm() != 0o600 {
		t.Errorf("the move file, which holds keys, is %v, not 0600", st.Mode())
	}
	var folders []string
	for _, f := range move.Folders {
		if _, err := os.Lstat(filepath.Join(l.root, f)); err == nil {
			folders = append(folders, "./"+f)
		}
	}
	reads := []string{"run", "--rm", "--network", "none", "--read-only", "-v", l.root + ":/from:ro", "-w", "/from", "alpine:3"}
	want := map[string]string{} // path: checksum
	var names []string
	for name := range strings.SplitSeq(docker(t, append(append(reads, "find"), append(folders, "-type", "f", "-print0")...)...), "\x00") {
		base := path.Base(name)
		if name == "" || strings.HasSuffix(base, ".lock") || strings.Contains(base, ".tmp") {
			continue // never packed
		}
		f, err := os.Open(filepath.Join(l.root, name))
		if err == nil {
			f.Close()
			continue
		}
		names = append(names, name)
	}
	if len(names) > 0 {
		for line := range strings.Lines(docker(t, append(append(reads, "sha256sum"), names...)...)) {
			sum, name, _ := strings.Cut(strings.TrimSpace(line), "  ")
			want[path.Clean(name)] = sum
		}
	}
	t.Logf("only the apps may read: %s", strings.Join(slices.Sorted(maps.Keys(want)), ", "))
	if npm := "data/appdata/nginx-proxy-manager/data/keys.json"; slices.Contains(ids, "nginx-proxy-manager") && want[npm] == "" {
		t.Errorf("%s is not among them: does this still check anything?", npm)
	}
	f, err := os.Open(pack)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for tr := tar.NewReader(f); ; {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		sum, ok := want[h.Name]
		if !ok || h.Typeflag != tar.TypeReg {
			continue
		}
		got := sha256.New()
		if _, err := io.Copy(got, tr); err != nil {
			t.Fatal(err)
		}
		if now := fmt.Sprintf("%x", got.Sum(nil)); now != sum {
			t.Errorf("%s in the move file has checksum %s, not %s", h.Name, now, sum)
		}
		delete(want, h.Name)
	}
	for name := range want {
		t.Errorf("%s is not in the move file", name)
	}
}
