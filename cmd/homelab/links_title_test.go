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
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// homelab links file files an episode by the title in its link's name when
// the number is another's, under a copy with the right number that Sonarr's
// own container makes, never over another file.
func TestLinksFileNumbersByTheTitle(t *testing.T) {
	dx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/torrents" {
			w.Write([]byte(`{"total":1,"torrents":[{"info_hash":"` + linkKept + `","category":"sonarr","is_complete":true,"content_path":"/downloads/sonarr/Show.S02"}]}`))
			return
		}
		b := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x80, 0x15, 0x49, 0xa9, 0x66, 0x8b, 0x44, 0x89, 0x88}
		w.Write(append(binary.BigEndian.AppendUint64(b, math.Float64bits(22*60000)), make([]byte, 100)...))
	}))
	defer dx.Close()
	const dir = "/downloads/strm/Show.S02/"
	var filed []string
	sonarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/api/v3/") {
		case "history/series", "episodefile":
			w.Write([]byte(`[]`))
		case "series/3":
			w.Write([]byte(`{"id":3,"runtime":22}`))
		case "episode":
			w.Write([]byte(`[{"id":21,"seasonNumber":2,"episodeNumber":1,"title":"The Way Out"},{"id":22,"seasonNumber":2,"episodeNumber":2,"title":"The Way Home"}]`))
		case "manualimport":
			w.Write([]byte(`[{"path":"` + dir + `Show.S02E01.The.Way.Home.strm","series":{"id":3},"episodes":[{"id":21}]}]`))
		case "command":
			var b struct {
				Mode  string `json:"importMode"`
				Files []struct {
					Path string `json:"path"`
					IDs  []int  `json:"episodeIds"`
				} `json:"files"`
			}
			json.NewDecoder(r.Body).Decode(&b)
			for _, f := range b.Files {
				if len(f.IDs) == 1 && f.IDs[0] == 22 {
					filed = append(filed, b.Mode+" "+f.Path)
				}
			}
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	defer sonarr.Close()

	downloads := t.TempDir()
	host := filepath.Join(downloads, "strm", "Show.S02")
	if err := os.MkdirAll(host, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(host, "Show.S02E01.The.Way.Home.strm"), []byte("https://links.example.org/stream/"+linkKept+"/1/ep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	du, _ := url.Parse(dx.URL)
	su, _ := url.Parse(sonarr.URL)
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"},
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", Running: true, Project: "homelab_media_automation", Service: "sonarr",
			Mounts: []docker.Mount{{Type: "bind", Source: downloads, Target: "/downloads"}}},
	})
	root, _ := clitest.RepoCopy(t, "DECYPHARR_PORT="+du.Port(), "SONARR_PORT="+su.Port(), "DECYPHARR_API_TOKEN=dtok")
	conf := filepath.Join(root, "data", "appdata", "sonarr")
	os.MkdirAll(conf, 0o755)
	os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>sokey</ApiKey></Config>"), 0o600)
	book, _ := json.Marshal(wiring.Best{On: true, Swaps: map[string]wiring.Swap{linkKept: {ID: 3, Season: 2, IDs: []int{21, 22}, At: time.Now()}}})
	if err := os.WriteFile(wiring.BestPath(root), book, 0o600); err != nil {
		t.Fatal(err)
	}

	out, code := homelabCmd(t, root, "", "links", "file")
	if code != 0 || len(filed) != 1 || filed[0] != "move "+dir+"Show.S02E02.The.Way.Home.strm" {
		t.Fatalf("filed %v (exit %d):\n%s", filed, code, out)
	}
	log, _ := os.ReadFile(calls)
	want := `[ -e "$2" ] || cp -p "$1" "$2" sh ` + dir + "Show.S02E01.The.Way.Home.strm " + dir + "Show.S02E02.The.Way.Home.strm"
	if !strings.Contains(string(log), want) || !strings.Contains(string(log), "exec homelab_media_automation-sonarr-1") {
		t.Fatalf("Sonarr's container didn't make the copy:\n%s", log)
	}
}
