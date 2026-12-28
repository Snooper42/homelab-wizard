package cli_test

import (
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli"
)

func TestRedact(t *testing.T) {
	secrets := map[string]string{"NPM_API_PASSWORD": "hunter2-long", "TUNNEL_TOKEN": "eyJhIjoiYWNjdCIsInQiOiJ0dW4tMSJ9"}
	in := strings.Join([]string{
		"password hunter2-long in a log",
		"token eyJhIjoiYWNjdCIsInQiOiJ0dW4tMSJ9",
		"other jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjMifQ.abc_def",
		"ntfy tk_AbCdEf123456789 and ?auth=QmVhcmVyIHRrX2FiY2RlZg",
		"Authorization: Bearer abcdefghijklmnop",
		"ping https://hc-ping.com/1234abcd-5678-90ef",
		"db postgres://immich:s3cret@db:5432/immich",
		"plain words stay",
	}, "\n")
	out := cli.Redact(in, secrets)
	for _, leak := range []string{"hunter2-long", "eyJhIjoi", "eyJhbGci", "tk_AbCdEf", "QmVhcmVy", "abcdefghijklmnop", "1234abcd", "s3cret"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked:\n%s", leak, out)
		}
	}
	for _, keep := range []string{"[redacted NPM_API_PASSWORD]", "[redacted TUNNEL_TOKEN]", "Bearer [redacted]", "hc-ping.com/[redacted]", "postgres://[redacted]db:5432", "auth=[redacted]", "plain words stay"} {
		if !strings.Contains(out, keep) {
			t.Errorf("want %q in:\n%s", keep, out)
		}
	}
}

// A streamed link plays for whoever holds its signature; a search's ?s= is no secret.
func TestRedactALinksSignature(t *testing.T) {
	sig := strings.Repeat("ab12", 16)
	got := cli.Redact("/stream/aaaa/1/Film.mkv?s="+sig+"&n=/Film.mkv", nil)
	if want := "/stream/aaaa/1/Film.mkv?s=[redacted]&n=/Film.mkv"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := cli.Redact("/search?s=face", nil); got != "/search?s=face" {
		t.Errorf("a search was hidden: %s", got)
	}
}
