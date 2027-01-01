package stream

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"
)

// A film counts as playing while it is read and for half an hour after, so one that is paused isn't cut off; and once
// no new one may start, those that play go on, from any part, until the last has ended.
func TestTheLastFilmsPlayToTheirEnd(t *testing.T) {
	h := home(t)
	h.data = bytes.Repeat([]byte("film"), 8<<20)
	h.set(time.Now())
	idle := func(when string, want bool) {
		t.Helper()
		if h.s.Idle() != want {
			t.Errorf("%s: idle %v", when, !want)
		}
	}
	part := func(what string, status int) *http.Response {
		t.Helper()
		return h.want(t, what, status, nil, "Range", "bytes=0-3")
	}
	// A player has its bytes a moment before the server has noted its connection's end, at the clock's time then: the
	// clock goes on only once it has.
	ended := func() {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); h.s.Playing() > 0; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d connections never ended", h.s.Playing())
			}
		}
	}
	idle("nothing played", true)
	if r, _, _ := h.get(t, http.MethodHead, h.url); r.StatusCode != 200 || r.Header.Get("X-Accel-Buffering") != "no" {
		t.Errorf("HEAD: %s, %v", r.Status, r.Header)
	}
	idle("only looked at", true)

	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, h.url, nil)
	resp, err := (&http.Transport{}).RoundTrip(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(resp, err)
	}
	defer resp.Body.Close()
	h.pass(3 * time.Hour)
	idle("it plays for hours", false)
	h.s.NoNew()
	part("the same film, another part", 206)
	leave()
	ended()
	h.pass(29 * time.Minute)
	idle("paused", false)
	part("it goes on", 206)
	ended()
	h.pass(29 * time.Minute)
	idle("paused again", false)
	h.pass(2 * time.Minute)
	idle("half an hour on", true)
	if r := part("a new one", 503); r.Header.Get("Retry-After") == "" {
		t.Error("it isn't told when to come back")
	}
	idle("refused", true)
}
