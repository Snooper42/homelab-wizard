package mediacmd

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestAlbumsAllowed(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		why           string
		asked, coming int
		free, keep    uint64
		want          int
	}{
		{"plenty of room", 0, 0, 900 * gb, 50 * gb, 10},
		{"some asked for already today", 7, 0, 900 * gb, 50 * gb, 3},
		{"some still downloading", 0, 4, 900 * gb, 50 * gb, 6},
		{"all of today's asked for", 10, 0, 900 * gb, 50 * gb, 0},
		{"more on the way than a day's", 0, 40, 900 * gb, 50 * gb, 0},
		{"room for three", 0, 0, 53 * gb, 50 * gb, 3},
		{"room for three, two of it spoken for", 0, 2, 53 * gb, 50 * gb, 1},
		{"at the minimum", 0, 0, 50 * gb, 50 * gb, 0},
		{"under the minimum", 0, 0, 36 * gb, 50 * gb, 0},
		{"no minimum set, a full drive", 0, 0, 0, 0, 0},
	} {
		if got := albumsAllowed(albumsADay, c.asked, c.coming, c.free, c.keep); got != c.want {
			t.Errorf("%s: %d, want %d", c.why, got, c.want)
		}
	}
}

// lidarrHome is a homelab with Lidarr up, 25 albums missing (1 the oldest), and what it was asked.
type lidarrHome struct {
	h       *Cmd
	id      string // lidarr, or chaptarrng
	now     time.Time
	free    uint64
	away    bool
	unread  bool // its history can't be read
	queue   []map[string]any
	missing []map[string]any
	history map[string][]map[string]any // by the kind of event
	names   []string                    // each command it was sent
	newest  float64                     // how often it takes its search sites' newest, in minutes
	albums  [][]int                     // the albums of each search
}

func newLidarrHome(t *testing.T) *lidarrHome { return newFewHome(t, "lidarr", "LIDARR_PORT") }

func newFewHome(t *testing.T, id, portKey string) *lidarrHome {
	t.Helper()
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	l := &lidarrHome{h: h, id: id, now: time.Date(2026, 12, 30, 1, 0, 0, 0, time.Local), free: 900 << 30}
	for id := 1; id <= 25; id++ {
		l.missing = append(l.missing, map[string]any{"id": id, "monitored": true, "releaseDate": time.Date(2000+id, 1, 1, 0, 0, 0, 0, time.UTC)})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := func(records []map[string]any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"totalRecords": len(records), "records": records})
		}
		switch {
		case r.Header.Get("X-Api-Key") != "lidarr-key":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api/v1/queue":
			page(l.queue)
		case r.URL.Path == "/api/v1/wanted/missing":
			page(l.missing)
		case r.URL.Path == "/api/v1/history/since":
			since, err := time.Parse(time.RFC3339, r.URL.Query().Get("date"))
			if err != nil || l.unread {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			out := []map[string]any{}
			for _, e := range l.history[r.URL.Query().Get("eventType")] {
				if !e["date"].(time.Time).Before(since) {
					out = append(out, e)
				}
			}
			_ = json.NewEncoder(w).Encode(out)
		case r.URL.Path == "/api/v1/config/indexer":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "rssSyncInterval": l.newest, "retention": 7})
		case r.URL.Path == "/api/v1/config/indexer/1" && r.Method == http.MethodPut:
			var c struct {
				RssSyncInterval float64
				Retention       int
			}
			if json.NewDecoder(r.Body).Decode(&c); c.Retention == 7 {
				l.newest = c.RssSyncInterval
			}
		case r.URL.Path == "/api/v1/command":
			var b struct {
				Name     string
				AlbumIDs []int
				BookIDs  []int
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			l.names = append(l.names, b.Name)
			switch b.Name {
			case "AlbumSearch":
				l.albums = append(l.albums, b.AlbumIDs)
			case "BookSearch":
				l.albums = append(l.albums, b.BookIDs)
			}
		default:
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	_, port, _ := net.SplitHostPort(u.Host)
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\n" + portKey + "=" + port + "\nIMPORT_MIN_FREE_GB=50\n")
	_ = f.Close()
	wait, clock, disks := arrStartWait, TickNow, cli.CheckDisks
	arrStartWait, TickNow = 0, func() time.Time { return l.now }
	cli.CheckDisks = func(ls []diskspace.Location) []diskspace.Volume {
		if l.away {
			return nil
		}
		return []diskspace.Volume{{Names: []string{ls[0].Name}, Path: ls[0].Path, Free: l.free, Total: 1000 << 30}}
	}
	t.Cleanup(func() { arrStartWait, TickNow, cli.CheckDisks = wait, clock, disks })
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media_automation-" + id + "-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: id}})
	apps, _, err := h.arrRunning(t.Context())
	if err != nil || apps[id].ConfigDir == "" {
		t.Fatalf("no Lidarr: %v %+v", err, apps)
	}
	if err := os.MkdirAll(apps[id].ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apps[id].ConfigDir, "config.xml"), []byte("<Config><ApiKey>lidarr-key</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	return l
}

