package appscmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// What Docker says of an app that wasn't updated is never repeated: it holds
// addresses, folders and image names.
func TestWhyAnAppWasNotUpdated(t *testing.T) {
	for said, want := range map[string]string{
		"write /var/lib/docker/tmp/x: no space left on device":                                       "the disk is full",
		"Docker Hub's download limit for this internet connection was reached; try again in an hour": "too many downloads today",
		"the image registry didn't answer in time; try again in a few minutes":                       "didn't answer",
		"the image registry refused the download; try again in a few minutes":                        "download was refused",
		"dial tcp: lookup lscr.io: no such host":                                                     "check the internet connection",
		"Radarr's database is damaged":                                                               "database is damaged",
		"/appdata/x changed while it was copied":                                                     "it was busy",
		"open /Users/someone/x: operation not permitted":                                             "files couldn't be read",
		"bind source path does not exist: /Volumes/Media":                                            "one of its folders is missing",
		"exit status 17 at /Users/someone":                                                           "something went wrong",
	} {
		if got := notMovedWhy(errors.New(said), false); !strings.Contains(got, want) || strings.ContainsAny(got, "/\\") {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
	notUp := fmt.Errorf("%w: port is already allocated", errNewNotUp)
	if held, not := notMovedWhy(notUp, true), notMovedWhy(notUp, false); !strings.Contains(held, "Nightly updates are off") || strings.Contains(not, "Nightly updates") || strings.Contains(not, "old one is back") {
		t.Errorf("held %q, not held %q", held, not)
	}
}

// Each app is tried by itself after the lot fails, but not for hours, nor once
// the update was stopped.
func TestEachAloneStops(t *testing.T) {
	bad := errors.New("slow")
	tries := 0
	do := func(ids []string) error {
		tries++
		if len(ids) > 1 || ids[0] == "b" {
			return bad
		}
		return nil
	}
	done, failed := eachAlone(t.Context(), []string{"a", "b", "c"}, do, nil)
	if !slices.Equal(done, []string{"a", "c"}) || len(failed) != 1 || failed["b"] == nil || tries != 4 {
		t.Errorf("done %v, failed %v in %d tries", done, failed, tries)
	}
	tries = 0
	if done, failed = eachAlone(t.Context(), []string{"b"}, do, nil); len(done) != 0 || failed["b"] == nil || tries != 1 {
		t.Errorf("one alone: done %v, failed %v in %d tries", done, failed, tries)
	}
	tries = 0
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, failed = eachAlone(gone, []string{"a", "b"}, do, nil); len(failed) != 2 || tries != 1 {
		t.Errorf("stopped: failed %v in %d tries", failed, tries)
	}
	defer func(d time.Duration) { aloneFor = d }(aloneFor)
	aloneFor, tries = 0, 0
	if _, failed = eachAlone(t.Context(), []string{"a", "b"}, do, nil); len(failed) != 2 || tries != 1 {
		t.Errorf("out of time: failed %v in %d tries", failed, tries)
	}
}
