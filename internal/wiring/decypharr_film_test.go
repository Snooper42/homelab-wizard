package wiring

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/links"
)

const filmHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// aVideo is a Matroska file's first bytes, saying its length; 0 says none.
func aVideo(minutes float64, size int) []byte {
	b := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x80}
	if minutes > 0 {
		b = append(b, 0x15, 0x49, 0xa9, 0x66, 0x8b, 0x44, 0x89, 0x88)
		b = binary.BigEndian.AppendUint64(b, math.Float64bits(minutes*60000))
	}
	return append(b, make([]byte, size)...)
}

// filmHomelab is Radarr with one film of 124 minutes wanted, and Decypharr
// with its grab finished, holding the videos given by name.
func filmHomelab(t *testing.T, runtime int, videos map[string][]byte, names ...string) (*Wirer, *[]map[string]any) {
	t.Helper()
	const folder = "/downloads/strm/Red.Film.2002.1080p"
	var asked []map[string]any
	radarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := strings.TrimPrefix(r.URL.Path, "/api/v3/"); {
		case p == "history":
			w.Write([]byte(`{"records":[{"eventType":"grabbed","movieId":7}]}`))
		case p == "history/movie" && r.URL.Query().Get("movieId") == "7":
			records := []any{map[string]any{"eventType": "downloadFolderImported", "data": map[string]any{"droppedPath": folder + " (another)/Film.strm"}}}
			for _, b := range asked { // the last one asked for, with no download named
				file := b["files"].([]any)[0].(map[string]any)
				records = append(records, map[string]any{"eventType": "downloadFolderImported", "data": map[string]any{"droppedPath": file["path"]}})
			}
			json.NewEncoder(w).Encode(records)
		case p == "movie/7":
			json.NewEncoder(w).Encode(map[string]any{"id": 7, "runtime": runtime})
		case p == "manualimport" && r.URL.Query().Get("folder") == folder:
			items := []any{}
			for _, n := range names {
				items = append(items, map[string]any{"path": folder + "/" + n + ".strm", "quality": map[string]any{"quality": map[string]any{"name": "Bluray-1080p"}}, "languages": []any{map[string]any{"id": 1}}})
			}
			json.NewEncoder(w).Encode(items)
		case p == "command":
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			asked = append(asked, b)
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id":1}`))
		case p == "system/status":
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(radarr.Close)
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/torrents" {
			w.Write([]byte(`{"total":1,"torrents":[{"info_hash":"` + filmHash + `","category":"radarr","is_complete":true,"content_path":"/downloads/radarr/Red.Film.2002.1080p"}]}`))
			return
		}
		b, ok := videos[strings.TrimPrefix(r.URL.Path, "/stream/"+filmHash+"/")]
		if !ok || b == nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "v.mkv", time.Time{}, bytes.NewReader(b))
	}))
	t.Cleanup(dx.Close)
	return &Wirer{
		Apps: map[string]App{
			"radarr":    {ID: "radarr", Name: "Radarr", URL: radarr.URL, ConfigDir: configDir(t, "rkey")},
			"decypharr": {ID: "decypharr", Name: "Decypharr", URL: dx.URL},
		},
		Env: map[string]string{"DECYPHARR_API_TOKEN": "dtoken"}, Wait: time.Second,
		Links: func(_ context.Context, f string) (map[string]string, error) {
			at := map[string]string{}
			for n := range videos {
				at[f+"/"+n+".strm"] = "https://links.example.org/stream/" + filmHash + "/" + n
			}
			return at, nil
		},
	}, &asked
}

