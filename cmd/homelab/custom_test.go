package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

func TestCustomAppLifecycle(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	// The test copy has no docs; give it the folder the generator writes into.
	out, code := homelabCmd(t, root, "", "custom", "add", "whiteboard", "--image", "docker.io/excalidraw/excalidraw:latest", "--port", "80", "--name", "Whiteboard", "--volume", "/data", "--apply")
	if code != 0 || !strings.Contains(out, "added whiteboard") {
		t.Fatalf("add exit %d:\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "custom"); code != 0 || !strings.Contains(out, "whiteboard") {
		t.Fatalf("list exit %d:\n%s", code, out)
	}
	out, code = homelabCmd(t, root, "", "install", "whiteboard", "--apply")
	if code != 0 || !strings.Contains(clitest.ReadCalls(t, calls), "up --detach --no-recreate whiteboard") {
		t.Fatalf("install exit %d:\n%s\n%s", code, out, clitest.ReadCalls(t, calls))
	}
	if out, code := homelabCmd(t, root, "", "custom", "remove", "whiteboard", "--apply"); code != 0 || !strings.Contains(out, "removed whiteboard") {
		t.Fatalf("remove exit %d:\n%s", code, out)
	}
}

// custom add --env-stdin reads your own app's settings as KEY=value lines,
// as the desktop app and the web page send them, off the command line.
func TestCustomAddReadsSettingsFromItsInput(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "DB_PASSWORD=s3cret-pw\n\n# a note\nTZ=Europe/Lisbon\n", "custom", "add", "whiteboard", "--image", "docker.io/excalidraw/excalidraw:latest", "--port", "80", "--env-stdin", "--apply")
	if code != 0 || !strings.Contains(out, "added whiteboard") {
		t.Fatalf("add exit %d:\n%s", code, out)
	}
	data, err := os.ReadFile(filepath.Join(root, "stacks", "custom", "compose.yaml"))
	// The password is kept in .env (rule 5, Security.md N80); the compose file only names it.
	if err != nil || !strings.Contains(string(data), "DB_PASSWORD: ${OWN_WHITEBOARD_DB_PASSWORD}") || strings.Contains(string(data), "s3cret-pw") || !strings.Contains(string(data), "Europe/Lisbon") {
		t.Fatalf("the settings were not kept as they should be: %v\n%s", err, data)
	}
	if env, _ := os.ReadFile(filepath.Join(root, ".env")); !strings.Contains(string(env), "OWN_WHITEBOARD_DB_PASSWORD=s3cret-pw") {
		t.Fatalf("the password is not in .env:\n%s", env)
	}
	if _, code := homelabCmd(t, root, "not a setting\n", "custom", "add", "other", "--image", "docker.io/library/nginx:latest", "--env-stdin", "--apply"); code == 0 {
		t.Error("a line that is no KEY=value was taken")
	}
}
