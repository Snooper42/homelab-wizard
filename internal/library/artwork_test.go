package library

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writePNG(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Covers are found beside the media, newest folders first, at most as many as asked; each is
// made a small JPEG, and the files themselves are left exactly as they were.
func TestArtworkFindsCoversAndLeavesThemAlone(t *testing.T) {
	music := t.TempDir()
	old := writePNG(t, filepath.Join(music, "Abba", "Gold (1992)", "cover.png"), 600, 600)
	writePNG(t, filepath.Join(music, "Radiohead", "OK Computer (1997)", "Folder.PNG"), 500, 500)
	writePNG(t, filepath.Join(music, ".hidden", "x", "cover.png"), 10, 10)
	_ = os.WriteFile(filepath.Join(music, "Radiohead", "OK Computer (1997)", "01 Airbag.flac"), []byte("audio"), 0o644)
	past := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(filepath.Join(music, "Abba"), past, past)
	got := findCovers(music, artNames, 3, 3, 80)
	if len(got) != 2 || !strings.HasSuffix(got[0], "Folder.PNG") || !strings.HasSuffix(got[1], "cover.png") {
		t.Fatalf("covers: %v", got)
	}
	if one := findCovers(music, artNames, 3, 1, 80); len(one) != 1 {
		t.Errorf("asked for one: %v", one)
	}
	u := thumbnail(got[1], 240)
	if !strings.HasPrefix(u, "data:image/jpeg;base64,") {
		t.Fatalf("thumbnail: %.40s", u)
	}
	if after, _ := os.ReadFile(filepath.Join(music, "Abba", "Gold (1992)", "cover.png")); !bytes.Equal(after, old) {
		t.Error("the cover file changed")
	}
	if thumbnail(filepath.Join(music, "Radiohead", "OK Computer (1997)", "01 Airbag.flac"), 240) != "" {
		t.Error("a song made a thumbnail")
	}
	if findCovers(filepath.Join(music, "nope"), artNames, 3, 3, 80) != nil {
		t.Error("a missing folder had covers")
	}
}

// Artwork reads the library's folder from .env, keeps what it found for a while, and has none
// for Games or a kind it doesn't know.
func TestArtworkByKind(t *testing.T) {
	root, media := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("MEDIA_ROOT="+media+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writePNG(t, filepath.Join(media, "movies", "Heat (1995)", "poster.png"), 300, 450)
	if got := Artwork(root, "movies"); len(got) != 1 {
		t.Fatalf("movies: %d", len(got))
	}
	writePNG(t, filepath.Join(media, "movies", "Alien (1979)", "poster.png"), 300, 450)
	if got := Artwork(root, "movies"); len(got) != 1 {
		t.Errorf("kept for a while: %d", len(got))
	}
	if len(Artwork(root, "games")) != 0 || len(Artwork(root, "../etc")) != 0 {
		t.Error("art for games with no RomM, or an unknown kind")
	}
	// Games: RomM's own box art beside the homelab, never anything in the ROMs' folder.
	writePNG(t, filepath.Join(media, "games", "roms", "snes", "cover.png"), 100, 100)
	writePNG(t, filepath.Join(root, "appdata", "romm", "resources", "roms", "19", "1201", "cover", "big.png"), 264, 352)
	artCache.Lock()
	delete(artCache.at, filepath.Join(root, "appdata", "romm", "resources", "roms"))
	artCache.Unlock()
	if got := Artwork(root, "games"); len(got) != 1 {
		t.Errorf("games: %d covers", len(got))
	}
}
