package servecmd

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Each member set up for them gets their own reminders on their own topic, and nobody else hears of them: not another
// member, nor this computer's screen, log or record of alerts. Hidden amounts stay hidden.
func TestAMembersRemindersAreTheirsAlone(t *testing.T) {
	type msg struct{ topic, title, body string }
	var sent []msg
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, msg{strings.TrimPrefix(r.URL.Path, "/"), r.Header.Get("Title"), string(b)})
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	root, _ := clitest.RepoCopy(t, "NTFY_PORT="+u.Port(), "NTFY_PUBLISH_TOKEN=tk_test", "NTFY_PASSWORD_SAM=x", "NTFY_PASSWORD_KIM=x", "NTFY_PASSWORD_LEE=x", "NTFY_PASSWORD_ANN=x")
	var shown []string
	was := cli.DesktopNotify
	cli.DesktopNotify = func(_ context.Context, title, _ string) error { shown = append(shown, title); return nil }
	t.Cleanup(func() { cli.DesktopNotify = was })
	out := &bytes.Buffer{}
	h, err := newCmd(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	// Sam shows amounts, Kim hides them, Ben isn't set up, Lee has left, Ann keeps hers private.
	if err := people.Save(people.Path(root), []people.Person{{Username: "sam", Name: "Sam"}, {Username: "kim", Name: "Kim"}, {Username: "ben", Name: "Ben"},
		{Username: "lee", Name: "Lee", Removed: time.Now()}, {Username: "ann", Name: "Ann"}}); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"sam", "kim", "ben", "lee", "ann"} {
		if err := os.MkdirAll(MemberRoot(root, who)+"/data", 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := finance.Save(finance.Path(MemberRoot(root, who)), finance.Plan{Updated: "2026-10-30", HideAmounts: who == "kim",
			Accounts: []finance.Account{{Name: "Checking", Kind: finance.Checking, Balance: 5000}},
			People:   []finance.Earner{{Name: who, Net: 2000, Schedule: finance.Schedule{Every: finance.Biweekly, Start: "2026-11-06"}}},
			Payments: []finance.Payment{{Name: "Rent of " + who, Amount: 1845, Schedule: finance.Schedule{Every: finance.Monthly, Start: "2026-01-01"}}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(finance.SealedPath(MemberRoot(root, "ann")), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 31, 3, 30, 0, 0, time.Local)
	h.SendFinanceReminders(context.Background(), day)
	h.SendFinanceReminders(context.Background(), day.Add(time.Hour))
	got := map[string]msg{}
	for _, m := range sent {
		if _, twice := got[m.topic]; twice {
			t.Errorf("%s twice", m.topic)
		}
		got[m.topic] = m
	}
	if len(got) != 2 || !strings.Contains(got["finances-sam"].title, "Rent of sam $1,845.00") || !strings.Contains(got["finances-kim"].title, "Rent of kim") {
		t.Fatalf("sent: %+v", sent)
	}
	if k := got["finances-kim"]; strings.ContainsAny(strings.ReplaceAll(k.title+k.body, "•••", ""), "0123456789") {
		t.Errorf("hidden amounts show: %+v", k)
	}
	if len(shown) != 0 {
		t.Errorf("on this computer's screen: %v", shown)
	}
	if text := out.String(); strings.Contains(text, "Rent of") || strings.Contains(text, "1,845") {
		t.Errorf("the log says it: %s", text)
	}
	// Nothing of theirs anywhere under the homelab but their own folders.
	_ = filepath.WalkDir(filepath.Join(root, "data"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path, filepath.Join(root, "data", "members")) {
			return nil
		}
		if b, _ := os.ReadFile(path); strings.Contains(string(b), "Rent of") {
			t.Errorf("%s says it", path)
		}
		return nil
	})
}
