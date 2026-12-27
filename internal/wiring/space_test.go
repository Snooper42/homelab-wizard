package wiring

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// spaceHomelab is bestHomelab with nothing missing and three episodes of
// season 2 on the drive, and Sonarr's media settings.
func spaceHomelab(t *testing.T) (h *bestHomelab, bin *string, look *DiskLook) {
	t.Helper()
	h = newBestHomelab(t)
	h.films, h.episodes = `[]`, `{}`
	h.shows = `[{"id":3,"title":"Show","path":"/tv/Show","statistics":{"sizeOnDisk":3000000000}},{"id":4,"title":"Links","path":"/tv/Links","statistics":{"sizeOnDisk":900}}]`
	h.known = `[{"id":21,"episodeFileId":1,"seasonNumber":2},{"id":22,"episodeFileId":2,"seasonNumber":2},{"id":23,"episodeFileId":3,"seasonNumber":2}]`
	h.files = `[` + driveFile(1, "a.mkv", "WEBDL-1080p", 1080) + `,` + driveFile(2, "b.mkv", "Bluray-1080p", 1080) + `,` + driveFile(3, "Café.mkv", "HDTV-720p", 720) + `]`
	at := "/downloads/recycle"
	bin = &at
	inner := h.w.Apps["sonarr"]
	rest := passOn(inner.URL)
	set := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v3/config/mediamanagement") {
			rest.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodPut {
			var c map[string]any
			_ = json.NewDecoder(r.Body).Decode(&c)
			*bin = c["recycleBin"].(string)
			h.told = append(h.told, "bin "+*bin)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "recycleBin": *bin, "recycleBinCleanupDays": 7})
	}))
	t.Cleanup(set.Close)
	inner.URL = set.URL
	h.w.Apps["sonarr"] = inner
	// The drive spells é in two letters.
	look = &DiskLook{Files: ParseDisk([]byte("f 1 /tv/Show/a.mkv\nf 1 /tv/Show/b.mkv\nf 1 /tv/Show/Cafe\u0301.mkv\n")).Files, Bin: 5}
	h.w.Disk = func(context.Context, string) (DiskLook, error) { return *look, nil }
	return h, bin, look
}

func passOn(to string) http.Handler {
	u, _ := url.Parse(to)
	return httputil.NewSingleHostReverseProxy(u)
}

func driveFile(id int, name, quality string, res int) string {
	q, _ := json.Marshal(map[string]any{"id": id, "path": "/tv/Show/" + name, "size": 1000000000, "quality": map[string]any{"quality": map[string]any{"name": quality, "resolution": res}}})
	return string(q)
}

func freeing(t *testing.T, h *bestHomelab, now time.Time) *Best {
	t.Helper()
	b := on()
	if err := h.w.ReadDrive(context.Background(), b, 2160, now); err != nil {
		t.Fatal(err)
	}
	b.space(spaceAsk{Shows: []int{3}}, now)
	return b
}

// What could be links is read once an hour: a show of links alone isn't in
// it, nor a file that would free nothing or whose quality can't be told, nor
// any while the drive is away.
func TestReadDrive(t *testing.T) {
	h, _, look := spaceHomelab(t)
	b, now := on(), time.Now()
	read := func(at time.Time) []SpaceShow {
		t.Helper()
		if err := h.w.ReadDrive(context.Background(), b, 2160, at); err != nil {
			t.Fatal(err)
		}
		return b.Drive
	}
	if got := read(now); !slices.Equal(got, []SpaceShow{{3, "Show", 3, 3000000000}}) || b.Bin.Size != 5 || b.Bin.Days != 7 {
		t.Fatalf("%+v %+v", got, b.Bin)
	}
	look.Files["/tv/show/a.mkv"] = 2 // in downloads too
	if got := read(now.Add(time.Minute)); got[0].Episodes != 3 {
		t.Error("read again within the hour")
	}
	h.files = strings.Replace(h.files, `"HDTV-720p"`, `"Unknown"`, 1)
	h.files = strings.Replace(h.files, `"resolution":720`, `"resolution":0`, 1)
	if got := read(now.Add(2 * time.Hour)); got[0].Episodes != 1 || got[0].Size != 1000000000 {
		t.Errorf("counted what frees nothing: %+v", got)
	}
	look.Files = nil // the drive is away, and Sonarr still lists it all
	if got := read(now.Add(4 * time.Hour)); len(got) != 0 {
		t.Errorf("offered with the drive away: %+v", got)
	}
}

