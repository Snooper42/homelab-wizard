package dropin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Each kind of file is offered to the app that keeps it first.
func TestWhereAFileGoes(t *testing.T) {
	for name, want := range map[string][]string{
		"Lease.pdf":             {Paperless, Library}, // a paper, or a book
		"IMG_2041.HEIC":         {Immich, Paperless},
		"receipt.jpg":           {Immich, Paperless},
		"IMG_2042.MOV":          {Immich, Library},
		"20260704_201530.mp4":   {Immich, Library},
		"Heat (1995).mp4":       {Library, Immich},
		"Severance S01E02.mkv":  {Library},
		"01 Dreams.flac":        {Library},
		"Dune.epub":             {Library},
		"notes.docx":            nil,      // Paperless reads it only with two more apps
		"Re Invoice.eml":        nil,      // and so with an email
		"IMG_2043.heif":         {Immich}, // which Paperless passes over
		"setup.exe":             nil,
		".hidden.pdf":           nil,
		"Movie night plans.txt": {Paperless},
	} {
		p := put(t, filepath.Join(t.TempDir(), name), "x")
		info, _ := os.Stat(p)
		if to, n, size := Places(p, info); !slices.Equal(to, want) || n != 1 || size != 1 {
			t.Errorf("%s goes to %v (%d files, %d bytes), want %v", name, to, n, size, want)
		}
	}
}

// A folder goes where most of its files do, and a photo library, which a Mac
// shows as one file, isn't taken apart.
func TestWhereAFolderGoes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Lake trip")
	for _, f := range []string{"IMG_1.jpg", "IMG_2.jpg", "sub/IMG_3.mov", "Map.pdf", ".git/x.pdf"} {
		put(t, filepath.Join(dir, f), "1234")
	}
	info, _ := os.Stat(dir)
	to, n, size := Places(dir, info)
	if len(to) == 0 || to[0] != Immich || !slices.Contains(to, Paperless) || n != 4 || size != 16 {
		t.Fatalf("%v, %d files, %d bytes", to, n, size)
	}
	lib := filepath.Join(t.TempDir(), "Photos Library.photoslibrary")
	put(t, filepath.Join(lib, "originals/A.heic"), "x")
	info, _ = os.Stat(lib)
	if to, _, _ := Places(lib, info); to != nil {
		t.Fatalf("a photo library would go to %v", to)
	}
}

