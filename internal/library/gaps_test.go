package library

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestGapsAreTheNumbersMissing(t *testing.T) {
	for _, c := range []struct {
		places []string
		want   string
	}{
		{[]string{"1", "2", "4"}, "3"},
		{[]string{"1", "2", "4", "6"}, "3, 5"},
		{[]string{"5"}, "1–4"},
		{[]string{"1", "4"}, "2, 3"},
		{[]string{"1", "2", "3"}, ""},
		{[]string{"1-3", "5"}, "4"},     // three in one
		{[]string{"0", "0.5", "1"}, ""}, // a prequel is none of them
		{[]string{"1", "2.5"}, "2"},     // a story between two isn't the second
		{[]string{"01", "3", "3"}, "2"}, // two recordings of one
		{[]string{"1", "", "3"}, ""},    // the one without a number may be the second
		{[]string{"1", "Part Two", "5"}, ""},
		{[]string{"1", "999"}, ""},
		{nil, ""},
	} {
		if got := runs(gaps(c.places)); got != c.want {
			t.Errorf("%q: missing %q, not %q", c.places, got, c.want)
		}
	}
}

func TestPlaceIn(t *testing.T) {
	for _, c := range [][3]string{
		{"River Saga #2, Harbor World #7", "River Saga", "2"},
		{"River Saga #2, Harbor World #7", "Harbor World", "7"},
		{"New River Saga #3, River Saga #2", "River Saga", "2"}, // another's name ends as this one does
		{"Salt, Sand and Sea #4", "Salt, Sand and Sea", "4"},
		{"River Saga", "River Saga", ""},
		{"", "River Saga", ""},
	} {
		if got := placeIn(c[0], c[1]); got != c[2] {
			t.Errorf("%q in %q: %q, not %q", c[1], c[0], got, c[2])
		}
	}
}

func TestGapsFromAudiobookshelf(t *testing.T) {
	book := func(line string) string { return fmt.Sprintf(`{"media":{"metadata":{"seriesName":%q}}}`, line) }
	down := false
	shelf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ak" || down {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path + "?" + r.URL.Query().Get("page") {
		case "/api/libraries?":
			fmt.Fprint(w, `{"libraries":[{"id":"l1","mediaType":"book"},{"id":"pods","mediaType":"podcast"}]}`)
		case "/api/libraries/l1/series?0":
			fmt.Fprintf(w, `{"total":3,"results":[{"id":"a","name":"River Saga","books":[%s,%s]},{"id":"b","name":"Whole","books":[%s]}]}`,
				book("River Saga #1"), book("River Saga #4"), book("Whole #1"))
		case "/api/libraries/l1/series?1": // the rest of them
			fmt.Fprintf(w, `{"total":3,"results":[{"id":"c","name":"Harbor World","books":[%s]}]}`, book("Tides #9, Harbor World #2"))
		default:
			t.Errorf("asked for %s", r.URL)
		}
	}))
	defer shelf.Close()
	wasShelf, wasFinds, asked := shelfAt, findsBooks, 0
	t.Cleanup(func() { shelfAt, findsBooks = wasShelf, wasFinds })
	shelfAt = func(string) (string, string) { return shelf.URL, "ak" }
	findsBooks = func(context.Context, string) bool { asked++; return true }

	got, err := Gaps(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	want := TidyGaps{Books: 3, Find: true, Series: []TidySeriesGap{{ID: "c", Name: "Harbor World", Missing: "1", n: 1}, {ID: "a", Name: "River Saga", Missing: "2, 3", n: 2}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	down = true
	if got, err = Gaps(t.Context(), ""); err == nil || len(got.Series) != 0 {
		t.Fatalf("Audiobookshelf refused, and it said %+v, %v", got, err)
	}
	shelfAt = func(string) (string, string) { return "", "" }
	if got, err = Gaps(t.Context(), ""); err != nil || got.Series == nil || len(got.Series) != 0 {
		t.Fatalf("no key: %+v, %v", got, err)
	}
	if asked != 1 {
		t.Fatalf("looked for ReadMeABook %d times", asked)
	}
}
