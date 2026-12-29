package backup

import "testing"

// macOS itself answers for a folder no cloud drive has: a script it can't run
// would give no answer, and every folder would pass. (A folder iCloud does
// have needs a Mac signed in to it.)
func TestMacOSAnswersForAPlainFolder(t *testing.T) {
	dir := t.TempDir()
	said := askCloud(dir)
	if said == "" { // now and then CI's Mac gives none the first time
		said = askCloud(dir)
	}
	if said != "false" {
		t.Errorf("asked about a plain folder, macOS said %q", said)
	}
}