// wake is what one wake has it look for, which it goes on to find none of.
func (l *lidarrHome) wake(t *testing.T) []int {
	t.Helper()
	l.albums = nil
	l.h.arrSearch(t.Context(), []string{l.id})
	if slices.Contains(l.names, "MissingAlbumSearch") || slices.Contains(l.names, "MissingBookSearch") {
		t.Fatal("it was asked for everything missing at once")
	}
	return slices.Concat(l.albums...)
}

// Each wake asked Lidarr for every album it lacked, and a drive can fill in a night.
func TestLidarrIsAskedForAFewAlbumsADay(t *testing.T) {
	l := newLidarrHome(t)
	if got := l.wake(t); !slices.Equal(got, []int{25, 24, 23, 22, 21, 20, 19, 18, 17, 16}) {
		t.Errorf("the first night: %v", got)
	}
	l.now = l.now.Add(9 * time.Hour) // a request wakes them by day
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("a second wake that day asked for more: %v", got)
	}
	l.now = l.now.Add(15*time.Hour - 40*time.Second) // the next night's, a little earlier
	if got := l.wake(t); !slices.Equal(got, []int{15, 14, 13, 12, 11, 10, 9, 8, 7, 6}) {
		t.Errorf("the second night: %v", got)
	}
	l.now = l.now.Add(24 * time.Hour)
	if got := l.wake(t); !slices.Equal(got, []int{5, 4, 3, 2, 1, 25, 24, 23, 22, 21}) {
		t.Errorf("the third night asks for the rest, then those asked longest ago: %v", got)
	}
}

// One found leaves the missing list, and still counts for its day.
func TestAlbumsFoundCountForTheirDay(t *testing.T) {
	l := newLidarrHome(t)
	l.wake(t)
	l.missing = l.missing[:15]
	l.now = l.now.Add(time.Hour)
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("ten found, and more asked for the same day: %v", got)
	}
}

func TestAlbumsStillDownloadingCount(t *testing.T) {
	l := newLidarrHome(t)
	for id := 18; id <= 25; id++ {
		l.queue = append(l.queue, map[string]any{"albumId": id, "status": "downloading"})
	}
	// Downloaded, and waiting to be filed: no more to come, and not asked for again.
	l.queue = append(l.queue, map[string]any{"albumId": 17, "status": "completed"})
	if got := l.wake(t); !slices.Equal(got, []int{16, 15}) {
		t.Errorf("eight on the way: %v", got)
	}
}

func TestNoAlbumsWhereTheDriveHasNoRoom(t *testing.T) {
	l := newLidarrHome(t)
	l.free = 36 << 30
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("36 GB free, 50 to keep: %v", got)
	}
	l.free, l.away = 900<<30, true
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("the drive is away: %v", got)
	}
	l.away, l.free = false, 52<<30
	if got := l.wake(t); len(got) != 2 {
		t.Errorf("room for two: %v", got)
	}
}

// Library files an album, and Lidarr may go on thinking it missing: each night fetched it whole again.
func TestAnAlbumFetchedIsNotFetchedAgain(t *testing.T) {
	l := newLidarrHome(t)
	l.missing = l.missing[:4]
	day := 24 * time.Hour
	at := func(id int, ago time.Duration) map[string]any {
		return map[string]any{"albumId": id, "date": l.now.UTC().Add(-ago)}
	}
	l.history = map[string][]map[string]any{
		// 1 came; 2 failed; 3 failed, then came; 4 came long ago.
		"grabbed":        {at(1, 2*day), at(2, 2*day), at(3, 5*day), at(3, day), at(4, 40*day)},
		"downloadFailed": {at(2, day), at(3, 4*day)},
	}
	l.unread = true
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("what it fetched can't be read, and it was asked for %v", got)
	}
	l.unread = false
	if got := l.wake(t); !slices.Equal(got, []int{4, 2}) {
		t.Errorf("asked for %v, want 4 and 2", got)
	}
}

func TestRoomOnADriveThatIsAway(t *testing.T) {
	if free, ok := roomOn(t.TempDir()); !ok || free == 0 {
		t.Errorf("a folder that's there: %d, %v", free, ok)
	}
	if free, ok := roomOn("/Volumes/NoSuchDriveHere/downloads"); ok || free != 0 {
		t.Errorf("a drive that is away: %d, %v", free, ok)
	}
}

