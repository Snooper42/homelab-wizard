package install

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/selector"
)

// slskd from the Store (POST-25): it comes with its tunnel, gets a page
// sign-in made at install, downloads into a folder of its own inside
// DOWNLOADS_ROOT (which Library watches), and never sees the music library.
func TestSlskdInstallsInsideTheVPN(t *testing.T) {
	media := t.TempDir()
	downloads := filepath.Join(media, "downloads")
	if err := os.MkdirAll(filepath.Join(media, "music"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	in, client, fake := fixture(t, nil,
		"MEDIA_ROOT="+media,
		"DOWNLOADS_ROOT="+downloads,
		"PROTONVPN_WIREGUARD_PRIVATE_KEY=not-a-real-key",
		"SOULSEEK_USER=listener",
		"SOULSEEK_PASSWORD=sk-not-a-real-password",
		"SLSKD_USER=admin",
		"SLSKD_PASSWORD=__REPLACE_ME__",
	)
	sel, err := selector.Resolve(in.Catalog, []string{"slskd"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Build(in, sel)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Problems) > 0 || len(plan.Skips) > 0 {
		t.Fatalf("problems %v, skips %+v", plan.Problems, plan.Skips)
	}
	if got := ids(plan.Start); !strings.Contains(got, "gluetun") || !strings.Contains(got, "slskd") {
		t.Fatalf("starts %s; want slskd with gluetun", got)
	}
	inbox := filepath.Join(downloads, "soulseek")
	if !slices.Contains(plan.Dirs, inbox) {
		t.Fatalf("folders %v; want %s", plan.Dirs, inbox)
	}

	// Nothing it mounts is the music library, or inside it.
	a, _ := in.Catalog.Get("slskd")
	lookup := compose.MapLookup(map[string]string{"MEDIA_ROOT": media, "DOWNLOADS_ROOT": downloads})
	for _, v := range a.Volumes {
		r, err := v.Resolve(lookup, a.File.Dir, in.Home)
		if err != nil {
			t.Fatal(err)
		}
		if within(r.Source, filepath.Join(media, "music")) || r.Source == media || r.Source == downloads {
			t.Fatalf("slskd mounts %s at %s", r.Source, v.Target)
		}
	}
	if a.NetworkMode != "service:gluetun" {
		t.Fatalf("network %q; want only Gluetun's", a.NetworkMode)
	}

	if err := Apply(context.Background(), plan, client, in.Catalog, in.EnvFile); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(inbox); err != nil || !fi.IsDir() {
		t.Fatalf("its downloads folder: %v", err)
	}
	env, err := envfile.Load(in.EnvFile)
	if err != nil {
		t.Fatal(err)
	}
	if pw, _ := env.Get("SLSKD_PASSWORD"); pw == "" || pw == "__REPLACE_ME__" || pw == "slskd" {
		t.Fatalf("its page sign-in wasn't made: %q", pw)
	}
	for _, c := range fake.Calls {
		if strings.Contains(c, "sk-not-a-real-password") {
			t.Fatalf("the Soulseek password on a command line: %v", c)
		}
	}
}

// Without a Soulseek login, slskd waits for it rather than start signed out.
func TestSlskdWaitsForASoulseekLogin(t *testing.T) {
	media := t.TempDir()
	in, _, _ := fixture(t, nil,
		"MEDIA_ROOT="+media,
		"DOWNLOADS_ROOT="+filepath.Join(media, "downloads"),
		"PROTONVPN_WIREGUARD_PRIVATE_KEY=not-a-real-key",
	)
	sel, err := selector.Resolve(in.Catalog, []string{"slskd"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Build(in, sel)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ids(plan.Start), "slskd") {
		t.Fatalf("starts slskd with no Soulseek login: %s", ids(plan.Start))
	}
	var why string
	for _, s := range plan.Skips {
		if s.App.ID == "slskd" {
			why = s.Reason
		}
	}
	if !strings.Contains(why, "SOULSEEK_USER") {
		t.Fatalf("slskd's skip: %q", why)
	}
}
