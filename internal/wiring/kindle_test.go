package wiring

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/calibre"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// atStop looks at the moment a container is stopped.
type atStop struct {
	*docker.FakeRunner
	look func()
}

func (r atStop) Output(ctx context.Context, bin string, args ...string) ([]byte, error) {
	if args[0] == "stop" {
		r.look()
	}
	return r.FakeRunner.Output(ctx, bin, args...)
}

// Calibre-Web is given the mail account in .env while it is stopped, once;
// with no account set there is no such link.
func TestKindleMail(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".key"), []byte("AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"CREATE TABLE settings (mail_server TEXT, mail_port INTEGER, mail_use_ssl SMALLINT, mail_login TEXT, mail_from TEXT, mail_server_type SMALLINT, mail_password_e TEXT)", "INSERT INTO settings (mail_port) VALUES (25)"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	fake := &docker.FakeRunner{}
	w := &Wirer{Env: map[string]string{}, Docker: &docker.Client{Runner: fake, Bin: "docker"},
		Apps: map[string]App{calibre.Service: {ID: calibre.Service, Name: "Calibre-Web Automated", ConfigDir: dir, container: "books-1"}}}
	if got := w.Plan(); len(got) != 0 {
		t.Fatalf("no account is set, yet: %+v", got)
	}
	w.Env = map[string]string{"KINDLE_SMTP_HOST": "smtp.example.test", "KINDLE_SMTP_USER": "books@example.test", "KINDLE_SMTP_PASSWORD": "kindle-secret"}
	w.Stopped = stopped.Path(t.TempDir())
	noted := ""
	w.Docker.Runner = atStop{fake, func() { noted = stopped.Load(w.Stopped)[calibre.Service].Why }}
	got := w.Apply(context.Background(), nil)
	if len(got) != 1 || got[0].State != "done" || got[0].App != calibre.Service || got[0].Label != "Send to Kindle" {
		t.Fatalf("first: %+v", got)
	}
	calls := strings.Join(fake.Calls, "\n")
	if stop, start := strings.Index(calls, "stop books-1"), strings.Index(calls, "start books-1"); stop < 0 || start < stop {
		t.Errorf("stopped, then started again:\n%s", calls)
	}
	if noted != stopped.ForAJob || len(stopped.Load(w.Stopped)) != 0 {
		t.Errorf("noted %q as it stopped, and after: %+v", noted, stopped.Load(w.Stopped))
	}
	if strings.Contains(calls, "kindle-secret") {
		t.Error("the password is in a command")
	}
	fake.Calls = nil
	if got = w.Apply(context.Background(), nil); got[0].State != "already" || len(fake.Calls) != 0 {
		t.Errorf("again: %+v, %v", got, fake.Calls)
	}
	w.Env["KINDLE_SMTP_PORT"] = "smtp"
	if got = w.Apply(context.Background(), nil); got[0].State != "failed" || strings.Contains(got[0].Detail, "kindle-secret") {
		t.Errorf("a bad port: %+v", got)
	}
}
