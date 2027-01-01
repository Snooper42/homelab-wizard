package core

import (
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/secondcopy"
)

func TestTheSecondCopyCountsAsABackup(t *testing.T) {
	gaps := func() []duplicati.Gap {
		return []duplicati.Gap{{Name: "Photos", Path: "/media", Job: "Homelab Photos"}, {Name: "Films", Path: "/media", Why: "Too big"}, {Name: "Downloads", Path: "/downloads", Why: "Filed"}}
	}
	both := []secondcopy.Choice{{Name: "music"}, {Name: "tv"}}
	made := &secondcopy.Result{At: time.Now()}
	for name, c := range map[string]struct {
		v    secondcopy.View
		left int
		why  string
	}{
		"off":                {secondcopy.View{Choices: both, Last: made}, 3, "Too big"},
		"not made yet":       {secondcopy.View{On: true, Choices: both, Folders: []string{"music", "tv"}}, 3, "Too big"},
		"the library's away": {secondcopy.View{On: true, Folders: []string{"music"}, Last: made}, 3, "Too big"},
		"all of it":          {secondcopy.View{On: true, Choices: both, Folders: []string{"music", "tv"}, Last: made}, 2, ""},
		"only some of it":    {secondcopy.View{On: true, Choices: both, Folders: []string{"music"}, Last: made}, 3, "No second copy of tv"},
	} {
		got := lessCopied(gaps(), c.v, "/media")
		if len(got) != c.left || got[0].Job == "" || c.why != "" && got[1].Why != c.why || got[len(got)-1].Name != "Downloads" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