// Nothing on the drive is looked for until it's asked, and then each season
// gets the best that is at least as good; what has none stays.
func TestSpaceFreesWhatWasAsked(t *testing.T) {
	h, _, _ := spaceHomelab(t)
	now := time.Now()
	if r, err := h.round(t, on(), now, "3"); err != nil || r.Bettered != 0 || len(h.told) != 0 {
		t.Fatalf("unasked: %+v %q, %v", r, h.told, err)
	}
	b := freeing(t, h, now)
	r, err := h.round(t, b, now, "3")
	if err != nil || len(r.Sent) != 1 {
		t.Fatalf("%+v %q, %v", r, h.told, err)
	}
	// The release is WEBDL-1080p: as good as a, less than b's Blu-ray, better than c's 720p.
	s := b.Swaps[r.Sent[0].Hash]
	if !s.Drive || !slices.Equal(s.IDs, []int{21, 23}) {
		t.Fatalf("sent for %+v", s)
	}
	// While they are on their way nothing more is sent.
	if r, _ := h.round(t, b, now.Add(10*time.Minute), "3"); len(r.Sent) != 0 || !b.Space.Running() {
		t.Fatalf("%+v %+v", r, b.Space)
	}
	h.files = `[` + driveFile(1, "a.strm", "WEBDL-1080p", 1080) + `,` + driveFile(2, "b.mkv", "Bluray-1080p", 1080) + `,` + driveFile(3, "c.strm", "WEBDL-1080p", 1080) + `]`
	if _, err := h.round(t, b, now.Add(20*time.Minute), "3"); err != nil || b.Space.Running() {
		t.Fatalf("not over: %+v, %v", b.Space, err)
	}
	st := b.SpaceStatus(now)
	if st.Swapped != 2 || st.Stay != 1 || st.Freed != 2000000000 || st.Episodes != 3 {
		t.Errorf("%+v", st)
	}
	// The one with no copy isn't offered again at once.
	if err := h.w.ReadDrive(context.Background(), b, 2160, now.Add(21*time.Minute)); err != nil || len(b.Drive) != 1 || len(b.SpaceStatus(now).Shows) != 0 {
		t.Errorf("%+v %+v, %v", b.Drive, b.SpaceStatus(now), err)
	}
	if len(b.SpaceStatus(now.Add(spaceKept)).Shows) != 1 {
		t.Error("never offered again")
	}
}

// A release that filled nothing is set aside for another, three times at
// most; then the episode stays, and it's over.
func TestSpaceGivesUp(t *testing.T) {
	h, _, _ := spaceHomelab(t)
	now := time.Now()
	h.files = `[` + driveFile(1, "a.mkv", "WEBDL-1080p", 1080) + `]`
	h.known = `[{"id":21,"episodeFileId":1,"seasonNumber":2}]`
	h.tv = "[" + bestRelease("3", "WEBDL-1080p", 1080, `"mappedEpisodeInfo":[{"id":21}]`) + "," + bestRelease("4", "Bluray-1080p", 1080, `"mappedEpisodeInfo":[{"id":21}]`) + "]"
	b := freeing(t, h, now)
	var sent []string
	for i := range 6 {
		r, err := h.round(t, b, now.Add(time.Duration(i)*(arriveIn+time.Minute)), "3", "4")
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range r.Sent {
			sent = append(sent, l.Hash[:1])
		}
	}
	if !slices.Equal(sent, []string{"4", "3"}) || b.Space.Running() || b.SpaceStatus(now).Stay != 1 {
		t.Errorf("sent %q, %+v", sent, b.Space)
	}
}

// With no recycle bin one is made and set first; when it can't be, nothing
// is swapped, and it says so.
func TestSpaceNeedsARecycleBin(t *testing.T) {
	h, bin, _ := spaceHomelab(t)
	now := time.Now()
	b := freeing(t, h, now)
	*bin = ""
	if r, err := h.round(t, b, now, "3"); err != nil || len(r.Sent) != 0 || b.SpaceStatus(now).Why != noBinReason {
		t.Fatalf("%+v %+v, %v", r, b.Space, err)
	}
	h.w.MakeFolder = func(context.Context, string) error { return errors.New("no") }
	if r, _ := h.round(t, b, now, "3"); len(r.Sent) != 0 || *bin != "" {
		t.Fatalf("%+v, bin %q", r, *bin)
	}
	made := ""
	h.w.MakeFolder = func(_ context.Context, dir string) error { made = dir; return nil }
	if r, err := h.round(t, b, now, "3"); err != nil || len(r.Sent) != 1 || made != spaceBin || *bin != spaceBin || b.Space.Why != "" {
		t.Fatalf("%+v, made %q, bin %q, %v", r, made, *bin, err)
	}
}

