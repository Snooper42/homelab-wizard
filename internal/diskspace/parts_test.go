package diskspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/media"
)

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// Each disk's parts: kinds as people say them, a folder inside another taken out of it, a folder measured twice
// counted once, every app's folder as Apps, and a reading from before kinds were kept read by its names.
func TestPartsOfADisk(t *testing.T) {
	d := t.TempDir()
	movies, tv, dl, music, photos, lidarr := filepath.Join(d, "movies"), filepath.Join(d, "tv"), filepath.Join(d, "downloads"), filepath.Join(d, "downloads", "music"), filepath.Join(d, "photos"), filepath.Join(d, "appdata", "lidarr")
	mkdirs(t, movies, tv, music, photos, lidarr)
	rs := []Reading{
		{Day: "2026-12-19", Measures: []Measure{{Name: "Movies", Kind: "movies", Path: movies, Bytes: 999 * gb}}}, // older: not read
		{Day: "2026-12-20", Measures: []Measure{
			{Name: "Movies", Kind: "movies", Path: movies, Bytes: 100 * gb},
			{Name: "TV", Path: tv, Bytes: 40 * gb}, // before kinds were kept
			{Name: "Downloads", Kind: "downloads", Path: dl, Bytes: 50 * gb},
			{Name: "Music", Kind: "music", Path: music, Bytes: 20 * gb}, // inside the downloads folder
			{Name: "Photos", Kind: "photos", Path: photos, Bytes: 30 * gb},
			{Name: "Backups", Kind: "backups", Path: photos, Bytes: 30 * gb}, // the same folder again
			{Name: "Lidarr", Kind: "app", Path: lidarr, Bytes: 5 * gb},
			{Name: "Comics", Kind: "comics", Path: filepath.Join(d, "gone"), Bytes: 9 * gb}, // not there now
		}},
	}
	got := Parts(rs, Volume{Path: d})
	want := []Part{{"movies", "Movies", 100 * gb}, {"tv", "TV", 40 * gb}, {"music", "Music", 20 * gb}, {"photos", "Photos", 30 * gb}, {"downloads", "Downloads", 30 * gb}, {"apps", "Apps", 5 * gb}}
	if len(got) != len(want) {
		t.Fatalf("parts %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("part %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if Parts(nil, Volume{Path: d}) != nil {
		t.Error("parts with no reading")
	}
}

// A folder's size on disk: what its files take, a file that holds nothing yet (as a cloud folder's online-only file)
// next to nothing, and a drive's trash left out.
func TestAllocatedIsTheSpaceTaken(t *testing.T) {
	d := t.TempDir()
	mkdirs(t, filepath.Join(d, ".Trashes"))
	if err := os.WriteFile(filepath.Join(d, "photo.jpg"), make([]byte, 1<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, ".Trashes", "old.mov"), make([]byte, 4<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := Allocated(d)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1<<20 || n > 2<<20 {
		t.Errorf("Allocated = %d bytes, want the 1 MB photo's (not the trash's 4 MB)", n)
	}
	if _, err := Allocated(filepath.Join(d, "missing")); err == nil {
		t.Error("a folder not there measured")
	}
}

// What's measured beside the apps' folders: each library set up (Library's own measure while fresh, a new one when
// asked or stale), and the photos, downloads and backups folders, resolved as the settings read; none not set up.
func TestFoldersMeasured(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	mediaRoot := filepath.Join(home, "Media")
	mkdirs(t, filepath.Join(mediaRoot, "music"), filepath.Join(mediaRoot, "movies"), filepath.Join(root, "photos"), filepath.Join(home, "dl"))
	if err := os.WriteFile(filepath.Join(mediaRoot, "music", "song.flac"), make([]byte, 3000), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 3, 0, 0, 0, time.Local)
	sizes, _ := json.Marshal(map[string]media.LibrarySize{"music": {Bytes: 95 * gb, At: now.Add(-time.Hour)}, "movies": {Bytes: 7, At: now.Add(-30 * 24 * time.Hour)}})
	mkdirs(t, filepath.Dir(media.SizesPath(home)))
	if err := os.WriteFile(media.SizesPath(home), sizes, 0o644); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"MEDIA_ROOT": mediaRoot, "IMMICH_UPLOAD_LOCATION": "photos", "DOWNLOADS_ROOT": "~/dl", "BACKUP_DESTINATION": "/nowhere/backups"}
	byKind := func(ms []Measure) map[string]Measure {
		out := map[string]Measure{}
		for _, m := range ms {
			out[m.Kind] = m
		}
		return out
	}
	got := byKind(Folders(env, root, home, now, false))
	if got["music"].Bytes != 95*gb || got["music"].Name != "Music" {
		t.Errorf("music: %+v, want Library's fresh measure of 95 GB", got["music"])
	}
	if got["movies"].Bytes != 0 {
		t.Errorf("movies: %+v, want measured again (Library's is a month old; the folder is empty)", got["movies"])
	}
	if got["photos"].Path != filepath.Join(root, "photos") || got["downloads"].Path != filepath.Join(home, "dl") {
		t.Errorf("photos %q, downloads %q: not resolved under the homelab folder and home", got["photos"].Path, got["downloads"].Path)
	}
	for _, k := range []string{"backups", "tv", "books"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s measured, not set up", k)
		}
	}
	if fresh := byKind(Folders(env, root, home, now, true)); fresh["music"].Bytes != 3000 {
		t.Errorf("music asked fresh: %d bytes, want the folder measured now (3000)", fresh["music"].Bytes)
	}
}

// Measure now (the owner, Dec 20: "takes forever and doesn't seem to actually update"): a library Library measured
// minutes ago isn't walked again, an older one is, and each new measure is kept for Library's drive card and the next
// Measure now; the measures come back in their order, however the walks finish.
func TestFoldersFreshReusesAMinutesOldMeasureAndKeepsTheNew(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	mediaRoot := filepath.Join(home, "Media")
	for _, k := range []string{"music", "movies", "tv", "Books"} { // Calibre's folder is Books
		mkdirs(t, filepath.Join(mediaRoot, k))
		if err := os.WriteFile(filepath.Join(mediaRoot, k, "file"), make([]byte, 1000), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 20, 23, 0, 0, 0, time.Local)
	sizes, _ := json.Marshal(map[string]media.LibrarySize{
		"music": {Bytes: 95 * gb, At: now.Add(-5 * time.Minute)}, // minutes old: used as it is
		"tv":    {Bytes: 7, At: now.Add(-2 * time.Hour)},         // older: walked again
	})
	mkdirs(t, filepath.Dir(media.SizesPath(home)))
	if err := os.WriteFile(media.SizesPath(home), sizes, 0o644); err != nil {
		t.Fatal(err)
	}
	got := Folders(map[string]string{"MEDIA_ROOT": mediaRoot}, root, home, now, true)
	var kinds []string
	by := map[string]int64{}
	for _, m := range got {
		kinds = append(kinds, m.Kind)
		by[m.Kind] = m.Bytes
	}
	if want := []string{"music", "books", "movies", "tv"}; len(kinds) != 4 || kinds[0] != want[0] || kinds[1] != want[1] || kinds[2] != want[2] || kinds[3] != want[3] {
		t.Errorf("order %v, want %v", kinds, want)
	}
	if by["music"] != 95*gb {
		t.Errorf("music walked again though measured 5 minutes ago: %d", by["music"])
	}
	if by["tv"] != 1000 || by["movies"] != 1000 || by["books"] != 1000 {
		t.Errorf("tv %d, movies %d, books %d: want each walked now (1000)", by["tv"], by["movies"], by["books"])
	}
	kept := media.LoadSizes(home)
	if kept["tv"].Bytes != 1000 || !kept["tv"].At.Equal(now) || kept["movies"].Bytes != 1000 || kept["music"].Bytes != 95*gb {
		t.Errorf("not kept for Library: %+v", kept)
	}
}

// 84 GB sat in a drive's Trash, and nothing said so: each external drive's is measured once, with Library's own there.
func TestADrivesTrashIsMeasured(t *testing.T) {
	d := t.TempDir()
	hobbies := filepath.Join(d, "Hobbies")
	bin, own := filepath.Join(hobbies, ".Trashes", strconv.Itoa(os.Getuid())), media.TidyTrash(hobbies)
	music, movies := filepath.Join(hobbies, "music"), filepath.Join(hobbies, "movies")
	mkdirs(t, bin, own, music, movies, filepath.Join(d, "photos", ".Trashes", strconv.Itoa(os.Getuid())))
	driveOf := func(p string) string {
		if strings.HasPrefix(p, hobbies) {
			return hobbies
		}
		return ""
	}
	got := trashes([]string{music, movies, filepath.Join(d, "photos")}, driveOf)
	want := []Measure{{Name: "Trash on Hobbies", Kind: "trash", Path: bin}, {Name: "Library's trash on Hobbies", Kind: "trash", Path: own}}
	if !slices.Equal(got, want) {
		t.Fatalf("trashes %+v, want %+v", got, want)
	}
	got[0].Bytes, got[1].Bytes = 80*gb, 4*gb
	parts := Parts([]Reading{{Day: "2026-12-31", Measures: append(got, Measure{Name: "Music", Kind: "music", Path: music, Bytes: 135 * gb})}}, Volume{Path: d})
	if !slices.Equal(parts, []Part{{"music", "Music", 135 * gb}, {"trash", "Trash", 84 * gb}}) {
		t.Errorf("parts %+v", parts)
	}
}
