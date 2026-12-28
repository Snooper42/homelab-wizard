package main

import (
	"os"
	"os/exec"
	"strings"
)

// direct is the program a job script starts, read from the script homelab wrote (schedule.Job.Script): it goes to a
// folder, then runs one program and adds what it prints to a log. Started from here, no Windows command prompt sits
// between the two for as long as the job runs, and a folder with an accent in it is found (cmd.exe reads a script in
// the system's old character set, not UTF-8). Any other script is not taken, and runs as a script.
func direct(script string) (c *exec.Cmd, logFile string, ok bool) {
	data, err := os.ReadFile(script)
	if err != nil {
		return nil, "", false
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\r\n"), "\r\n")
	if len(lines) != 3 || lines[0] != "@echo off" {
		return nil, "", false
	}
	cd, ok1 := words(lines[1])
	run, ok2 := words(lines[2])
	n := len(run)
	if !ok1 || !ok2 || len(cd) != 3 || cd[0] != "cd" || cd[1] != "/d" || n < 4 || run[n-3] != ">>" || run[n-1] != "2>&1" {
		return nil, "", false
	}
	c = exec.Command(run[0], run[1:n-3]...)
	c.Dir = cd[2]
	return c, run[n-2], true
}

// words splits a line as schedule.Job.Script put it together: words with one space between them, a quoted one with
// its quotes doubled, and every % doubled. ok is false for anything it would not have written.
func words(line string) (out []string, ok bool) {
	for {
		var w string
		if strings.HasPrefix(line, `"`) {
			line = line[1:]
			var b strings.Builder
			for {
				i := strings.IndexByte(line, '"')
				if i < 0 {
					return nil, false
				}
				b.WriteString(line[:i])
				line = line[i+1:]
				if !strings.HasPrefix(line, `"`) {
					break
				}
				b.WriteByte('"')
				line = line[1:]
			}
			w = b.String()
			if line != "" && line[0] != ' ' {
				return nil, false
			}
		} else {
			i := strings.IndexByte(line, ' ')
			if i < 0 {
				i = len(line)
			}
			if w, line = line[:i], line[i:]; w == "" || strings.Contains(w, `"`) {
				return nil, false
			}
		}
		if strings.Contains(strings.ReplaceAll(w, "%%", ""), "%") {
			return nil, false // a variable, which only cmd.exe fills in
		}
		out = append(out, strings.ReplaceAll(w, "%%", "%"))
		if line == "" {
			return out, true
		}
		line = line[1:]
	}
}
