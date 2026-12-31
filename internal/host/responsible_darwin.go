//go:build cgo

package host

/*
#include <dlfcn.h>
#include <sys/types.h>

// The system's own, in no header: looked up as it runs, so a macOS without it only answers nothing.
static pid_t responsibleFor(pid_t pid) {
	pid_t (*ask)(pid_t) = (pid_t (*)(pid_t))dlsym(RTLD_DEFAULT, "responsibility_get_pid_responsible_for_pid");
	return ask ? ask(pid) : -1;
}
*/
import "C"

// ResponsibleFor is the program a process works for, as Activity Monitor groups them: a window's page runs in a process
// of the system's, whose parent is launchd. 0 where macOS doesn't say.
func ResponsibleFor(pid int) int { return max(int(C.responsibleFor(C.pid_t(pid))), 0) } // #nosec G115 -- a process ID, from ps
