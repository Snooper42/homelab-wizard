package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// backupJob writes one job's backup as the stand-in Duplicati restores it:
// Duplicati's file, the passphrase that opens it, and the files it holds.
func backupJob(t *testing.T, folder, job, passphrase string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(folder, job)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		p := filepath.Join(dir, "files", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(dir, "duplicati-20261030T050000Z.dlist.zip.aes"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "passphrase"), []byte(passphrase), 0o644)
}

// The nightly rebuild of Nov 4 and 5, 2026 stopped at its first step:
// Duplicati's image came from a registry spacing out downloads (ghcr.io's
// per-minute limit, shared by every machine behind the same address), and
// docker run, unlike Compose, never tried again. The image is pulled first
// now, waiting out a busy registry.
func TestRebuildWaitsOutABusyRegistry(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	old := docker.RegistryBusyWaits
	docker.RegistryBusyWaits = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { docker.RegistryBusyWaits = old })
	t.Setenv("FAKE_REGISTRY_BUSY", "2")
	src, _ := clitest.RepoCopy(t)
	env, err := os.ReadFile(filepath.Join(src, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	backupJob(t, folder, "secrets", "sesame", map[string]string{"homelab.env": string(env) + "\nDUPLICATI_PASSPHRASE=open-the-rest\n"})
	fresh, _ := clitest.RepoCopy(t)
	_ = os.Remove(filepath.Join(fresh, ".env"))
	t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "sesame")
	out, _ := homelabCmd(t, fresh, "", "rebuild", folder, "--apply")
	if strings.Contains(out, "toomanyrequests") || strings.Contains(out, "Homelab Secrets:") {
		t.Fatalf("stopped at a busy registry:\n%s", out)
	}
	if got := envMapOf(t, fresh)["DUPLICATI_PASSPHRASE"]; got != "open-the-rest" {
		t.Errorf(".env not restored (%q):\n%s", got, out)
	}
	if n := strings.Count(clitest.ReadCalls(t, calls), "pull --quiet lscr.io/linuxserver/duplicati"); n != 3 {
		t.Errorf("Duplicati's image pulled %d times, want 3 (busy twice):\n%s", n, clitest.ReadCalls(t, calls))
	}
}

