package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// A rebuild checks each SQLite database before its app starts, and loads the
// checked copy only where the restored file is damaged or missing: before,
// the copies were made every night and loaded by nothing, so DroppedNeedle,
// whose database is in a volume no folder's backup holds, came back empty.
func TestARebuildPutsBackSQLiteCopiesOnlyWhereNeeded(t *testing.T) {
	fakeSystemctl(t)
	copies := map[string]string{} // recovery-staging's databases, by path
	add := func(app, stamp, body string) {
		var b bytes.Buffer
		zw := gzip.NewWriter(&b)
		_, _ = zw.Write([]byte(body))
		_ = zw.Close()
		copies["databases/"+app+"/"+app+"-"+stamp+".sqlite.gz"] = b.String()
	}
	add("mealie", "20261227-033000", "recipes")
	add("vaultwarden", "20261226-033000", "older passwords")
	add("vaultwarden", "20261227-033000", "passwords")
	add("droppedneedle", "20261227-033000", "albums")
	add("grocy", "20261227-033000", "pantry")
	add("wallos", "20260101-033000", "removed long ago")
	copies["databases/navidrome/navidrome-20261226-033000.sqlite.gz"] = "\x1f\x8bcut"

	rebuild := func(t *testing.T, running []docker.FakeContainer, flags ...string) (string, string, string) {
		calls := clitest.FakeDocker(t, running)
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
		backupJob(t, folder, "databases", "open-the-rest", copies)
		backupJob(t, folder, "appdata", "open-the-rest", map[string]string{"mealie/mealie.db": "x", "vaultwarden/db.sqlite3": "x", "grocy/data/grocy.db": "x", "navidrome/navidrome.db": "x"})
		fresh, _ := clitest.RepoCopy(t)
		_ = os.Remove(filepath.Join(fresh, ".env"))
		t.Setenv("DUPLICATI_SECRETS_PASSPHRASE", "sesame")
		out, code := homelabCmd(t, fresh, "", append([]string{"rebuild", folder, "--apply"}, flags...)...)
		if code != 0 {
			t.Fatalf("rebuild: exit %d:\n%s", code, out)
		}
		return out, clitest.ReadCalls(t, calls), filepath.Join(filepath.Dir(calls), "sqlite-stdin")
	}
	// put is the calls that loaded a copy into the database at path.
	put := func(log, path string) int {
		return strings.Count(log, `mv "$new" "$db" sh `+path+" ")
	}

	t.Run("each in its own state", func(t *testing.T) {
		t.Setenv("FAKE_SQLITE", "/app/cache/library.db=missing;/data/db.sqlite3=damaged;/config/data/grocy.db=unreadable;/data/navidrome.db=damaged")
		out, log, _ := rebuild(t, nil)
		if put(log, "/app/cache/library.db") != 1 || !strings.Contains(out, "droppedneedle loaded from droppedneedle-20261227-033000.sqlite.gz") {
			t.Errorf("DroppedNeedle's volume was not loaded:\n%s", out)
		}
		if !strings.Contains(log, "volume create --label com.docker.compose.project=homelab_media_automation --label com.docker.compose.volume=droppedneedle-cache homelab_media_automation_droppedneedle-cache") ||
			!strings.Contains(log, "-v homelab_media_automation_droppedneedle-cache:/app/cache homelab/sqlite:1") {
			t.Errorf("not into the volume Compose mounts:\n%s", log)
		}
		if put(log, "/data/db.sqlite3") != 1 || !strings.Contains(out, "vaultwarden: its database came back damaged, so vaultwarden-20261227-033000.sqlite.gz is in its place") || !strings.Contains(out, "db.sqlite3.damaged-") {
			t.Errorf("Vaultwarden's damaged database was not put right, or not said:\n%s", out)
		}
		if put(log, "/app/data/mealie.db") != 0 {
			t.Error("Mealie's good database was replaced")
		}
		// A check that could not be made is no reason to replace the file.
		if put(log, "/config/data/grocy.db") != 0 || !strings.Contains(out, "grocy: its database couldn't be checked, so it is left as it came back") {
			t.Errorf("Grocy's database, not checked:\n%s", out)
		}
		if !strings.Contains(out, "navidrome: its database is damaged, and none of its copies can be used") {
			t.Errorf("Navidrome has no good copy, and it was not said:\n%s", out)
		}
		if strings.Contains(log, "/var/www/html/db/wallos.db") {
			t.Error("Wallos, removed with its data, was brought back")
		}
		if loaded, started := strings.Index(log, `mv "$new" "$db" sh /data/db.sqlite3`), strings.LastIndex(log, " up --detach"); loaded > started {
			t.Error("the apps started before their databases were checked")
		}
	})

	t.Run("a newest copy that is no good", func(t *testing.T) {
		t.Setenv("FAKE_SQLITE", "/data/db.sqlite3=damaged")
		t.Setenv("FAKE_BAD_COPY", "passwords")
		out, _, stdin := rebuild(t, nil)
		if !strings.Contains(out, "vaultwarden-20261227-033000.sqlite.gz can't be used") || !strings.Contains(out, "so vaultwarden-20261226-033000.sqlite.gz is in its place") {
			t.Errorf("the night before's copy was not used:\n%s", out)
		}
		if got, _ := os.ReadFile(stdin); string(got) != copies["databases/vaultwarden/vaultwarden-20261226-033000.sqlite.gz"] {
			t.Error("another copy was loaded")
		}
	})

	t.Run("over a homelab still running", func(t *testing.T) {
		t.Setenv("FAKE_SQLITE", "/data/db.sqlite3=damaged")
		_, log, _ := rebuild(t, []docker.FakeContainer{{Name: "vaultwarden", Image: "x", Running: true, Project: "homelab_security", Service: "vaultwarden"}}, "--force")
		stop, loaded := strings.Index(log, "\nstop vaultwarden\n"), strings.Index(log, `mv "$new" "$db" sh /data/db.sqlite3`)
		if stop < 0 || loaded < stop || !strings.Contains(log[loaded:], "\nstart vaultwarden\n") {
			t.Errorf("the database was changed under a running app (stop %d, load %d)", stop, loaded)
		}
	})
}
