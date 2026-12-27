// The numbers missing from an audiobook series some of which is here, as Audiobookshelf has them. Only read: nothing is
// asked for from here, its series opens in ReadMeABook, where one is.

package library

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// TidyGaps are the audiobook series with a number missing, those nearest to complete first.
type TidyGaps struct {
	Series []TidySeriesGap `json:"series"`
	// Books is how many numbers are missing in all.
	Books int `json:"books"`
	// Find: ReadMeABook is here to look for one.
	Find bool `json:"find,omitempty"`
}

// TidySeriesGap is one series, and the numbers it lacks up to the highest one here: "3, 5" or "1–4".
type TidySeriesGap struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Missing string `json:"missing"`

	n int
}

const (
	gapsPage = 200
	// gapsMost is the highest number taken for a place in a series: past it, it's a year or a slip.
	gapsMost = 150
)

// findsBooks says whether ReadMeABook runs here. A test sets its own.
var findsBooks = func(ctx context.Context, root string) bool {
	c, err := core.Catalog(root)
	if err != nil {
		return false
	}
	_, containers, err := core.Containers(ctx)
	if err != nil {
		return false
	}
	_, ok := wiring.New(c, containers, core.Env(root), "").Apps["readmeabook"]
	return ok
}

// Gaps are the series now. No Audiobookshelf, or no key for it: none.
func Gaps(ctx context.Context, root string) (TidyGaps, error) {
	out := TidyGaps{Series: []TidySeriesGap{}}
	base, key := shelfAt(root)
	if base == "" {
		return out, nil
	}
	ask := func(path string, into any) error {
		return fetch(base+path, "Authorization", "Bearer "+key, setsMost, into)
	}
	var libs struct {
		Libraries []struct {
			ID   string `json:"id"`
			Type string `json:"mediaType"`
		} `json:"libraries"`
	}
	if err := ask("/api/libraries", &libs); err != nil {
		return out, fmt.Errorf("Audiobookshelf didn't answer: %w", err)
	}
	for _, l := range libs.Libraries {
		if l.Type != "book" {
			continue
		}
		for page, seen := 0, 0; ; page++ {
			var got struct {
				Total   int `json:"total"`
				Results []struct {
					ID    string `json:"id"`
					Name  string `json:"name"`
					Books []struct {
						Media struct {
							About struct {
								Series string `json:"seriesName"`
							} `json:"metadata"`
						} `json:"media"`
					} `json:"books"`
				} `json:"results"`
			}
			if err := ask(fmt.Sprintf("/api/libraries/%s/series?limit=%d&page=%d", url.PathEscape(l.ID), gapsPage, page), &got); err != nil {
				return out, fmt.Errorf("Audiobookshelf didn't answer: %w", err)
			}
			for _, s := range got.Results {
				places := make([]string, len(s.Books))
				for i, b := range s.Books {
					places[i] = placeIn(b.Media.About.Series, s.Name)
				}
				if gone := gaps(places); len(gone) > 0 {
					out.Series = append(out.Series, TidySeriesGap{ID: s.ID, Name: s.Name, Missing: runs(gone), n: len(gone)})
					out.Books += len(gone)
				}
			}
			if seen += len(got.Results); len(got.Results) == 0 || seen >= got.Total {
				break
			}
		}
	}
	slices.SortStableFunc(out.Series, func(a, b TidySeriesGap) int {
		return cmp.Or(cmp.Compare(a.n, b.n), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	if len(out.Series) > 0 {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		out.Find = findsBooks(ctx, root)
	}
	return out, nil
}

// placeIn is a book's number in one of its series, from the one line Audiobookshelf has for them all:
// "River Saga #2, Harbor World #7".
func placeIn(line, series string) string {
	for rest, at := line, 0; ; {
		i := strings.Index(rest, series+" #")
		if i < 0 {
			return ""
		}
		at += i
		after := line[at+len(series)+2:]
		if at == 0 || strings.HasSuffix(line[:at], ", ") {
			place, _, _ := strings.Cut(after, ", ")
			return place
		}
		rest, at = after, at+len(series)+2
	}
}

var aPlace = regexp.MustCompile(`^(\d{1,3})(?:\.\d+)?(?:\s*[-–]\s*(\d{1,3}))?$`)

// gaps are the whole numbers missing between 1 and the highest here. A book without a number may be the missing one,
// so with one of those nothing is said.
func gaps(places []string) []int {
	here, top := map[int]bool{}, 0
	for _, p := range places {
		m := aPlace.FindStringSubmatch(strings.TrimSpace(p))
		if m == nil {
			return nil
		}
		from, _ := strconv.Atoi(m[1])
		to := from
		if m[2] != "" { // "1-3": three books in one
			to, _ = strconv.Atoi(m[2])
		}
		if to > gapsMost {
			return nil
		}
		if m[2] == "" && strings.Contains(p, ".") { // "2.5" is a story between two
			top = max(top, from)
			continue
		}
		for n := from; n <= to; n++ {
			here[n] = true
		}
		top = max(top, to)
	}
	var out []int
	for n := 1; n <= top; n++ {
		if !here[n] {
			out = append(out, n)
		}
	}
	return out
}

// runs writes numbers as short as they go: "3, 5", "1–4, 7".
func runs(ns []int) string {
	var out []string
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] == ns[j]+1 {
			j++
		}
		switch j - i {
		case 0:
			out = append(out, strconv.Itoa(ns[i]))
		case 1:
			out = append(out, strconv.Itoa(ns[i]), strconv.Itoa(ns[j]))
		default:
			out = append(out, fmt.Sprintf("%d–%d", ns[i], ns[j]))
		}
		i = j + 1
	}
	return strings.Join(out, ", ")
}
