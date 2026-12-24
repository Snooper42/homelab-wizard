package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
)

// A paper picked on a phone, through homelab serve as the page sends it: where it can go, its parts, and a copy whole in
// Paperless's folder, with nothing of it left behind. A phone that only looks, one on plain Wi-Fi and a member's can't.
func TestAddAPaperFromAPhone(t *testing.T) {
	t.Setenv(asCLI, "1")
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_paperless-paperless-1", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", Running: true, Project: "homelab_paperless", Service: "paperless"}})
	s, store := auditServer(t)
	root := filepath.Dir(filepath.Dir(store.Path))
	consume := filepath.Join(root, "appdata", "paperless", "consume")
	if err := os.MkdirAll(consume, 0o755); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	owner, _ := paired(t, store, "Owner", true, "")
	call := func(name string, args ...any) (json.RawMessage, string) {
		t.Helper()
		body, _ := json.Marshal(args)
		_, _, out := ask(h, onTailnet, owner, http.MethodPost, "/api/call/"+name, string(body))
		var a struct {
			Result json.RawMessage `json:"result"`
			Error  string          `json:"error"`
		}
		if err := json.Unmarshal([]byte(out), &a); err != nil {
			t.Fatalf("%s: %s", name, out)
		}
		return a.Result, a.Error
	}

	places, bad := call("AddPlaces", []string{"Lease.pdf", "IMG_1.mov", "Heat (1995).mkv"})
	if want := `{"files":[{"to":["paperless"],"wants":""},{"to":[],"wants":"Immich"},{"to":[],"wants":"Library"}],"needsKey":false}`; string(places) != want {
		t.Fatalf("%s %s, want %s", places, bad, want)
	}

	paper := strings.Repeat("a lease, page by page. ", 200_000) // 4.6 MB: two parts
	id := ""
	const size = 2_621_440
	for at := 0; at < len(paper); at += size {
		piece := paper[at:min(at+size, len(paper))]
		got, bad := call("AddPart", map[string]any{"id": id, "name": "Lease.pdf", "size": len(paper), "at": at, "data": base64.StdEncoding.EncodeToString([]byte(piece)), "modified": 1_780_000_000_000})
		if bad != "" || json.Unmarshal(got, &id) != nil || id == "" {
			t.Fatalf("at %d: %s %s", at, got, bad)
		}
	}
	for _, to := range []string{"immich-server", "library", "jellyfin", ""} {
		if _, bad := call("AddSend", id, to); bad == "" {
			t.Errorf("it went to %q", to)
		}
	}
	if _, bad := call("AddSend", "../../.env", "paperless"); bad == "" {
		t.Error("a file it wasn't sent was added")
	}
	if got, bad := call("AddSend", id, "paperless"); bad != "" || !strings.Contains(string(got), `"added":1`) {
		t.Fatalf("%s %s", got, bad)
	}
	if b, err := os.ReadFile(filepath.Join(consume, "Lease.pdf")); err != nil || string(b) != paper {
		t.Fatalf("Paperless has %d bytes of %d: %v", len(b), len(paper), err)
	}
	if left, _ := os.ReadDir(filepath.Join(root, "data", "uploads")); len(left) != 0 {
		t.Errorf("%d left behind", len(left))
	}
	said, err := history.List(root, history.Filter{})
	if err != nil || len(said) != 1 || said[0].App != "paperless" || !strings.HasPrefix(said[0].Text, "A file added to Paperless-ngx from ") || strings.Contains(said[0].Text, "Lease") {
		t.Errorf("Activity says %+v %v", said, err)
	}

	looks, _ := paired(t, store, "Guest", false, "")
	mayas, phone := paired(t, store, "Maya's", true, "")
	if _, err := store.SetPerson(phone.ID, "maya", "Maya"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AddPlaces", "AddPart", "AddSend", "AddOff", "AddKey"} {
		for who, from := range map[string][2]string{"a phone that only looks": {looks, onTailnet}, "a member's": {mayas, onTailnet}, "plain Wi-Fi": {owner, onWiFi}} {
			if code, _, out := ask(h, from[1], from[0], http.MethodPost, "/api/call/"+name, fmt.Sprintf(`["%s"]`, id)); code != http.StatusForbidden {
				t.Errorf("%s from %s: %d %s", name, who, code, out)
			}
		}
	}
}
