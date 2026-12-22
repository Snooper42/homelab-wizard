package notify

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var plainName = regexp.MustCompile(`^[a-z0-9]{1,40}$`)

// personID is a household member's username as a topic, an ntfy user and a
// key in .env can all spell it: itself, or for one with a dot or a dash, a
// short hash of it, so that no two people share one.
func personID(username string) string {
	if plainName.MatchString(username) {
		return username
	}
	sum := sha256.Sum256([]byte(username))
	return "x-" + hex.EncodeToString(sum[:8])
}

// PersonTopic is where a member's own Finances reminders go, which only
// they (and the publisher) have access to.
func PersonTopic(username string) string { return "finances-" + personID(username) }

// PersonUser is the ntfy account a member's phone reads their topic with.
func PersonUser(username string) string { return "person-" + personID(username) }

// PersonKey is where in .env that account's password is kept.
func PersonKey(username string) string {
	return "NTFY_PASSWORD_" + strings.ToUpper(strings.ReplaceAll(personID(username), "-", "_"))
}