// Of a release's film, trailer and bonus clips, Radarr is given the film
// alone, by its length, whatever they are called and in whatever order;
// with none that is the film, nothing is filed and it stays wanted.
func TestFilesTheFilmNotItsTrailer(t *testing.T) {
	for name, c := range map[string]struct {
		runtime int
		videos  map[string][]byte
		names   []string
		want    string
	}{
		"the film first, its clips after": {124, map[string][]byte{"Film": aVideo(124, 900), "Trailer": aVideo(2, 9000), "Alternate": aVideo(6, 50)}, []string{"Film", "Trailer", "Alternate"}, "Film"},
		"a clip named like the film":      {124, map[string][]byte{"Red.Film.2002": aVideo(3, 900), "main": aVideo(120, 10)}, []string{"main", "Red.Film.2002"}, "main"},
		"two whole copies":                {124, map[string][]byte{"small": aVideo(124, 100), "large": aVideo(124, 900)}, []string{"large", "small"}, "large"},
		"only a trailer":                  {124, map[string][]byte{"Trailer": aVideo(2, 900)}, []string{"Trailer"}, ""},
		"only one that plays":             {124, map[string][]byte{"gone": nil, "Film": aVideo(119, 900)}, []string{"gone", "Film"}, "Film"},
		"none plays":                      {124, map[string][]byte{"gone": nil}, []string{"gone"}, ""},
		"length unknown, alone":           {0, map[string][]byte{"Film": aVideo(90, 10)}, []string{"Film"}, "Film"},
		"length unknown, two":             {0, map[string][]byte{"a": aVideo(90, 10), "b": aVideo(2, 10)}, []string{"a", "b"}, ""},
		"no header, and tiny":             {124, map[string][]byte{"x": aVideo(0, 100)}, []string{"x"}, ""},
	} {
		w, asked := filmHomelab(t, c.runtime, c.videos, c.names...)
		f := LoadFiled(FiledPath(t.TempDir()))
		r, err := w.FileLinks(context.Background(), &f, time.Now())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.want == "" {
			if len(*asked) != 0 || r != (FileReport{Waiting: 1}) || f.Tries[strings.ToUpper(filmHash)].Count != 1 {
				t.Errorf("%s: filed %v (%+v)", name, *asked, r)
			}
			continue
		}
		if len(*asked) != 1 || r.Asked != 1 {
			t.Errorf("%s: asked %v (%+v)", name, *asked, r)
			continue
		}
		b := (*asked)[0]
		files, _ := b["files"].([]any)
		if b["name"] != "ManualImport" || b["importMode"] != "copy" || len(files) != 1 {
			t.Errorf("%s: %v", name, b)
			continue
		}
		file := files[0].(map[string]any)
		if file["path"] != "/downloads/strm/Red.Film.2002.1080p/"+c.want+".strm" || file["movieId"] != 7.0 || file["downloadId"] != strings.ToUpper(filmHash) || file["quality"] == nil {
			t.Errorf("%s: filed %v", name, file)
		}
	}
}

// A film Radarr filed is never filed again, though its history doesn't name
// the download (it no longer follows it).
func TestFilmFiledOnce(t *testing.T) {
	w, asked := filmHomelab(t, 124, map[string][]byte{"Film": aVideo(124, 900), "Trailer": aVideo(2, 9)}, "Film", "Trailer")
	f, now := LoadFiled(FiledPath(t.TempDir())), time.Now()
	for i, want := range []FileReport{{Asked: 1}, {Waiting: 1}, {Filed: 1}, {}} {
		at := now.Add([]time.Duration{0, time.Minute, FileEvery + time.Minute, 3 * FileEvery}[i])
		if r, err := w.FileLinks(context.Background(), &f, at); err != nil || r != want {
			t.Fatalf("round %d: %+v, %v; want %+v", i+1, r, err, want)
		}
	}
	if len(*asked) != 1 || f.Done[strings.ToUpper(filmHash)].IsZero() || len(f.Tries) != 0 {
		t.Fatalf("asked %d times, %+v", len(*asked), f)
	}
}

// Links that can't be read stop the round with the reason, and count as no
// try; a folder not written yet is waited for.
func TestFilmLinksNotRead(t *testing.T) {
	w, asked := filmHomelab(t, 124, nil)
	f := LoadFiled(FiledPath(t.TempDir()))
	w.Links = func(context.Context, string) (map[string]string, error) { return nil, errors.New("Docker is off") }
	if _, err := w.FileLinks(context.Background(), &f, time.Now()); err == nil || len(f.Tries) != 0 {
		t.Fatalf("%v, %+v", err, f.Tries)
	}
	w.Links = func(context.Context, string) (map[string]string, error) { return nil, nil }
	if r, err := w.FileLinks(context.Background(), &f, time.Now()); err != nil || r.Waiting != 1 || len(*asked) != 0 {
		t.Fatalf("%v, %+v, %v", err, r, *asked)
	}
}

func TestJudgeByLengthThenSize(t *testing.T) {
	for _, c := range []struct {
		v       links.Video
		runtime int
		want    isFilm
	}{
		{links.Video{Minutes: 100}, 124, film}, {links.Video{Minutes: 70}, 124, notFilm}, {links.Video{Size: 100e6}, 100, notFilm},
		{links.Video{Size: 5e9}, 100, unsure}, {links.Video{}, 100, unsure}, {links.Video{Minutes: 2}, 0, unsure},
	} {
		if got := judge(c.v, c.runtime); got != c.want {
			t.Errorf("%+v of %d minutes: %v, want %v", c.v, c.runtime, got, c.want)
		}
	}
}
