package cli

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// Every alert says what it is about: one that doesn't would come as "Something stops", whatever was chosen for its kind.
func TestEveryAlertHasAKind(t *testing.T) {
	n := 0
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files := token.NewFileSet()
		f, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(x ast.Node) bool {
			// What a tap asked for (a test, the first one to a device) goes straight out.
			if call, ok := x.(*ast.CallExpr); ok {
				if s, ok := call.Fun.(*ast.SelectorExpr); ok && (s.Sel.Name == "SendNow" || s.Sel.Name == "PushTo") {
					return false
				}
			}
			lit, ok := x.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if s, ok := lit.Type.(*ast.SelectorExpr); !ok || s.Sel.Name != "Message" || len(lit.Elts) == 0 {
				return true
			} else if pkg, ok := s.X.(*ast.Ident); !ok || pkg.Name != "notify" {
				return true
			}
			n++
			for _, e := range lit.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok && kv.Key.(*ast.Ident).Name == "Kind" {
					return true
				}
			}
			t.Errorf("%s: an alert with no Kind", files.Position(lit.Pos()))
			return true
		})
		return nil
	})
	if err != nil || n < 15 {
		t.Errorf("read %d alerts: %v", n, err)
	}
}

// screen catches what would show on the computer's screen.
func screen(t *testing.T) *[]string {
	t.Helper()
	var shown []string
	was := DesktopNotify
	DesktopNotify = func(_ context.Context, title, _ string) error { shown = append(shown, title); return nil }
	t.Cleanup(func() { DesktopNotify = was })
	return &shown
}

func at(t *testing.T, now time.Time) {
	t.Helper()
	was := AlertNow
	AlertNow = func() time.Time { return now }
	t.Cleanup(func() { AlertNow = was })
}

// A kind comes where it was chosen to, and the record keeps it either way.
func TestAnAlertGoesWhereItsKindWasChosen(t *testing.T) {
	h, store, d, x := pushHome(t, "ipad", "phone")
	shown := screen(t)
	if err := h.SetEnv("DESKTOP_ALERTS", "true"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAlerts(d["phone"].ID, companion.DeviceAlerts{Muted: []string{"updates"}, Private: true, NoBadge: true}); err != nil {
		t.Fatal(err)
	}
	send := func(k notify.Kind, c notify.Choice) {
		t.Helper()
		if err := notify.SetChoice(h.Root, k, c); err != nil {
			t.Fatal(err)
		}
		h.Alert(context.Background(), "tunnel-watchdog", notify.Message{Kind: k, Title: string(k), Body: "Immich", Priority: 3})
	}
	send(notify.KindUpdates, notify.Choice{})
	send(notify.KindBack, notify.Choice{ScreenOff: true})
	send(notify.KindLibrary, notify.Choice{PhonesOff: true})
	send(notify.KindWeekly, notify.Choice{Off: true})
	if got := strings.Join(*shown, ","); got != "updates,library" {
		t.Errorf("on the screen: %s", got)
	}
	titles := func(l []pushed) string {
		var s []string
		for _, p := range l {
			s = append(s, p.Title)
		}
		return strings.Join(s, ",")
	}
	if got := titles(x.of("ipad")); got != "updates,back" {
		t.Errorf("the iPad: %s", got)
	}
	// The phone hears no updates, and is told no more than that there is one.
	got := x.of("phone")
	if len(got) != 1 || !got[0].NoBadge || strings.Contains(got[0].Title+got[0].Body, "back") || strings.Contains(got[0].Body, "Immich") {
		t.Errorf("the phone: %+v", got)
	}
	db, err := history.Open(h.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	kept, err := db.Alerts(10)
	if err != nil || len(kept) != 4 {
		t.Fatalf("kept %+v: %v", kept, err)
	}
	for _, a := range kept {
		if a.Topic != "tunnel-watchdog" || a.Kind != a.Title {
			t.Errorf("kept as %+v", a)
		}
	}
}

// The daily summary tells each place only the kinds that go there, once.
func TestTheDailySummaryGoesWhereItsKindsDo(t *testing.T) {
	h, store, d, x := pushHome(t, "ipad", "phone")
	shown := screen(t)
	if err := h.SetEnv("DESKTOP_ALERTS", "true"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetAlerts(d["phone"].ID, companion.DeviceAlerts{Muted: []string{"updates"}}); err != nil {
		t.Fatal(err)
	}
	for k, c := range map[notify.Kind]notify.Choice{notify.KindUpdates: {Summary: true}, notify.KindLibrary: {Summary: true, ScreenOff: true}} {
		if err := notify.SetChoice(h.Root, k, c); err != nil {
			t.Fatal(err)
		}
	}
	at(t, time.Date(2027, 1, 1, 4, 0, 0, 0, time.Local))
	h.Alert(context.Background(), "watchtower", notify.Message{Title: "Komga updated"})
	h.Alert(context.Background(), "tunnel-watchdog", notify.Message{Kind: notify.KindLibrary, Title: "A link broke"})
	h.DailySummary(context.Background())
	if len(*shown)+len(x.of("ipad"))+len(x.of("phone")) != 0 {
		t.Fatal("told before the summary's hour")
	}
	at(t, time.Date(2027, 1, 1, 18, 1, 0, 0, time.Local))
	h.DailySummary(context.Background())
	h.DailySummary(context.Background())
	if got := x.of("ipad"); len(got) != 1 || got[0].Body != "Komga updated\nA link broke" {
		t.Errorf("the iPad: %+v", got)
	}
	if got := x.of("phone"); len(got) != 1 || got[0].Body != "A link broke" {
		t.Errorf("the phone: %+v", got)
	}
	if len(*shown) != 1 {
		t.Errorf("the screen: %v", *shown)
	}
}
