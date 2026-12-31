package outside

import (
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// kumaCopy writes a night's copy of Uptime Kuma's database with monitors.
func kumaCopy(t *testing.T, dir, stamp string, values ...string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "kuma.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(file))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE monitor (id INTEGER PRIMARY KEY, name TEXT, type TEXT, url TEXT, hostname TEXT, port INTEGER, active BOOLEAN DEFAULT 1, upside_down BOOLEAN DEFAULT 0, basic_auth_pass TEXT);
		INSERT INTO monitor (name, type, url, hostname, port, active, upside_down, basic_auth_pass) VALUES ` + strings.Join(values, ",")); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(dir, "uptime-kuma-"+stamp+".sqlite.gz"))
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(out)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(zw.Close(), out.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestFromKuma(t *testing.T) {
	dir, tmp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	mine := func(host string, port int) bool { return host == "paperless" || (host == "localhost" && port == 8096) }
	if _, err := FromKuma(context.Background(), dir, nil, mine); !errors.Is(err, ErrNoKumaCopy) {
		t.Fatalf("no copy: %v", err)
	}
	kumaCopy(t, dir, "20261229-050000", `('Old', 'http', 'https://old.example.com', NULL, NULL, 1, 0, NULL)`)
	kumaCopy(t, dir, "20261230-050000",
		`('Paperless', 'http', 'http://paperless:8000', NULL, NULL, 1, 0, NULL)`,
		`('Jellyfin', 'http', 'http://host.docker.internal:8096', NULL, NULL, 1, 0, NULL)`,
		`('Blog', 'keyword', 'https://blog.example.com/', NULL, NULL, 1, 0, 'hunter2')`,
		`('Blog', 'http', 'https://second.example.com', NULL, NULL, 1, 0, NULL)`,
		`('NAS', 'port', 'https://', 'nas.local', 445, 1, 0, NULL)`,
		`('Router', 'ping', 'https://', '192.168.1.1', NULL, 1, 0, NULL)`,
		`('Bot', 'port', NULL, 'host.docker.internal', 9000, 1, 0, NULL)`,
		`('Paused', 'http', 'https://paused.example.com', NULL, NULL, 0, 0, NULL)`,
		`('Home', 'group', NULL, NULL, NULL, 1, 0, NULL)`,
		`('Known', 'http', 'https://known.example.com', NULL, NULL, 1, 0, NULL)`,
		`('Script', 'push', NULL, NULL, NULL, 1, 0, NULL)`,
		`('Other container', 'http', 'http://some-bot:80', NULL, NULL, 1, 0, NULL)`,
		`('Must be off', 'http', 'https://off.example.com', NULL, NULL, 1, 1, NULL)`,
		`('With a key', 'http', 'https://api.example.com/?key=secret', NULL, NULL, 1, 0, NULL)`)
	got, err := FromKuma(context.Background(), dir, []Address{{Name: "Mine", Address: "https://known.example.com"}}, mine)
	if err != nil {
		t.Fatal(err)
	}
	want := Kuma{Found: []Address{{Name: "Blog", Address: "https://blog.example.com/"}, {Name: "Blog 2", Address: "https://second.example.com"}, {Name: "NAS", Address: "nas.local:445"}, {Name: "Router", Address: "192.168.1.1"}, {Name: "Bot", Address: "localhost:9000"}},
		Apps: 2, Already: 1, Left: []string{"Script", "Other container", "Must be off", "With a key"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("the unpacked copy is still there: %v", left)
	}
	// What it found can be added as it is.
	root := t.TempDir()
	if err := AddAddresses(root, got.Found); err != nil {
		t.Fatal(err)
	}
	// All or none.
	if err := AddAddresses(root, []Address{{Name: "Good", Address: "example.org"}, {Name: "Bad", Address: "ftp://x"}}); err == nil {
		t.Error("took a bad one")
	}
	if list, _ := Addresses(root); !reflect.DeepEqual(list, got.Found) {
		t.Errorf("kept %+v", list)
	}
	if err := os.WriteFile(filepath.Join(dir, "uptime-kuma-20261231-050000.sqlite.gz"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := FromKuma(context.Background(), dir, nil, mine); err == nil || errors.Is(err, ErrNoKumaCopy) {
		t.Errorf("a damaged copy: %v", err)
	}
}
