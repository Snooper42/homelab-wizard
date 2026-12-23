package notify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ntfyHeard is an ntfy that answers with the status code given, and what it took.
func ntfyHeard(t *testing.T, code *int) (*Client, *[]string) {
	t.Helper()
	var heard []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if *code != http.StatusOK {
			w.WriteHeader(*code)
			return
		}
		body, _ := io.ReadAll(r.Body)
		heard = append(heard, r.URL.Path+" | "+r.Header.Get("Title")+" | "+r.Header.Get("Priority")+" | "+string(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL), &heard
}

// Alerts ntfy couldn't take go once it answers, in order, each with when it
// was from; until then all are kept, and once sent none is.
func TestUnsentAlertsGoOnceNtfyAnswers(t *testing.T) {
	root, now := t.TempDir(), time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	for i, title := range []string{"Radarr is down", "Sonarr is down"} {
		if err := KeepUnsent(root, "tunnel-watchdog", Message{Title: title, Body: "Not answering.", Priority: 4}, now.Add(time.Duration(i-60)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	code := http.StatusBadGateway
	c, heard := ntfyHeard(t, &code)
	if n := c.SendUnsent(context.Background(), root, "off", now); n != 0 {
		t.Fatalf("sent %d while ntfy is failing", n)
	}
	code = http.StatusOK
	if n := c.SendUnsent(context.Background(), root, "off", now); n != 2 || len(*heard) != 2 {
		t.Fatalf("sent %d: %q", n, *heard)
	}
	if h := *heard; !strings.HasPrefix(h[0], "/tunnel-watchdog | Radarr is down | 4 | Not answering.") || !strings.Contains(h[0], "From 11:00") || !strings.Contains(h[1], "Sonarr is down") {
		t.Errorf("the phone heard %q", h)
	}
	if c.SendUnsent(context.Background(), root, "off", now); len(*heard) != 2 {
		t.Errorf("sent again: %q", *heard)
	}
	if _, err := os.Stat(unsentPath(root)); err == nil {
		t.Error("nothing left to send, still a file")
	}
}

// Half a day on, an alert is old news; of many, the newest are kept; one
// ntfy refuses isn't tried for ever.
func TestUnsentAlertsAreNotKeptForEver(t *testing.T) {
	root, now := t.TempDir(), time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	keep := func(title string, at time.Time) {
		t.Helper()
		if err := KeepUnsent(root, "watchtower", Message{Title: title}, at); err != nil {
			t.Fatal(err)
		}
	}
	keep("yesterday's", now.Add(-13*time.Hour))
	code := http.StatusOK
	c, heard := ntfyHeard(t, &code)
	if n := c.SendUnsent(context.Background(), root, "off", now); n != 0 || len(*heard) != 0 {
		t.Errorf("sent %d old ones: %q", n, *heard)
	}
	for i := range unsentMax + 5 {
		keep("alert "+strconv.Itoa(i), now)
	}
	if n := c.SendUnsent(context.Background(), root, "off", now); n != unsentMax || !strings.Contains((*heard)[0], "alert 5 ") {
		t.Errorf("sent %d, first %q", n, (*heard)[0])
	}
	keep("refused", now)
	code = http.StatusForbidden
	c.SendUnsent(context.Background(), root, "off", now)
	if _, err := os.Stat(unsentPath(root)); err == nil {
		t.Error("a refused alert is tried for ever")
	}
}

// An alert that can carry money waits as its plain line, and the file is
// this account's alone.
func TestUnsentAlertsHoldNoMoney(t *testing.T) {
	root := t.TempDir()
	if err := KeepUnsent(root, "homelab", Message{Title: "2 payments due, $1,234.56", Body: "Rent $1,000", Kept: "A Finances reminder"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(unsentPath(root))
	if err != nil || strings.Contains(string(data), "$") || !strings.Contains(string(data), "A Finances reminder") {
		t.Fatalf("kept %s %v", data, err)
	}
	if fi, _ := os.Stat(unsentPath(root)); fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("mode %v", fi.Mode())
	}
}

// Notifications for paired devices wait and go the same way, each to the
// device it was for. One whose way there still doesn't answer keeps its own,
// in order, and holds no other device's up.
func TestUnpushedGoToTheirOwnDevice(t *testing.T) {
	root, now := t.TempDir(), time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	for i, k := range [][2]string{{"ipad", "first"}, {"phone", "hello"}, {"ipad", "second"}} {
		if err := KeepUnpushed(root, k[0], "watchtower", Message{Title: k[1]}, now.Add(time.Duration(i-10)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	noWay := notNow{io.ErrUnexpectedEOF}
	if !errors.Is(noWay, io.ErrUnexpectedEOF) {
		t.Error("why it didn't go is lost")
	}
	away := "ipad"
	var heard []string
	send := func(device, topic string, m Message) error {
		if device == away {
			return noWay
		}
		heard = append(heard, device+" "+topic+" "+m.Title)
		if !strings.Contains(m.Body, "the internet was out") {
			t.Errorf("late, and doesn't say why: %q", m.Body)
		}
		return nil
	}
	if n := SendUnpushed(root, "off", now, send, CanGoLater); n != 1 || !slices.Equal(heard, []string{"phone watchtower hello"}) {
		t.Fatalf("sent %d: %q", n, heard)
	}
	away = ""
	if n := SendUnpushed(root, "off", now, send, CanGoLater); n != 2 || !slices.Equal(heard[1:], []string{"ipad watchtower first", "ipad watchtower second"}) {
		t.Fatalf("sent %d: %q", n, heard)
	}
	if _, err := os.Stat(unpushedPath(root)); err == nil {
		t.Error("nothing left to send, still a file")
	}
}