// A machine lost, a new homelab folder, and the backup folder: rebuild
// restores .env and the household's records with the Secrets passphrase,
// the apps' data with the passphrase .env holds, and starts the homelab;
// a wrong passphrase stops it before anything is written, and the
// passphrase never goes on a command line.
func TestRebuild(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	old, media := clitest.RepoCopy(t)
	for _, d := range []string{"photos", "downloads"} {
		_ = os.MkdirAll(filepath.Join(media, d), 0o755)
	}
	env, err := os.ReadFile(filepath.Join(old, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	env = append(env, []byte("\nDUPLICATI_PASSPHRASE=open-the-rest\nDUPLICATI_PORT=1\n")...)
	folder := t.TempDir()
	backupJob(t, folder, "secrets", "sesame", map[string]string{
		"homelab.env":          string(env),
		"data/people.json":     `[{"name":"Anna"}]`,
		"data/people/anna.txt": "anna",
	})
	backupJob(t, folder, "appdata", "open-the-rest", map[string]string{"mealie/mealie.db": "recipes"})
	backupJob(t, folder, "infrastructure", "open-the-rest", map[string]string{"custom/myapp/compose.yaml": "services: {}\n", "media/compose.yaml": "not mine"})

	fresh, _ := clitest.RepoCopy(t)
	_ = os.Remove(filepath.Join(fresh, ".env"))
	t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "not it")
	if out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply"); code == 0 || !strings.Contains(out, "the passphrase does not open it") {
		t.Fatalf("a wrong passphrase (exit %d):\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(fresh, ".env")); err == nil {
		t.Error(".env was written with a wrong passphrase")
	}

	t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "sesame")
	out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply")
	if code != 0 {
		t.Fatalf("rebuild: exit %d:\n%s\n%s", code, out, clitest.ReadCalls(t, calls))
	}
	// The app's bar says each part in plain words, and gets to its end.
	for _, step := range []string{"Opening your settings", "Bringing back your apps' data", "Bringing back your own apps", "Loading the databases", "Starting your apps", "[7/7] Turning the nightly backups on again"} {
		if !strings.Contains(out, step) {
			t.Errorf("no step %q:\n%s", step, out)
		}
	}
	// .env, its restored copy, and the household's records are this
	// account's alone (a mode Windows does not keep).
	if runtime.GOOS != "windows" {
		for _, f := range []string{".env", "recovery-staging/secrets/homelab.env", "data/people.json"} {
			if info, err := os.Stat(filepath.Join(fresh, f)); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%s: %v %v", f, info, err)
			}
		}
	}
	got := envMapOf(t, fresh)
	if got["DUPLICATI_PASSPHRASE"] != "open-the-rest" || got["BACKUP_DESTINATION"] != folder {
		t.Errorf("the restored .env: passphrase %q, backups to %q", got["DUPLICATI_PASSPHRASE"], got["BACKUP_DESTINATION"])
	}
	for path, want := range map[string]string{
		"data/people.json":                 `[{"name":"Anna"}]`,
		"data/people/anna.txt":             "anna",
		"data/appdata/mealie/mealie.db":    "recipes",
		"stacks/custom/myapp/compose.yaml": "services: {}\n",
	} {
		if data, _ := os.ReadFile(filepath.Join(fresh, path)); string(data) != want {
			t.Errorf("%s: %q", path, data)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(fresh, "stacks", "media", "compose.yaml")); string(data) == "not mine" {
		t.Error("the backup's stacks replaced the homelab's own files")
	}
	log := clitest.ReadCalls(t, calls)
	if strings.Contains(log, "sesame") || strings.Contains(log, "open-the-rest") {
		t.Errorf("a passphrase went on a command line:\n%s", log)
	}
	if !strings.Contains(log, "duplicati-cli") || !strings.Contains(log, "-e PASSPHRASE") {
		t.Errorf("not restored with Duplicati's command line:\n%s", log)
	}
	// Each restore can write to its own folder only, and only the apps' own
	// folders may have links that lead out of them.
	for _, l := range strings.Split(log, "\n") {
		if !strings.Contains(l, "duplicati-cli") {
			continue
		}
		mounts, apps := strings.Count(l, " -v "), strings.Contains(l, "/destination/appdata") || strings.Contains(l, "/destination/stack-data")
		if mounts != 2 || !strings.Contains(l, ":/destination:ro ") || !strings.Contains(l, ":/restore ") {
			t.Errorf("a restore that can write elsewhere: %s", l)
		}
		if strings.Contains(l, "allow-restore-outside") != apps {
			t.Errorf("links that lead out, for the apps' own folders only: %s", l)
		}
	}
	if _, err := os.Stat(filepath.Join(fresh, "data", "homelab-rebuild-done.json")); err != nil {
		t.Error("the rebuild is not marked done")
	}
	if !strings.Contains(out, "Left to do") {
		t.Errorf("no list of what is left:\n%s", out)
	}
	if out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply"); code == 0 || !strings.Contains(out, "already has apps' data") {
		t.Errorf("rebuilding twice (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, fresh, "", "rebuild", t.TempDir(), "--apply"); code == 0 || !strings.Contains(out, "no Homelab Secrets backup") {
		t.Errorf("a folder with no backups (exit %d):\n%s", code, out)
	}
	empty := t.TempDir()
	backupJob(t, empty, "secrets", "sesame", nil)
	again, _ := clitest.RepoCopy(t)
	_ = os.Remove(filepath.Join(again, ".env"))
	if out, code := homelabCmd(t, again, "", "rebuild", empty, "--apply"); code == 0 || !strings.Contains(out, "holds no files") {
		t.Errorf("a Secrets backup of an empty folder (exit %d):\n%s", code, out)
	}
}

// An app's folder can hold a link that names a place inside its container.
// It comes back as it was, and what Duplicati warns of is said without
// stopping the rebuild; a file that can't be restored does stop it.
func TestRebuildGoesOnPastWarnings(t *testing.T) {
	for _, c := range []struct {
		name, ends, said string
		whole            bool
	}{
		{"a link", "", "Homelab AppData restored", true},
		{"a warning", "2 Failed to apply metadata to file: \"/restore/mealie/\", message: made up", "Homelab AppData: mealie/ came back, but not its date or who may open it", true},
		{"a file left out", "3 Failed to restore file /restore/mealie/mealie.db: made up", "Failed to restore file mealie/mealie.db: made up", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			clitest.FakeDocker(t, nil)
			fakeSystemctl(t)
			old, media := clitest.RepoCopy(t)
			for _, d := range []string{"photos", "downloads"} {
				_ = os.MkdirAll(filepath.Join(media, d), 0o755)
			}
			env, err := os.ReadFile(filepath.Join(old, ".env"))
			if err != nil {
				t.Fatal(err)
			}
			folder := t.TempDir()
			backupJob(t, folder, "secrets", "sesame", map[string]string{"homelab.env": string(env) + "\nDUPLICATI_PASSPHRASE=open-the-rest\nDUPLICATI_PORT=1\n"})
			backupJob(t, folder, "appdata", "open-the-rest", map[string]string{"mealie/mealie.db": "recipes"})
			const to = "/config/lib/b"
			if err := os.Symlink(to, filepath.Join(folder, "appdata", "files", "mealie", "latest")); err != nil {
				t.Skipf("no links here: %v", err)
			}
			if c.ends != "" {
				if err := os.WriteFile(filepath.Join(folder, "appdata", "ends"), []byte(c.ends), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			fresh, _ := clitest.RepoCopy(t)
			_ = os.Remove(filepath.Join(fresh, ".env"))
			t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "sesame")
			out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply")
			if (code == 0) != c.whole || !strings.Contains(out, c.said) || strings.Contains(out, "Duration of restore") && c.whole {
				t.Errorf("exit %d, want %q said:\n%s", code, c.said, out)
			}
			if got, err := os.Readlink(filepath.Join(fresh, "data", "appdata", "mealie", "latest")); err != nil || filepath.ToSlash(got) != to {
				t.Errorf("the link came back as %q (%v)", got, err)
			}
			if data, _ := os.ReadFile(filepath.Join(fresh, "data", "appdata", "mealie", "mealie.db")); string(data) != "recipes" {
				t.Errorf("mealie.db: %q", data)
			}
		})
	}
}