// Of what was sent for files on the drive, only what plays whole takes a
// file's place, and only while the file is there, alone and no better, and a
// recycle bin will keep it.
func TestFilesOverTheDrive(t *testing.T) {
	whole := map[string][]byte{"e2": aVideo(22, 100)}
	const local, web = `"quality":{"quality":{"name":"WEBDL-1080p","resolution":1080}}`, `{"quality":{"name":"WEBDL-1080p","resolution":1080}}`
	here := DiskLook{Files: map[string]int{"/tv/show/2.mkv": 1}}
	for name, c := range map[string]struct {
		file, sent string
		bin        string
		look       DiskLook
		video      map[string][]byte
		drive      bool
		want       int
	}{
		"as good":             {local, web, "/downloads/recycle", here, whole, true, 1},
		"not asked for":       {local, web, "/downloads/recycle", here, whole, false, 0},
		"no recycle bin":      {local, web, "", here, whole, true, 0},
		"drive away":          {local, web, "/downloads/recycle", DiskLook{}, whole, true, 0},
		"seeding":             {local, web, "/downloads/recycle", DiskLook{Files: map[string]int{"/tv/show/2.mkv": 2}}, whole, true, 0},
		"the file got better": {`"quality":{"quality":{"name":"Bluray-1080p","resolution":1080}}`, web, "/downloads/recycle", here, whole, true, 0},
		"a clip":              {local, web, "/downloads/recycle", here, map[string][]byte{"e2": aVideo(2, 100)}, true, 0},
		"length unknown":      {local, web, "/downloads/recycle", here, map[string][]byte{"e2": make([]byte, 100)}, true, 0},
		"doesn't open":        {local, web, "/downloads/recycle", here, nil, true, 0},
	} {
		w, asked, _ := seasonHomelab(t, "["+item("e2", `{"id":22}`)+"]", c.video)
		inner := w.Apps["sonarr"]
		rest := passOn(inner.URL)
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			switch strings.TrimPrefix(r.URL.Path, "/api/v3/") {
			case "config/mediamanagement":
				_ = json.NewEncoder(rw).Encode(map[string]any{"id": 1, "recycleBin": c.bin})
			case "episodefile":
				_, _ = rw.Write([]byte(`[{"id":2,"path":"/tv/Show/2.mkv",` + c.file + `}]`))
			default:
				rest.ServeHTTP(rw, r)
			}
		}))
		inner.URL = srv.URL
		w.Apps["sonarr"] = inner
		w.Disk = func(context.Context, string) (DiskLook, error) { return c.look, nil }
		w.Swaps = map[string]Swap{filmHash: {App: "sonarr", ID: 3, Season: 2, IDs: []int{22}, Drive: c.drive, At: time.Now(), Quality: json.RawMessage(c.sent)}}
		f := LoadFiled("nowhere")
		if _, err := w.FileLinks(context.Background(), &f, time.Now()); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(*asked) != c.want {
			t.Errorf("%s: Sonarr was told %v", name, *asked)
		}
		srv.Close()
	}
}

// What the app asks waits for the next round, and shows at once.
func TestSpaceAsks(t *testing.T) {
	at, now := filepath.Join(t.TempDir(), "data", "links-best.json"), time.Now()
	b := on()
	if b.SpaceStatus(now) != nil {
		t.Error("said something before the drive was read")
	}
	b.Drive, b.DriveAt, b.Bin = []SpaceShow{{3, "Show", 2, 90}, {5, "Other", 1, 10}}, now, &SpaceBin{Path: "/downloads/recycle", Size: 7}
	b.Swaps["x"] = Swap{Drive: true, IDs: []int{21}, At: now}
	if err := SaveBest(at, *b); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]int{nil, {9}, {3, 9}} {
		if AskSpace(at, bad) == nil {
			t.Errorf("took %v", bad)
		}
	}
	if err := AskSpace(at, []int{3}); err != nil {
		t.Fatal(err)
	}
	seen := LoadBest(at)
	seen.SeeSpace(at, now)
	if st := seen.SpaceStatus(now); !st.Running || st.Episodes != 2 || st.Size != 100 {
		t.Errorf("%+v", st)
	}
	if AskSpace(at, []int{5}) == nil {
		t.Error("asked twice at once")
	}
	if !b.TakeSpace(at, now) || b.TakeSpace(at, now) || len(b.Space.Shows) != 1 || b.Space.Shows[0].ID != 3 {
		t.Fatalf("%+v", b.Space)
	}
	b.On = false
	if b.SpaceStatus(now).Why != offReason {
		t.Error("didn't say why it stands still")
	}
	// Stopped: what's on its way takes no file's place.
	if err := StopSpace(at); err != nil || !b.TakeSpace(at, now) || b.Space.Running() || !b.Space.Stopped || b.Swaps["x"].IDs != nil {
		t.Errorf("%+v %+v, %v", b.Space, b.Swaps, err)
	}
	if err := SpaceEmptied(at); err != nil || !b.TakeSpace(at, now) || b.Bin.Size != 0 || !b.DriveAt.IsZero() {
		t.Errorf("%+v, %v", b.Bin, err)
	}
}

