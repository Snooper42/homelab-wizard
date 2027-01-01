package history

import (
	"testing"
	"time"
)

// Only a hold an update made may be offered back: one a person made, or nothing says who made, is theirs.
func TestHeldByUpdate(t *testing.T) {
	root := t.TempDir()
	at := time.Now().Add(-time.Hour)
	for app, lines := range map[string][][2]string{ // oldest first: kind, text
		"radarr":     {{"rollback", NotStarted}},
		"sonarr":     {{"settings", UpdatesOff}, {"settings", UpdatesOn}, {"rollback", NotWell}, {"restart", "Restarted Sonarr"}},
		"lidarr":     {{"rollback", NotStarted}, {"rollback", CutShort}},
		"vikunja":    {{"settings", UpdatesOff}},
		"mealie":     {{"rollback", NotStarted}, {"settings", UpdatesOn}, {"settings", UpdatesOff}},
		"immich":     {{"rollback", NotStarted}, {"rollback", "Rolled back Immich to the version from before its update"}},
		"navidrome":  {{"rollback", CutShort}},
		"restarting": {{"restart", "Restarted it"}},
	} {
		for _, l := range lines {
			at = at.Add(time.Second)
			Record(root, Entry{App: app, Kind: l[0], Text: l[1], Who: Nightly, At: at})
		}
	}
	got := HeldByUpdate(root, []string{"radarr", "sonarr", "lidarr", "vikunja", "mealie", "immich", "navidrome", "restarting", "unknown"})
	if len(got) != 3 || !got["radarr"] || !got["sonarr"] || !got["lidarr"] {
		t.Errorf("held by an update: %v, want Radarr, Sonarr and Lidarr", got)
	}
}
