package export

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretName(t *testing.T) {
	for name, want := range map[string]bool{
		"password": true, "passwordHash": true, "smtp_pass": true, "SMTP_PASSWORD": true, "accessToken": true, "api_key": true, "apiKey": true, "openaiApiKey": true,
		"totp_secret": true, "client_secret": true, "OPENAI_API_KEY": true, "privateKey": true, "salt": true,
		"key": false, "configkey": false, "keyword": false, "tokenCount": false, "prompt_tokens": false, "passengers": false, "compass": false, "note": false, "hash": false, "monkey": false, "authtoken": true, "": false,
	} {
		if got := secretName(name); got != want {
			t.Errorf("secretName(%q) = %v", name, got)
		}
	}
	for name, want := range map[string]bool{
		"sessions": true, "django_session": true, "auth_token": true, "ApiKey": true, "webauthn_credentials": true, "password_resets": true, "oc_authtoken": true,
		"playbackSessions": false, "transactions": false, "users": false, "recipes": false,
	} {
		if got := lockTable(name); got != want {
			t.Errorf("lockTable(%q) = %v", name, got)
		}
	}
}

// What lets someone in is taken out of a table, and the household's own
// data is as it was.
func TestScrub(t *testing.T) {
	const s = "planted-secret"
	for name, c := range map[string][2]string{
		"a column":                {"id,email,password,note\n1,sam@example.test," + s + ",\"two\nlines, and a comma\"\n2,alex@example.test,,x\n", "id,email,password,note\n1,sam@example.test,(left out),\"two\nlines, and a comma\"\n2,alex@example.test,,x\n"},
		"a key and its value":     {"appid,configkey,configvalue\nmail,smtp_password," + s + "\nmail,theme,dark\n", "appid,configkey,configvalue\nmail,smtp_password,(left out)\nmail,theme,dark\n"},
		"settings kept as JSON":   {"id,config\n1,\"{\"\"host\"\":\"\"mail.example.test\"\",\"\"apiKey\"\": \"\"" + s + "\"\"}\"\n", "id,config\n1,\"{\"\"host\"\":\"\"mail.example.test\"\",\"\"apiKey\"\": \"\"(left out)\"\"}\"\n"},
		"a sign-in in an address": {"id,url\n1,https://sam:" + s + "@example.test/feed\n2,https://example.test/a:b@c\n", "id,url\n1,https://(left out)@example.test/feed\n2,https://example.test/a:b@c\n"},
		"an empty table":          {"", ""},
	} {
		var b bytes.Buffer
		if err := scrub(&b, strings.NewReader(c[0])); err != nil || b.String() != c[1] {
			t.Errorf("%s: %v\n got %q\nwant %q", name, err, b.String(), c[1])
		}
		if strings.Contains(b.String(), s) {
			t.Errorf("%s: the secret is still there", name)
		}
	}
}

// Both kinds of database: no planted secret in any file, and tables of
// sign-ins make none.
func TestTablesLeaveSecretsOut(t *testing.T) {
	const s = "planted-secret"
	dir := t.TempDir()
	n, err := PostgresTables(context.Background(), fakeExec{
		"from pg_database": "app\n",
		"from pg_tables":   "public|users|public.users\npublic|sessions|public.sessions\n",
		"public.users":     "id,name,password\n1,Sam," + s + "\n",
		"public.sessions":  "id,data\n1," + s + "\n",
	}, "c", filepath.Join(dir, "pg"))
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, f := range [][2]string{{"./api_tokens.csv", "id,value\n1," + s + "\n"}, {"./notes.csv", "id,note,share_token\n1,milk," + s + "\n"}} {
		_ = tw.WriteHeader(&tar.Header{Name: f[0], Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(f[1]))})
		_, _ = tw.Write([]byte(f[1]))
	}
	_ = tw.Close()
	if n, err := untar(&b, filepath.Join(dir, "lite"), ".csv"); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	files := 0
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			files++
			if data, _ := os.ReadFile(p); strings.Contains(string(data), s) {
				t.Errorf("%s has the secret:\n%s", p, data)
			}
		}
		return nil
	})
	if files != 2 {
		t.Errorf("%d files, not the users and the notes", files)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "lite", "notes.csv")); !strings.Contains(string(data), "milk") {
		t.Errorf("the notes: %s", data)
	}
}

// Paperless's manifest keeps each document's words, and loses its users' and mail accounts' passwords.
func TestScrubJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := ScrubJSON(path); err != nil {
		t.Errorf("with no manifest: %v", err)
	}
	const in = `[{"model": "auth.user", "fields": {"username": "sam", "password": "pbkdf2$planted"}}, {"model": "documents.document", "fields": {"title": "Lease", "content": "He said \\"password\\": \\"no\\""}}]`
	if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ScrubJSON(path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if want := strings.Replace(in, "pbkdf2$planted", LeftOut, 1); string(got) != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

// A database that fails halfway fails the table, rather than leaving half.
func TestScrubbedFails(t *testing.T) {
	err := toFile(filepath.Join(t.TempDir(), "x.csv"), func(w io.Writer) error {
		return scrubbed(w, func(w io.Writer) error {
			_, _ = io.WriteString(w, "id\n1\n")
			return errors.New("the connection closed")
		})
	})
	if err == nil || !strings.Contains(err.Error(), "the connection closed") {
		t.Errorf("%v", err)
	}
}
