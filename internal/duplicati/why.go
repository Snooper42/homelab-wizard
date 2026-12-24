package duplicati

import (
	"regexp"
	"strings"
)

var (
	// aFile is a backup file's own name, which says nothing to a person: '/destination/appdata/duplicati-i10f….dindex.zip.aes'.
	aFile = regexp.MustCompile(`['"]?(/\S*/)?duplicati-[0-9A-Za-z.\-]+['"]?`)
	// said is what Duplicati (or .NET under it) says, and the few words for it.
	said = []struct {
		has *regexp.Regexp
		why string
		fix string
	}{
		{regexp.MustCompile(`(?i)input/output error|timed? ?out|timeout`), "Couldn't read a backup file", "On the Mac, open the backup folder's app and let it finish syncing, then run the job again."},
		{regexp.MustCompile(`(?i)no space left|disk (is )?full|not enough (disk )?space`), "The backup folder is full", "Make room where the backups go, then run the job again."},
		{regexp.MustCompile(`(?i)access to the path .* is denied|permission denied|unauthorizedaccess`), "Not allowed into the backup folder", "Check the backup folder on the Mac, then run the job again."},
		{regexp.MustCompile(`(?i)(folder|directory|path).*(does not exist|not find|missing)|could not find a part of the path`), "The backup folder isn't there", "Open the backup folder's app, or plug its drive in, then run the job again."},
		{regexp.MustCompile(`(?i)files? (that )?(are|is) missing from the remote|missing files|unexpected difference in fileset|extra files|please run repair`), "Its list of files is out of step", "In Duplicati, open the job and press Repair."},
		{regexp.MustCompile(`(?i)hash mismatch`), "A backup file is damaged", "A version may not restore: open the job in Duplicati."},
		{regexp.MustCompile(`(?i)database is locked`), "Another job was using it", "Run the job again."},
	}
)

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
