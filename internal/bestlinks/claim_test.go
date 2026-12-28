package bestlinks

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// A show too new for Sonarr to know its releases by name still gets them;
// one of the same name, another season, or an episode it hasn't is left alone.
func TestClaim(t *testing.T) {
	numbers := map[int]int{1: 11, 2: 12}
	for _, c := range []struct {
		name, show, rel string
		began           int
		want            []int
	}{
		{"its year only in Sonarr", "Harry Potter (2026)", `"seriesTitle":"Harry Potter","episodeNumbers":[2],"publishDate":"2026-12-26T01:00:00Z"`, 2026, []int{12}},
		{"its year only in the release", "Harry Potter", `"seriesTitle":"Harry Potter 2026","episodeNumbers":[1,2],"publishDate":"2026-12-26T01:00:00Z"`, 2026, []int{11, 12}},
		{"the whole season", "Marvel & Co.", `"seriesTitle":"Marvel and Co","fullSeason":true,"publishDate":"2026-12-26T01:00:00Z"`, 2026, []int{11, 12}},
		{"another year's", "Harry Potter (2026)", `"seriesTitle":"Harry Potter 2001","episodeNumbers":[1],"publishDate":"2026-12-26T01:00:00Z"`, 2026, nil},
		{"from before the show", "Battlestar (2026)", `"seriesTitle":"Battlestar","episodeNumbers":[1],"publishDate":"2009-01-01T00:00:00Z"`, 2026, nil},
		{"an old show, which another may share its name with", "Battlestar", `"seriesTitle":"Battlestar","episodeNumbers":[1],"publishDate":"2026-01-01T00:00:00Z"`, 1978, nil},
		{"another show", "Harry Potter", `"seriesTitle":"Harry Potter Wizards of Baking","episodeNumbers":[1],"publishDate":"2026-12-26T01:00:00Z"`, 2026, nil},
		{"another season", "Harry Potter", `"seriesTitle":"Harry Potter","seasonNumber":2,"episodeNumbers":[1],"publishDate":"2026-12-26T01:00:00Z"`, 2026, nil},
		{"an episode it hasn't", "Harry Potter", `"seriesTitle":"Harry Potter","episodeNumbers":[1,9],"publishDate":"2026-12-26T01:00:00Z"`, 2026, nil},
		{"nothing said of what's in it", "Harry Potter", `"seriesTitle":"Harry Potter","publishDate":"2026-12-26T01:00:00Z"`, 2026, nil},
	} {
		var r Release
		if err := json.Unmarshal([]byte(`{"seasonNumber":1,"rejections":["Unknown Series","Not wanted"],`+c.rel+`}`), &r); err != nil {
			t.Fatal(err)
		}
		rels := []Release{r}
		Claim(rels, c.show, c.began, 1, numbers)
		var got []int
		for _, e := range rels[0].Episodes {
			got = append(got, e.ID)
		}
		if !slices.Equal(got, c.want) || rels[0].Claimed != (c.want != nil) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if n := len(rels[0].Rejections); c.want != nil && n != 1 || c.want == nil && n != 2 {
			t.Errorf("%s: its other reasons: %q", c.name, rels[0].Rejections)
		}
	}
}

// A run of several seasons is placed in the one looked for, when it is this
// show's and says it holds it; one season's own release goes before it.
func TestPacks(t *testing.T) {
	const several = "Multi-season releases are not supported"
	for _, c := range []struct {
		title string
		show  int
		why   []string
		holds bool
	}{
		{"Show.S01-S09.COMPLETE.720p.WEB-DL", 3, []string{several, "Wrong season"}, true},
		{"Show S06-08 1080p WEB-DL", 3, []string{several, "Wrong season"}, true},
		{"Show Seasons 1 to 9 1080p", 3, []string{several}, true},
		{"Show Season 1 - Season 7 1080p", 3, []string{"Multi-season release, not grabbed automatically. Grab it from interactive search to import all seasons"}, true},
		{"Show.S01-S06.1080p.WEB-DL", 3, []string{several, "Wrong season"}, false},
		{"Show.S08-S09.1080p.WEB-DL", 3, []string{several, "Wrong season"}, false},
		{"Show.S01-S09.1080p.WEB-DL", 4, []string{several, "Wrong season"}, false},
		{"Show.S01-S09.1080p.WEB-DL", 0, []string{"Unknown Series"}, false},
		{"Show.Complete.1080p.WEB-DL", 3, []string{several}, false},
		{"Show.S01.1080p.WEB-DL", 3, []string{"Wrong season"}, false},
	} {
		rels := []Release{{Title: c.title, Show: c.show, Season: 1, Rejections: c.why}}
		Packs(rels, 3, 7, []int{71, 72})
		if r := rels[0]; r.Pack != c.holds || r.Claimed != c.holds || (len(r.Episodes) == 2) != c.holds || (len(r.Rejections) == 0) != c.holds {
			t.Errorf("%s of show %d: %+v", c.title, c.show, r)
		}
	}

	web := Quality{Name: "WEBDL-1080p", Resolution: 1080}
	rels := []Release{
		{Title: "Show.S01-S09.1080p.WEB-DL", Show: 3, Protocol: "torrent", InfoHash: strings.Repeat("a", 40), Size: 900, Quality: web, Rejections: []string{several}},
		{Title: "Show.S07.1080p.WEB-DL", Show: 3, Protocol: "torrent", InfoHash: strings.Repeat("b", 40), Size: 100, Quality: web, Episodes: []struct {
			ID int `json:"id"`
		}{{71}, {72}}},
	}
	Packs(rels, 3, 7, []int{71, 72})
	ready := map[string]bool{rels[0].InfoHash: true}
	wanted := map[int]int{71: 0, 72: 0}
	if got := Choose(rels, ready, wanted, 2160); len(got) != 1 || !got[0].Release.Pack || len(got[0].Covers) != 2 {
		t.Errorf("the pack alone: %+v", got)
	}
	ready[rels[1].InfoHash] = true
	if got := Choose(rels, ready, wanted, 2160); len(got) != 1 || got[0].Release.Pack {
		t.Errorf("the season's own goes first: %+v", got)
	}
}
