package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// homelab links file reads a film's link folder offline and read-only, and
// has Radarr file the film, not the trailer beside it.
func TestLinksFileTakesTheFilm(t *testing.T) {
	video := func(minutes float64) []byte {
		b := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x80, 0x15, 0x49, 0xa9, 0x66, 0x8b, 0x44, 0x89, 0x88}
		return append(binary.BigEndian.AppendUint64(b, math.Float64bits(minutes*60000)), make([]byte, 100)...)
	}
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/torrents":
			w.Write([]byte(`{"total":1,"torrents":[{"info_hash":"` + linkKept + `","category":"radarr","is_complete":true,"content_path":"/downloads/radarr/Film.2002"}]}`))
		case "/stream/" + linkKept + "/1/film":
			w.Write(video(124))
		case "/stream/" + linkKept + "/2/trailer":
			w.Write(video(2))
		default:
			http.NotFound(w, r)
		}
	}))
	defer dx.Close()
	var filed []string
	radarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/v3/") {
		case "history":
			w.Write([]byte(`{"records":[{"eventType":"grabbed","movieId":7}]}`))
		case "history/movie":
			w.Write([]byte(`[]`))
		case "movie/7":
			w.Write([]byte(`{"id":7,"runtime":124}`))
		case "manualimport":
			w.Write([]byte(`[{"path":"/downloads/strm/Film.2002/Film.strm"},{"path":"/downloads/strm/Film.2002/Trailer.strm"}]`))
		case "command":
			var b struct {
				Name  string `json:"name"`
				Files []struct {
					Path string `json:"path"`
				} `json:"files"`
			}
			json.NewDecoder(r.Body).Decode(&b)
			for _, f := range b.Files {
				filed = append(filed, b.Name+" "+f.Path)
			}
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	defer radarr.Close()

	downloads := t.TempDir()
	dir := filepath.Join(downloads, "strm", "Film.2002")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string]string{"Film": "1/film", "Trailer": "2/trailer"} {
		if err := os.WriteFile(filepath.Join(dir, name+".strm"), []byte("https://links.example.org/stream/"+linkKept+"/"+at+"?s=sig\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	du, _ := url.Parse(dx.URL)
	ru, _ := url.Parse(radarr.URL)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-radarr-1", Image: "lscr.io/linuxserver/radarr:latest", Running: true, Project: "homelab_media_automation", Service: "radarr",
			Mounts: []docker.Mount{{Type: "bind", Source: downloads, Target: "/downloads"}}},
	})
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+du.Port(), "RADARR_PORT="+ru.Port(), "DECYPHARR_API_TOKEN=dtok")
	conf := filepath.Join(root, "data", "appdata", "radarr")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>rakey</ApiKey></Config>"), 0o600)

	out, code := homelabCmd(t, root, "", "links", "file")
	if code != 0 || len(filed) != 1 || filed[0] != "ManualImport /downloads/strm/Film.2002/Film.strm" {
		t.Fatalf("filed %v (exit %d):\n%s", filed, code, out)
	}
	log, _ := os.ReadFile(calls)
	if !strings.Contains(string(log), "dst=/downloads,readonly") || !strings.Contains(string(log), "--network none") || strings.Contains(out+string(log), "s=sig") {
		t.Fatalf("the folder wasn't read offline and read-only, or a link's address was told:\n%s\n%s", out, log)
	}
}
