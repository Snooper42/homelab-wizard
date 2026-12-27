package bestlinks

import (
	"encoding/json"
	"slices"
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
