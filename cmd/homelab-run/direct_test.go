package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/schedule"
)

// The script homelab writes for a job is started as its program, with each word as it was: spaces, quotes, percent
// signs and accents too.
func TestTheJobsOwnScriptStartsItsProgram(t *testing.T) {
	for _, root := range []string{"/srv/homelab", "/Users/José Núñez/Home & lab (100%)", `/odd "name"/%PATH%`} {
		job := schedule.Job{Label: "com.homelab.agent", Args: []string{"agent", "", "two words"}}
		bin, logs := filepath.Join(root, "bin", "homelab"), filepath.Join(root, "logs")
		script := filepath.Join(t.TempDir(), "job.cmd")
		if err := os.WriteFile(script, job.Script(bin, root, logs), 0o644); err != nil {
			t.Fatal(err)
		}
		c, log, ok := direct(script)
		if !ok {
			t.Fatalf("%s: homelab's own script is not taken:\n%s", root, job.Script(bin, root, logs))
		}
		want := []string{bin, "--root", root, "--no-color", "agent", "", "two words"}
		if !reflect.DeepEqual(c.Args, want) || c.Dir != root || log != filepath.Join(logs, "agent.log") {
			t.Errorf("%q in %q to %q", c.Args, c.Dir, log)
		}
	}
}

// Anything homelab did not write is left to the system's own shell.
func TestAnotherScriptIsNotTaken(t *testing.T) {
	const head = "@echo off\r\ncd /d C:\\x\r\n"
	for name, s := range map[string]string{
		"a variable":     head + "%BIN% agent >> C:\\log 2>&1\r\n",
		"no log":         head + "homelab agent\r\n",
		"a line more":    head + "homelab agent >> C:\\log 2>&1\r\npause\r\n",
		"an open quote":  head + "\"homelab agent >> C:\\log 2>&1\r\n",
		"a quote inside": head + "home\"lab\" agent >> C:\\log 2>&1\r\n",
		"glued words":    head + "\"home\"lab agent >> C:\\log 2>&1\r\n",
		"two spaces":     head + "homelab  agent >> C:\\log 2>&1\r\n",
		"another start":  strings.Replace(head, "cd /d", "pushd", 1) + "homelab agent >> C:\\log 2>&1\r\n",
	} {
		script := filepath.Join(t.TempDir(), "job.cmd")
		if err := os.WriteFile(script, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		if c, _, ok := direct(script); ok {
			t.Errorf("%s: taken as %q", name, c.Args)
		}
	}
	if _, _, ok := direct(filepath.Join(t.TempDir(), "missing.cmd")); ok {
		t.Error("a script that is not there was taken")
	}
}

// The program really runs from the script's folder, its output is added to the log, and its exit code comes back.
// The program is this test itself.
func TestTheProgramRunsAndIsLogged(t *testing.T) {
	if os.Getenv("HOMELAB_RUN_CHILD") == "1" {
		dir, _ := os.Getwd()
		os.Stdout.WriteString("ran in " + filepath.Base(dir) + "\n")
		os.Stderr.WriteString("and said why\n")
		os.Exit(3)
	}
	t.Setenv("HOMELAB_RUN_CHILD", "1")
	root := filepath.Join(t.TempDir(), "José's lab")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "job.log")
	if err := os.WriteFile(log, []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	q := func(s string) string { return `"` + strings.ReplaceAll(s, "%", "%%") + `"` }
	script := filepath.Join(root, "job.cmd")
	body := "@echo off\r\ncd /d " + q(root) + "\r\n" + q(os.Args[0]) + " -test.run=TestTheProgramRunsAndIsLogged >> " + q(log) + " 2>&1\r\n"
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := cli([]string{script}); got != 3 {
		t.Errorf("exit %d, want the program's own 3", got)
	}
	data, _ := os.ReadFile(log)
	if want := "before\nran in José's lab\nand said why\n"; string(data) != want {
		t.Errorf("the log is %q, want %q", data, want)
	}
	// A log that can't be opened is an error, not a run nobody can read about.
	if err := os.WriteFile(script, []byte(strings.Replace(body, q(log), q(filepath.Join(root, "gone", "job.log")), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := cli([]string{script}); got != 1 {
		t.Errorf("with no log to write: exit %d, want 1", got)
	}
}
