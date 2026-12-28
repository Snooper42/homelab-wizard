package duplicati

import (
	"strings"
	"testing"
)

func TestWhySaysAFailedRunInAFewWords(t *testing.T) {
	for message, want := range map[string]string{
		"Input/output error : '/destination/appdata/duplicati-i10fe33db93f543b3b342b55d8a07b3bd.dindex.zip.aes'": "Couldn't read a backup file",
		"No space left on device : '/destination/photos/duplicati-b1.dblock.zip.aes'":                            "The backup folder is full",
		"The folder does not exist":                                                            "The backup folder isn't there",
		"Could not find a part of the path '/destination/secrets'.":                            "The backup folder isn't there",
		"Access to the path '/destination/databases' is denied.":                               "Not allowed into the backup folder",
		"Found 3 files that are missing from the remote storage, please run repair":            "Its list of files is out of step",
		"Hash mismatch on file \"duplicati-b9.dblock.zip.aes\", recorded hash: x=, actual: y=": "A backup file is damaged",
		"database is locked": "Another job was using it",
	} {
		why, fix := Why(message)
		if why != want || fix == "" {
			t.Errorf("Why(%q) = %q, %q; want %q and what to do", message, why, fix, want)
		}
	}
	// What has no words of its own is kept, without the file's name and on one line.
	why, fix := Why("Failed to decrypt '/destination/secrets/duplicati-20261224T050000Z.dlist.zip.aes'\n   at Duplicati.Library.Main")
	if why != "Failed to decrypt a backup file" || fix != "" {
		t.Errorf("an unknown one: %q, %q", why, fix)
	}
	if why, fix := Why(""); why != "" || fix != "" {
		t.Errorf("nothing said: %q, %q", why, fix)
	}
}

func TestAFixNamesTheFoldersAppAndTheComputer(t *testing.T) {
	why, fix := Why("Input/output error")
	job := func() []Job { return []Job{{Why: why, Fix: fix}} }
	if got := At(job(), "Proton Drive", "darwin")[0].Reason(); got != "Couldn't read a backup file. Back up now fetches it again first. If it fails again, open Proton Drive on the Mac and let it finish syncing." {
		t.Errorf("on a Mac: %q", got)
	}
	if got := At(job(), "", "linux")[0].Fix; strings.Contains(got, "the Mac") || !strings.Contains(got, folderApp) {
		t.Errorf("on Linux, with no app known: %q", got)
	}
	if got := (Job{Why: "Failed to decrypt a backup file"}).Reason(); got != "Failed to decrypt a backup file" {
		t.Errorf("with nothing to do: %q", got)
	}
}

func TestAStoppedBackupNamesTheComputerItIsOn(t *testing.T) {
	if got := Here(ErrStuck.Error(), "OneDrive", "windows"); !strings.Contains(got, "Open OneDrive on the homelab's computer and") {
		t.Errorf("on Windows: %q", got)
	}
	if got := Here(ErrStuck.Error(), "Proton Drive", "darwin"); !strings.Contains(got, "Open Proton Drive on the Mac and") {
		t.Errorf("on a Mac: %q", got)
	}
}

func TestAJobACheckClearedHasNoReasonLeft(t *testing.T) {
	msg := "Hash mismatch on file \"duplicati-b9.dblock.zip.aes\""
	jobs := WithChecks([]Job{{Name: "Homelab Photos", State: "failed", ErrorMessage: msg, Why: "A backup file is damaged", Fix: "x"}}, Checks{Jobs: map[string]Check{"Homelab Photos": {Problem: msg}}})
	if j := jobs[0]; j.State != "ok" || j.Why+j.Fix+j.ErrorMessage != "" {
		t.Errorf("still says why: %+v", j)
	}
	if strings.Contains(jobs[0].CheckProblem, "recorded hash") {
		t.Error("the hashes are shown")
	}
}
