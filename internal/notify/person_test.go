package notify

import (
	"regexp"
	"testing"
)

// Every username the homelab makes gets a topic, user and key ntfy and .env take, and none is another's.
func TestAPersonsTopicIsTheirOwn(t *testing.T) {
	topic, key := regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`), regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	seen := map[string]string{}
	for _, u := range []string{"sam", "sam.b", "sam-b", "sam_b", "samb", "a234567890123456789012345678901234567890123456789012345678901234", "x"} {
		if !topic.MatchString(PersonTopic(u)) || !topic.MatchString(PersonUser(u)) || !key.MatchString(PersonKey(u)) {
			t.Errorf("%s: %s, %s, %s", u, PersonTopic(u), PersonUser(u), PersonKey(u))
		}
		for _, made := range []string{PersonTopic(u), PersonUser(u), PersonKey(u)} {
			if was, ok := seen[made]; ok {
				t.Errorf("%s and %s share %s", was, u, made)
			}
			seen[made] = u
		}
	}
}