// A rebuild that fails with some of the files back is run again as it was:
// what it restored is its own to replace, so it asks for no --force, and
// it never takes the half it has for a whole one.
func TestRebuildRunAgainAfterFailingHalfway(t *testing.T) {
	clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	old, media := clitest.RepoCopy(t)
	for _, d := range []string{"photos", "downloads"} {
		_ = os.MkdirAll(filepath.Join(media, d), 0o755)
	}
	env, err := os.ReadFile(filepath.Join(old, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	backupJob(t, folder, "secrets", "sesame", map[string]string{"homelab.env": string(env) + "\nDUPLICATI_PASSPHRASE=open-the-rest\nDUPLICATI_PORT=1\n"})
	backupJob(t, folder, "appdata", "open-the-rest", map[string]string{"mealie/mealie.db": "recipes"})
	// The last job does not open: the apps' data is back by then.
	backupJob(t, folder, "infrastructure", "another", map[string]string{"custom/myapp/compose.yaml": "services: {}\n"})
	fresh, _ := clitest.RepoCopy(t)
	_ = os.Remove(filepath.Join(fresh, ".env"))
	t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "sesame")
	if out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply"); code == 0 {
		t.Fatalf("a job that does not open is no failure:\n%s", out)
	}
	if got, _ := os.ReadFile(filepath.Join(fresh, "data", "appdata", "mealie", "mealie.db")); string(got) != "recipes" {
		t.Fatalf("the apps' data was not back before it failed: %q", got)
	}
	// Set up afresh after it failed, and used: what is here is newer than the backup.
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_mealie-mealie-1", Image: "x", Project: "homelab_mealie", Service: "mealie"}})
	if out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply"); code == 0 || !strings.Contains(out, "apps have started here since") {
		t.Fatalf("replaced a homelab in use (exit %d):\n%s", code, out)
	}
	clitest.FakeDocker(t, nil)
	backupJob(t, folder, "infrastructure", "open-the-rest", nil)
	out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply")
	if code != 0 || strings.Contains(out, "restored from it already") {
		t.Fatalf("run again (exit %d):\n%s", code, out)
	}
	if got, _ := os.ReadFile(filepath.Join(fresh, "stacks", "custom", "myapp", "compose.yaml")); string(got) != "services: {}\n" {
		t.Errorf("your own app: %q", got)
	}
}

// A link in a restored backup is left out, not followed out of it.
func TestCopyTreeLeavesLinks(t *testing.T) {
	src, dst, outside := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("not for the copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "kept"), []byte("kept"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(src, "link")); err != nil {
		t.Skip("no links here:", err)
	}
	if err := cli.CopyTree(src, dst, true); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "kept")); err != nil || string(b) != "kept" {
		t.Fatalf("kept: %q, %v", b, err)
	}
	if _, err := os.Lstat(filepath.Join(dst, "link")); !os.IsNotExist(err) {
		t.Fatalf("the link was copied: %v", err)
	}
	if err := cli.CopyTree(filepath.Join(src, "missing"), dst, false); err != nil {
		t.Fatalf("a missing folder: %v", err)
	}
}

