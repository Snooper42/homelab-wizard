// Command homelab-run starts a scheduled homelab job on Windows without a
// console window. Task Scheduler starts it (a GUI program, built with
// -H=windowsgui, so no window opens), and it runs what the job's .cmd script
// says with no window either, the CLI's output going to the job's log.
// Without it, each run would flash a console window.
//
//	homelab-run <job script.cmd>
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func main() { os.Exit(cli(os.Args[1:])) }

// cli takes the arguments after the program's name.
func cli(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: homelab-run <job script>")
		return 2
	}
	return run(args[0])
}

// run runs the script and returns its exit code, so Task Scheduler's Last
// Result shows the job's own.
func run(script string) int {
	if _, err := os.Stat(script); err != nil {
		fmt.Fprintln(os.Stderr, "homelab-run:", err)
		return 1
	}
	err := start(script)
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	}
	fmt.Fprintln(os.Stderr, "homelab-run:", err)
	return 1
}

// start runs the job and waits for it: its program itself when the script is one homelab wrote, else the script.
func start(script string) error {
	c, logFile, ok := direct(script)
	if !ok {
		return command(script).Run()
	}
	out, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) // #nosec G302 G304 -- the job's log, as the script would make it
	if err != nil {
		return err
	}
	defer out.Close()
	c.Stdout, c.Stderr = out, out
	hide(c)
	return c.Run()
}
