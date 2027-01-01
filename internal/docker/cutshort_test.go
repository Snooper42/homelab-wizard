package docker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// No way of starting an app starts one whose rollback was cut short, nor one that brings it up with it; a stack's
// project is in a folder of its own, not the homelab's.
func TestComposeStartsNoAppWhoseRollbackWasCutShort(t *testing.T) {
	root := t.TempDir()
	aside := filepath.Join(root, "recovery-staging", stopped.RolledBackFolder, "immich", "20260101-000000")
	if err := os.MkdirAll(aside, 0o700); err != nil {
		t.Fatal(err)
	}
	mark := filepath.Join(aside, stopped.UnfinishedFile)
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p := Project{Dir: filepath.Join(root, "stacks", "immich"), ComposeFile: filepath.Join(root, "stacks", "immich", "compose.yaml"), EnvFile: filepath.Join(root, ".env"), Name: "homelab_immich"}
	try := func(args ...string) error {
		fake := &FakeRunner{}
		c := &Client{Runner: fake, Bin: "docker", DependsOn: func(app string) []string {
			return map[string][]string{"frame": {"immich"}, "immich": {"immich-db"}, "immich-db": {"immich"}}[app]
		}}
		return c.Compose(context.Background(), p, nil, args...)
	}
	var cut *stopped.CutShortError
	for _, args := range [][]string{{"start", "immich"}, {"restart", "immich"}, {"up", "--detach", "immich-db", "immich"}, {"up", "--detach", "frame"}} {
		if err := try(args...); !errors.As(err, &cut) || cut.App != "immich" {
			t.Errorf("%v: %v", args, err)
		}
	}
	for _, args := range [][]string{{"stop", "immich"}, {"rm", "--stop", "--force", "immich"}, {"up", "--no-start", "immich"}, {"up", "--detach", "--no-deps", "immich-db"}, {"pull", "immich"}} {
		if err := try(args...); errors.As(err, &cut) {
			t.Errorf("%v: %v", args, err)
		}
	}
	if err := os.WriteFile(filepath.Join(aside, stopped.RanFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := try("start", "immich"); errors.As(err, &cut) {
		t.Errorf("it has run since: %v", err)
	}
}