// Paperless gets a whole copy that it may read, under a name of its own; the
// file dropped stays as it was, and nothing is left half copied.
func TestADocumentIsCopied(t *testing.T) {
	home := t.TempDir()
	consume := filepath.Join(home, "consume")
	from := put(t, filepath.Join(t.TempDir(), "Lease.pdf"), "the lease")
	s := Sender{Consume: consume}
	if _, err := s.Send(context.Background(), from, Paperless); err == nil {
		t.Fatal("sent with no folder to take it")
	}
	put(t, filepath.Join(consume, "Lease.pdf"), "another, still waiting")
	sent, err := s.Send(context.Background(), from, Paperless)
	if err != nil || sent.Added != 1 {
		t.Fatalf("%+v %v", sent, err)
	}
	got, _ := os.ReadFile(filepath.Join(consume, "Lease 2.pdf"))
	first, _ := os.ReadFile(filepath.Join(consume, "Lease.pdf"))
	still, _ := os.ReadFile(from)
	info, err := os.Stat(filepath.Join(consume, "Lease 2.pdf"))
	if string(got) != "the lease" || string(first) != "another, still waiting" || string(still) != "the lease" || err != nil || info.Mode().Perm()&0o044 != 0o044 {
		t.Fatalf("got %q, the first %q, the original %q, %v %v", got, first, still, info, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Send(ctx, from, Paperless); err == nil {
		t.Fatal("sent after Stop")
	}
	if left, _ := filepath.Glob(filepath.Join(home, ".dropin-*")); len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
	if _, err := s.Send(context.Background(), filepath.Join(home, "gone.pdf"), Paperless); !errors.Is(err, errGone) {
		t.Fatalf("a file that went: %v", err)
	}
	if _, err := s.Send(context.Background(), from, "jellyfin"); err == nil {
		t.Fatal("sent to an app that takes nothing")
	}
}

// A folder of photos goes one by one: what Immich has is said, what it
// doesn't keep is left out, and it is told when each was taken.
func TestPhotosAreUploaded(t *testing.T) {
	const key = "k3yk3yk3yk3yk3yk3yk3yk3yk3yk3yk3yk3y"
	taken := map[string]string{}
	refuse := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Header.Get("X-Api-Key") != key:
			w.WriteHeader(http.StatusUnauthorized)
		case refuse != 0:
			w.WriteHeader(refuse)
			_, _ = io.WriteString(w, `{"message":["Quota has been exceeded!"]}`)
		case r.URL.Path == "/api/assets" && r.Method == http.MethodPost:
			f, h, err := r.FormFile("assetData")
			if err != nil {
				t.Error(err)
				return
			}
			b, _ := io.ReadAll(f)
			if _, err := time.Parse(immichTime, r.FormValue("fileCreatedAt")); err != nil || r.FormValue("fileModifiedAt") == "" || r.FormValue("deviceAssetId") == "" {
				t.Errorf("%s: %v", h.Filename, r.MultipartForm.Value)
			}
			status := "created"
			for _, had := range taken {
				if had == string(b) {
					status = "duplicate"
				}
			}
			taken[h.Filename] = string(b)
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "1", "status": status})
		default:
			t.Errorf("asked for %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	dir := filepath.Join(t.TempDir(), "Lake")
	put(t, filepath.Join(dir, "a.jpg"), "one")
	put(t, filepath.Join(dir, "b.jpg"), "one")
	put(t, filepath.Join(dir, "sub/c.heic"), "two")
	put(t, filepath.Join(dir, "list.txt"), "no photo")
	steps := []int{}
	s := Sender{ImmichURL: srv.URL + "/", ImmichKey: key, Step: func(n int) { steps = append(steps, n) }}
	sent, err := s.Send(context.Background(), dir, Immich)
	if err != nil || sent != (Sent{Added: 2, Had: 1, Skipped: 1}) || taken["c.heic"] != "two" || !slices.Equal(steps, []int{1, 2, 3}) {
		t.Fatalf("%+v %v %v %v", sent, err, taken, steps)
	}
	refuse = http.StatusBadRequest
	if _, err := s.Send(context.Background(), filepath.Join(dir, "a.jpg"), Immich); err == nil || !strings.Contains(err.Error(), "Quota") {
		t.Fatalf("Immich's own words: %v", err)
	}
	s.ImmichKey = "taken back"
	if _, err := s.Send(context.Background(), filepath.Join(dir, "a.jpg"), Immich); !errors.Is(err, ErrKey) {
		t.Fatalf("a key Immich took back: %v", err)
	}
	srv.Close()
	if _, err := s.Send(context.Background(), filepath.Join(dir, "a.jpg"), Immich); err == nil || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("Immich stopped: %v", err)
	}
}

// A pasted key is kept only once Immich says it may add photos, and is never
// in what is said about it.
func TestImmichsKeyIsTriedFirst(t *testing.T) {
	const good, reads = "GOODgoodGOODgoodGOODgoodGOODgood1234", "READreadREADreadREADreadREADread1234"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/api-keys/me" {
			t.Errorf("asked for %s", r.URL.Path)
		}
		switch r.Header.Get("X-Api-Key") {
		case good:
			_, _ = io.WriteString(w, `{"permissions":["all"]}`)
		case reads:
			_, _ = io.WriteString(w, `{"permissions":["asset.read"]}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	s := Sender{ImmichURL: srv.URL}
	if key, err := s.CheckKey(context.Background(), "  "+good+"\n"); err != nil || key != good {
		t.Fatalf("%q %v", key, err)
	}
	for _, bad := range []string{reads, "unknownunknownunknownunknownunknown", "hello", "two words that are long enough to be a key", ""} {
		_, err := s.CheckKey(context.Background(), bad)
		if err == nil {
			t.Fatalf("%q taken", bad)
		}
		if bad != "" && strings.Contains(err.Error(), bad) {
			t.Fatalf("the key is in %q", err)
		}
	}
}