// A drive that drops out midway can be an empty folder: it waits, and says
// why, not that everything left is a link now.
func TestSpaceWaitsForTheDrive(t *testing.T) {
	h, _, look := spaceHomelab(t)
	now := time.Now()
	b, there := freeing(t, h, now), look.Files
	look.Files = map[string]int{}
	if r, err := h.round(t, b, now, "3"); err != nil || len(r.Sent) != 0 || !b.Space.Running() || b.SpaceStatus(now).Why != noDriveReason || b.SpaceStatus(now).Swapped != 0 {
		t.Fatalf("%+v, %v", b.SpaceStatus(now), err)
	}
	look.Files = there
	reads := h.w.Disk
	h.w.Disk = func(context.Context, string) (DiskLook, error) { return DiskLook{}, errors.New("Bad file descriptor") }
	b.Space.Why = ""
	if r, err := h.round(t, b, now, "3"); err != nil || len(r.Sent) != 0 || !b.Space.Running() || b.Space.Why != noDriveReason {
		t.Fatalf("a stale drive: %+v, %v", b.Space, err)
	}
	h.w.Disk = reads
	if r, err := h.round(t, b, now.Add(time.Minute), "3"); err != nil || len(r.Sent) != 1 || b.Space.Why != "" {
		t.Fatalf("%+v %+v, %v", r, b.Space, err)
	}
}

// Empty deletes everything in the bin, so whose it is comes first: Radarr's
// films in the same folder, in one inside the other, or by another name for
// it, and an app that can't be asked.
func TestWhoseBin(t *testing.T) {
	const own = "/downloads/recycle"
	for name, c := range map[string]struct {
		radarr          string // its bin; "-" doesn't answer, "off" isn't running, "none" isn't here
		shared, unasked string
	}{
		"its own":        {"/downloads/recycle-films", "", ""},
		"none set":       {"", "", ""},
		"no Radarr":      {"none", "", ""},
		"same":           {own, "Radarr", ""},
		"same, a slash":  {"/downloads/Recycle/", "Radarr", ""},
		"inside it":      {own + "/films", "Radarr", ""},
		"around it":      {"/downloads", "Radarr", ""},
		"another name":   {"/data/recycle", "Radarr", ""}, // its container has downloads at /data
		"no answer":      {"-", "", "Radarr"},
		"not running":    {"off", "", "Radarr"},
		"another folder": {"/data/other", "", ""},
	} {
		h, bin, _ := spaceHomelab(t)
		*bin = own
		inner := h.w.Apps["radarr"]
		rest := passOn(inner.URL)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case !strings.HasSuffix(r.URL.Path, "/config/mediamanagement"):
				rest.ServeHTTP(w, r)
			case c.radarr == "-":
				http.Error(w, "{}", http.StatusInternalServerError)
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{"id": 1, "recycleBin": c.radarr})
			}
		}))
		inner.URL = srv.URL
		h.w.Apps["radarr"] = inner
		if c.radarr == "off" || c.radarr == "none" {
			delete(h.w.Apps, "radarr")
		}
		h.w.Place = func(_ context.Context, id, p string) (string, bool) {
			if id == "radarr" {
				p = strings.Replace(p, "/data", "/downloads", 1)
			}
			return strings.Replace(p, "/downloads", "/Volumes/Media/downloads", 1), id == "sonarr" || id == "radarr" && c.radarr != "none"
		}
		got, err := h.w.RecycleBin(context.Background())
		if err != nil || got.Shared != c.shared || got.Unasked != c.unasked {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		// Swapping gives Sonarr one of its own, only when it's known to be shared.
		h.w.MakeFolder = func(context.Context, string) error { return nil }
		if _, err := h.round(t, freeing(t, h, time.Now()), time.Now(), "3"); err != nil || (*bin == spaceBin) != (c.shared != "") {
			t.Errorf("%s: Sonarr's bin is %s, %v", name, *bin, err)
		}
		srv.Close()
	}
}

func TestOwnBin(t *testing.T) {
	for p, want := range map[string]bool{"/downloads/recycle": true, "/downloads/tv/.Recycle Bin": true, "/downloads/.trash": true,
		"": false, "/": false, "/tv": false, "/downloads": false, "/downloads/": false, "/downloads/complete": false, "/downloads/recycle/../complete": false, "/tv/recycle": false, "/downloads/recycle/": false} {
		if OwnBin(p) != want {
			t.Errorf("%q: %v", p, !want)
		}
	}
}
