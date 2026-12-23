package links

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCachedAsksInParts(t *testing.T) {
	var asked []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/torrents/checkcached" || r.Header.Get("Authorization") != "Bearer tkey" {
			t.Errorf("asked %s with %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		hs := strings.Split(r.URL.Query().Get("hash"), ",")
		asked = append(asked, len(hs))
		if len(asked) == 1 {
			fmt.Fprintf(w, `{"success":true,"data":{"%s":{"name":"x"}}}`, strings.ToUpper(hs[3]))
			return
		}
		fmt.Fprintf(w, `{"success":true,"data":[{"hash":"%s"}]}`, hs[0])
	}))
	defer srv.Close()
	var hashes []string
	for i := range 100 {
		hashes = append(hashes, fmt.Sprintf("%040x", i+0xabc000))
	}
	have, err := Checker{TorBox: srv.URL, TorBoxKey: "tkey"}.Cached(context.Background(), hashes)
	if err != nil || len(asked) != 2 || asked[0] != 80 || len(have) != 2 || !have[hashes[3]] || !have[hashes[80]] {
		t.Fatalf("asked %v, got %v, %v", asked, have, err)
	}
}

func TestCachedAnswersThatAreNoAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		code int
		body string
		want string
	}{
		"none ready":   {200, `{"success":true,"data":null}`, ""},
		"refused key":  {401, `{}`, "turned down its key"},
		"said no":      {200, `{"success":false}`, "didn't say"},
		"other data":   {200, `{"success":true,"data":"soon"}`, "wasn't readable"},
		"out of order": {502, `bad gateway`, "502"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.code)
			w.Write([]byte(c.body))
		}))
		have, err := Checker{TorBox: srv.URL, TorBoxKey: "tkey"}.Cached(context.Background(), []string{"aa"})
		srv.Close()
		if c.want == "" && (err != nil || len(have) != 0) || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "tkey")) {
			t.Errorf("%s: %v, %v", name, have, err)
		}
	}
}
