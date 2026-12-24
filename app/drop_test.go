package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/dropin"
)

// A file dropped waits by an ID with the apps here that keep its kind; Add
// sends a copy there, and nothing the page names itself can be sent.
func TestDropAnything(t *testing.T) {
	const key = "GOODgoodGOODgoodGOODgoodGOODgood1234"
	uploads := 0
	immich := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/api-keys/me" {
			_, _ = w.Write([]byte(`{"permissions":["all"]}`))
			return
		}
		_, _, err := r.FormFile("assetData")
		if err != nil {
			t.Error(err)
		}
		uploads++
		_, _ = w.Write([]byte(`{"id":"1","status":"created"}`))
	}))
	defer immich.Close()
	a, _ := testApp(t)
	t.Cleanup(func() { a.DropOff(""); a.TidyUnstage("") })
	copyCatalog(t, a.root)
	dir := t.TempDir()
	paper, photo, film, odd := filepath.Join(dir, "Lease.pdf"), filepath.Join(dir, "IMG_1.jpg"), filepath.Join(dir, "Heat (1995).mkv"), filepath.Join(dir, "setup.exe")
	for _, p := range []string{paper, photo, film, odd} {
		writeFile(t, p, 5)
	}

	// No app here for a paper (one in the Store isn't here): Library takes a PDF as a book; a photo has nowhere to go, and says what would keep it.
	a.shown = []api.AppStatus{{ID: "jellyfin", URL: "http://localhost:8096"}, {ID: dropin.Immich, State: "missing"}, {ID: dropin.Paperless, State: "missing"}}
	a.droppedAnywhere([]string{paper, photo, film, odd, paper, filepath.Join(dir, "gone.pdf")})
	box := a.DropBox()
	if len(box.Files) != 4 || !slices.Equal(box.Files[0].To, []string{dropin.Library}) || len(box.Files[1].To) != 0 || box.Files[1].Wants != "Immich" || box.Files[3].Wants != "" || box.NeedsKey {
		t.Fatalf("%+v", box)
	}
	a.shown = []api.AppStatus{{ID: dropin.Paperless, URL: "http://localhost:8010"}, {ID: dropin.Immich, URL: immich.URL}}
	box = a.DropBox()
	if !slices.Equal(box.Files[0].To, []string{dropin.Paperless, dropin.Library}) || !slices.Equal(box.Files[1].To, []string{dropin.Immich, dropin.Paperless}) || !box.NeedsKey || box.ImmichURL != immich.URL {
		t.Fatalf("%+v", box)
	}

	// The folder is the one its compose file gives Paperless.
	consume := filepath.Join(a.root, "appdata", "paperless", "consume")
	if err := os.MkdirAll(consume, 0o755); err != nil {
		t.Fatal(err)
	}
	if sent, err := a.DropSend(box.Files[0].ID, dropin.Paperless); err != nil || sent.Added != 1 {
		t.Fatalf("%+v %v", sent, err)
	}
	if _, err := os.Stat(filepath.Join(consume, "Lease.pdf")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paper); err != nil {
		t.Fatalf("the file dropped went: %v", err)
	}
	for id, to := range map[string]string{box.Files[0].ID: dropin.Paperless, paper: dropin.Paperless, box.Files[1].ID: dropin.Library, box.Files[2].ID: "jellyfin"} {
		if _, err := a.DropSend(id, to); err == nil {
			t.Errorf("%s went to %s", id, to)
		}
	}

	// Immich's key: one it doesn't know is not kept; its own is, in .env that only its owner reads.
	if _, err := a.DropKey("BADbadBADbadBADbadBADbadBADbadBADbad"); err == nil || a.DropBox().NeedsKey != true {
		t.Fatalf("a key Immich doesn't know was kept: %v", err)
	}
	if box, err := a.DropKey(" " + key + "\n"); err != nil || box.NeedsKey {
		t.Fatalf("%+v %v", box, err)
	}
	env, _ := os.ReadFile(filepath.Join(a.root, ".env"))
	info, err := os.Stat(filepath.Join(a.root, ".env"))
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) || !strings.Contains(string(env), "IMMICH_API_KEY="+key) {
		t.Fatalf("%v %v", info, err)
	}
	if sent, err := a.DropSend(box.Files[1].ID, dropin.Immich); err != nil || sent.Added != 1 || uploads != 1 {
		t.Fatalf("%+v %v, %d uploads", sent, err, uploads)
	}

	// Library's wait in Library's own list, which files them with Undo.
	if _, err := a.DropSend(box.Files[2].ID, dropin.Library); err != nil {
		t.Fatal(err)
	}
	if got := a.TidyStaged(); len(got) != 1 || got[0].Name != "Heat (1995).mkv" || got[0].Kind != "movies" {
		t.Fatalf("%+v", got)
	}
	if left := a.DropBox().Files; len(left) != 1 || left[0].Name != "setup.exe" {
		t.Fatalf("what still waits: %+v", left)
	}
	if left := a.DropOff("").Files; len(left) != 0 {
		t.Fatalf("closed, and it still waits: %+v", left)
	}
}

// On a mirror a drop is that computer's own files, which the homelab hasn't got.
func TestADropOnTheMirrorIsLeftAlone(t *testing.T) {
	a := &App{}
	t.Cleanup(func() { hostMirror.set(nil); dropGone("") })
	p := filepath.Join(t.TempDir(), "Lease.pdf")
	writeFile(t, p, 5)
	hostMirror.set(&mirrorConf{URL: "https://x", Token: "t", Host: "Mac mini", OS: "darwin"})
	a.droppedAnywhere([]string{p})
	if len(drops.items) != 0 {
		t.Fatalf("%+v", drops.items)
	}
}
