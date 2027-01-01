package settings

import (
	"bufio"
	"os"
	"regexp"
	"testing"
)

// No two apps are given the same port: both installed, the second would have none.
func TestNoTwoAppsShareAPort(t *testing.T) {
	f, err := os.Open("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	port := regexp.MustCompile(`^#? ?([A-Z0-9_]+_PORT)=(\d+)\s*$`)
	has := map[string]string{}
	for s := bufio.NewScanner(f); s.Scan(); {
		m := port.FindStringSubmatch(s.Text())
		if m == nil || m[1] == "KINDLE_SMTP_PORT" { // a mail server's, elsewhere
			continue
		}
		if other, taken := has[m[2]]; taken {
			t.Errorf("%s and %s are both %s", other, m[1], m[2])
		}
		has[m[2]] = m[1]
	}
	if len(has) < 50 {
		t.Errorf("only %d ports found", len(has))
	}
}