// Each wake had ChaptarrNG look for every book it lacked, the ones Library had filed among them: they came again.
func TestChaptarrNGIsAskedForAFewBooksADay(t *testing.T) {
	l := newFewHome(t, "chaptarrng", "CHAPTARRNG_PORT")
	day := 24 * time.Hour
	at := func(id int, ago time.Duration) map[string]any {
		return map[string]any{"bookId": id, "date": l.now.UTC().Add(-ago)}
	}
	l.queue = []map[string]any{{"bookId": 25, "status": "downloading"}, {"bookId": 24, "status": "completed"}}
	l.history = map[string][]map[string]any{
		"grabbed":        {at(23, 2*day), at(22, 2*day)}, // 23 came, and Library filed it; 22 failed
		"downloadFailed": {at(22, day)},
	}
	if got := l.wake(t); !slices.Equal(got, []int{22, 21, 20, 19, 18, 17, 16, 15, 14}) {
		t.Errorf("the first night: %v", got)
	}
	l.now = l.now.Add(time.Hour)
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("a second wake that day asked for more: %v", got)
	}
	if rec := media.LoadRecord(l.h.Root); len(rec.BooksAsked) != 9 || len(rec.AlbumsAsked) != 0 {
		t.Errorf("kept %d books and %d albums", len(rec.BooksAsked), len(rec.AlbumsAsked))
	}
	l.now, l.free = l.now.Add(day), 36<<30
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("no room, and asked for %v", got)
	}
	l.free, l.unread = 900<<30, true
	if got := l.wake(t); len(got) != 0 {
		t.Errorf("its history can't be read, and asked for %v", got)
	}
}

// Lidarr took what its search sites had new by itself, over 50 albums in a day: that is off, and what it fetches otherwise
// counts for the day.
func TestEveryAlbumOfTheDayCounts(t *testing.T) {
	l := newLidarrHome(t)
	l.newest = 15
	at := func(id int, ago time.Duration) map[string]any {
		return map[string]any{"albumId": id, "date": l.now.UTC().Add(-ago)}
	}
	// Six fetched by hand today, one of them still coming; one yesterday.
	l.history = map[string][]map[string]any{"grabbed": {at(25, time.Hour), at(24, time.Hour), at(101, 2*time.Hour), at(102, 3*time.Hour), at(103, 4*time.Hour), at(104, 5*time.Hour), at(105, 30*time.Hour)}}
	l.queue = []map[string]any{{"albumId": 25, "status": "downloading"}}
	if got := l.wake(t); !slices.Equal(got, []int{23, 22, 21, 20}) {
		t.Errorf("six fetched today: %v, want four more", got)
	}
	if l.newest != 0 {
		t.Errorf("it still takes the newest every %v minutes", l.newest)
	}
	if slices.Contains(l.names, "RssSync") {
		t.Error("it was asked for the newest")
	}
}

func TestAlbumsADaySetting(t *testing.T) {
	for set, want := range map[string]int{"": 10, "3": 3, "0": 0, "-1": 10, "many": 10, " 25 ": 25} {
		if got := albumsWanted(map[string]string{AlbumsKey: set}); got != want {
			t.Errorf("%q: %d, want %d", set, got, want)
		}
	}
	for set, want := range map[string]int{"3": 3, "0": 0, "14": 14} {
		l := newLidarrHome(t)
		l.newest = 15
		f, err := os.OpenFile(filepath.Join(l.h.Root, ".env"), os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.WriteString(AlbumsKey + "=" + set + "\n")
		_ = f.Close()
		if got := l.wake(t); len(got) != want || l.newest != 0 {
			t.Errorf("%s a day: %v, the newest every %v minutes", set, got, l.newest)
		}
	}
}

// Kept running, nothing wakes them: the day's albums are looked for all the same, an hour apart.
func TestAlbumsWhereTheAppsNeverRest(t *testing.T) {
	l := newLidarrHome(t)
	env := map[string]string{"TIDY_ARR_REST": "false"}
	l.h.restArr(t.Context(), env, l.now)
	if got := slices.Concat(l.albums...); len(got) != 10 {
		t.Fatalf("asked for %v", got)
	}
	l.albums, l.now = nil, l.now.Add(24*time.Hour)
	l.h.restArr(t.Context(), env, l.now)
	l.h.restArr(t.Context(), env, l.now.Add(time.Minute))
	if len(l.albums) != 1 {
		t.Errorf("the next day it was asked %d times", len(l.albums))
	}
}

// Held back while no download app answered: only the RSS sync, which is off, would take it up, so it is asked for again and
// takes no place from the others.
func TestAnAlbumHeldBackHasItsTurnAgain(t *testing.T) {
	for _, status := range []string{"downloadClientUnavailable", "Delay", "fallback"} {
		l := newLidarrHome(t)
		first := l.wake(t)
		if len(first) != 10 {
			t.Fatalf("asked for %v", first)
		}
		for _, id := range first {
			l.queue = append(l.queue, map[string]any{"albumId": id, "status": status})
		}
		l.now = l.now.Add(24 * time.Hour)
		second := l.wake(t)
		l.now = l.now.Add(24 * time.Hour)
		third := l.wake(t)
		if len(second) != 10 || len(third) != 10 {
			t.Fatalf("%s: then %v and %v", status, second, third)
		}
		if again := slices.Concat(second, third); !slices.ContainsFunc(first, func(id int) bool { return slices.Contains(again, id) }) {
			t.Errorf("%s: none held back was asked for again: %v, then %v", status, first, again)
		}
	}
}