// A rebuild puts the backed-up .env in place while the agent and the app
// may read it: they read the old file or the restored one, never half.
func TestRebuildReplacesEnvWhole(t *testing.T) {
	root := t.TempDir()
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env")}}
	staging := t.TempDir()
	if err := os.MkdirAll(filepath.Join(staging, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	versions := []string{strings.Repeat("TZ=America/New_York\n", 1<<16), strings.Repeat("TZ=Europe/Berlin\n", 1<<16)}
	if err := os.WriteFile(h.EnvFile, []byte(versions[0]), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	torn := make(chan int, 1)
	go func() {
		defer close(torn)
		for {
			select {
			case <-done:
				return
			default:
			}
			data, err := os.ReadFile(h.EnvFile)
			if err == nil && string(data) != versions[0] && string(data) != versions[1] {
				torn <- len(data)
				return
			}
		}
	}()
	for i := range 200 {
		if err := os.WriteFile(filepath.Join(staging, "homelab.env"), []byte(versions[(i+1)%2]), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := h.BackupCmd().TakeSecrets(staging); err != nil {
			t.Fatal(err)
		}
	}
	close(done)
	if n, ok := <-torn; ok {
		t.Fatalf("a reader found half a .env (%d bytes)", n)
	}
	if fi, err := os.Stat(h.EnvFile); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Errorf(".env: %v %v", fi.Mode(), err)
	}
}

// Without the Secrets passphrase nothing is opened or written, and it says where to give it; a wrong one is no better.
func TestRebuildNeedsThePassphrase(t *testing.T) {
	clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	folder := t.TempDir()
	backupJob(t, folder, "secrets", "sesame", map[string]string{"homelab.env": "TZ=Europe/Madrid\n"})
	backupJob(t, folder, "appdata", "open-the-rest", map[string]string{"mealie/mealie.db": "recipes"})
	fresh, _ := clitest.RepoCopy(t)
	env := filepath.Join(fresh, ".env")
	_ = os.Remove(env)
	for _, c := range []struct{ given, want string }{
		{"", "DUPLICATI_SECRETS_PASSPHRASE is needed"},
		{"not-sesame", ""},
	} {
		t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", c.given)
		out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply")
		if code == 0 || !strings.Contains(out, c.want) || c.given != "" && strings.Contains(out, c.given) {
			t.Errorf("%q: exit %d:\n%s", c.given, code, out)
		}
		if _, err := os.Stat(env); err == nil {
			t.Errorf("%q: an .env was written", c.given)
		}
		if _, err := os.Stat(filepath.Join(fresh, "data", "appdata", "mealie", "mealie.db")); err == nil {
			t.Errorf("%q: apps' data was written", c.given)
		}
	}
}

// The apps' data on a drive this machine doesn't have: the rebuild stops
// before it makes the old computer's folder here, and run again it carries on
// with the folder chosen since, not the backup's setting put back over it.
func TestRebuildStopsForTheAppsDataFolder(t *testing.T) {
	clitest.FakeDocker(t, nil)
	fakeSystemctl(t)
	old, media := clitest.RepoCopy(t)
	for _, d := range []string{"photos", "downloads"} {
		_ = os.MkdirAll(filepath.Join(media, d), 0o755)
	}
	env, err := os.ReadFile(filepath.Join(old, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(t.TempDir(), "Fast", "homelab-appdata")
	folder := t.TempDir()
	backupJob(t, folder, "secrets", "sesame", map[string]string{"homelab.env": string(env) + "\nDUPLICATI_PASSPHRASE=open-the-rest\nDUPLICATI_PORT=1\nAPPDATA_ROOT=" + filepath.ToSlash(away) + "\n"})
	backupJob(t, folder, "appdata", "open-the-rest", map[string]string{"mealie/mealie.db": "recipes"})
	fresh, _ := clitest.RepoCopy(t)
	_ = os.Remove(filepath.Join(fresh, ".env"))
	t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "sesame")
	out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply")
	if code == 0 || !strings.Contains(out, "APPDATA_ROOT (the apps' data) is ") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Dir(away)); !os.IsNotExist(err) {
		t.Errorf("the old computer's folder was made here: %v", err)
	}
	chosen := filepath.Join(t.TempDir(), "apps")
	got, err := os.ReadFile(filepath.Join(fresh, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fresh, ".env"), []byte(strings.ReplaceAll(string(got), filepath.ToSlash(away), filepath.ToSlash(chosen))), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "")
	if out, code := homelabCmd(t, fresh, "", "rebuild", folder, "--apply"); code != 0 {
		t.Fatalf("carrying on (exit %d):\n%s", code, out)
	}
	if data, _ := os.ReadFile(filepath.Join(chosen, "mealie", "mealie.db")); string(data) != "recipes" {
		t.Errorf("the apps' data isn't in the folder chosen: %q", data)
	}
}
