package library

import (
	"os"
	"path/filepath"
	"testing"
)

// The owner's own show (Dec 23): streams beside their notes, release names, one episode twice.
func TestAShowsEpisodesAreReadAsEpisodes(t *testing.T) {
	dir := t.TempDir()
	put := func(name, body string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("Season 1/Show.S01E06.PROPER.1080p.WEB.h264-grp.strm", "http://127.0.0.1/x")
	put("Season 1/show.s01e01.1080p.web.h264-grp.strm", "http://127.0.0.1/x")
	put("Season 1/show.s01e01.1080p.web.h264-grp.nfo", "<episodedetails><title>Salt &amp; Light</title><actor><title>no</title></actor></episodedetails>")
	put("Season 1/Show - S01E02 - The Second One [WEBDL-1080p].mkv", "12345")
	put("Season 1/Show - S01E02 - The Second One.strm", "http://127.0.0.1/x")
	put("Season 1/Show - S01E03-E04 - Two of Them 720p.mkv", "123")
	put("Season 1/Show.S01E05.sample.mkv", "1")
	put("Season 1/notes.txt", "S01E09")
	put("Season 2/2x01.mkv", "1234567")
	put("Specials/Show - S00E01.mkv", "1")
	put(".trash/Show.S01E08.mkv", "1")
	if err := os.Symlink("/nowhere/at/all.mkv", filepath.Join(dir, "Season 2", "Show.S02E02.mkv")); err != nil {
		t.Skip("no links here")
	}
	got := guide(dir)
	if len(got) != 3 || got[0].Number != 1 || got[1].Number != 2 || got[2].Number != 0 {
		t.Fatalf("seasons in order, the specials last: %+v", got)
	}
	want := []TidyEpisode{
		{Number: 1, Title: "Salt & Light", File: "Season 1/show.s01e01.1080p.web.h264-grp.strm", Stream: true},
		{Number: 2, Title: "The Second One", File: "Season 1/Show - S01E02 - The Second One [WEBDL-1080p].mkv", Size: 5},
		{Number: 3, To: 4, Title: "Two of Them", File: "Season 1/Show - S01E03-E04 - Two of Them 720p.mkv", Size: 3},
		{Number: 6, File: "Season 1/Show.S01E06.PROPER.1080p.WEB.h264-grp.strm", Stream: true},
	}
	if len(got[0].Episodes) != len(want) {
		t.Fatalf("season 1: %+v", got[0].Episodes)
	}
	for i, w := range want {
		if got[0].Episodes[i] != w {
			t.Errorf("episode %d:\n got %+v\nwant %+v", i, got[0].Episodes[i], w)
		}
	}
	if got[0].Size != 8 {
		t.Errorf("a stream's few bytes count in the season's size: %d", got[0].Size)
	}
	if two := got[1].Episodes; len(two) != 2 || two[0].Number != 1 || two[0].Stream || !two[1].Stream || two[1].Size != 0 {
		t.Errorf("season 2: %+v", two)
	}
}
