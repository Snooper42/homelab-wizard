package duplicati

import (
	"regexp"
	"strings"
)

var (
	// aFile is a backup file's own name, which says nothing to a person: '/destination/appdata/duplicati-i10f….dindex.zip.aes'.
	aFile = regexp.MustCompile(`['"]?(/\S*/)?duplicati-[0-9A-Za-z.\-]+['"]?`)
	// fileName is that name alone.
	fileName = regexp.MustCompile(`duplicati-[0-9A-Za-z.\-]*[0-9A-Za-z]`)
	// said is what Duplicati (or .NET under it) says, and the few words for it.
	said = []struct {
		has *regexp.Regexp
		why string
		fix string
	}{
		{regexp.MustCompile(`(?i)input/output error|timed? ?out|timeout`), "Couldn't read a backup file", "Back up now fetches it again first. If it fails again, open the backup folder's app on the Mac and let it finish syncing."},
		{regexp.MustCompile(`(?i)no space left|disk (is )?full|not enough (disk )?space`), "The backup folder is full", "Make room where the backups go, then back up again."},
		{regexp.MustCompile(`(?i)access to the path .* is denied|permission denied|unauthorizedaccess`), "Not allowed into the backup folder", "Check the backup folder on the Mac, then back up again."},
		{regexp.MustCompile(`(?i)(folder|directory|path).*(does not exist|not find|missing)|could not find a part of the path`), "The backup folder isn't there", "Open the backup folder's app, or plug its drive in, then back up again."},
		{regexp.MustCompile(`(?i)files? (that )?(are|is) missing from the remote|missing files|unexpected difference in fileset|extra files|please run repair`), "Its list of files is out of step", "In Duplicati, open the job and press Repair."},
		{regexp.MustCompile(`(?i)hash mismatch`), "A backup file is damaged", "A version may not restore: open the job in Duplicati."},
		{regexp.MustCompile(`(?i)database is locked`), "Another job was using it", "Back up again."},
	}
)

// folderApp and theMac are how a fix names what At knows better.
const folderApp, theMac = "the backup folder's app", "the Mac"

// At names, in each job's fix, the app that keeps the backup folder in sync
// ("Proton Drive"; "" when it isn't known) and the computer it is on.
func At(jobs []Job, app, goos string) []Job {
	for i := range jobs {
		jobs[i].Fix = Here(jobs[i].Fix, app, goos)
	}
	return jobs
}

// Here is what to do, with the same two named in it.
func Here(fix, app, goos string) string {
	if app != "" {
		fix = strings.ReplaceAll(fix, folderApp, app)
	}
	if goos != "darwin" {
		fix = strings.ReplaceAll(fix, theMac, "the homelab's computer")
	}
	return fix
}

// Reason is a failed job's why and what to do as one line, for an alert.
func (j Job) Reason() string {
	if j.Why == "" || j.Fix == "" {
		return j.Why
	}
	return j.Why + ". " + j.Fix
}

// Unread are the backup files a failed run says it couldn't read, by name;
// none for another failure.
func Unread(message string) []string {
	if !said[0].has.MatchString(message) {
		return nil
	}
	return fileName.FindAllString(message, -1)
}

// Why is a failed run in a few words and what to do about it. What Duplicati
// said that has no words of its own is kept, on one line and without the
// backup file's name; fix is then empty.
func Why(message string) (why, fix string) {
	for _, s := range said {
		if s.has.MatchString(message) {
			return s.why, s.fix
		}
	}
	line, _, _ := strings.Cut(strings.TrimSpace(ShortProblem(message)), "\n")
	line = strings.TrimSpace(aFile.ReplaceAllString(line, "a backup file"))
	if line == "" {
		return "", ""
	}
	return line, ""
}
