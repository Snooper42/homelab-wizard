package mediacmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestEmptyTrashAsksFirst(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	drive := t.TempDir()
	var out bytes.Buffer
	h, err := newCmd(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.emptyTrashOn("Hobbies", drive, true); err != nil || !strings.Contains(out.String(), "is empty") {
		t.Fatalf("%v\n%s", err, out.String())
	}
	song := filepath.Join(media.TidyTrash(drive), "2026-12-31 originals", "a.flac")
	if err := os.MkdirAll(filepath.Dir(song), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(song, make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.emptyTrashOn("Hobbies", drive, false); !errors.Is(err, cli.ErrPreview) {
		t.Fatalf("not asked: %v", err)
	}
	if _, err := os.Stat(song); err != nil {
		t.Fatal("a preview emptied it")
	}
	if err := h.emptyTrashOn("Hobbies", drive, true); err != nil || !strings.Contains(out.String(), "emptied (") {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if _, err := os.Stat(song); err == nil {
		t.Error("still there")
	}
	for _, args := range [][]string{nil, {"--apply"}, {"a", "b"}, {"--apply", "--", drive}} {
		if err := h.emptyTrash(args); err == nil {
			t.Errorf("took %q", args)
		}
	}
}
