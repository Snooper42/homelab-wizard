package host

import (
	"context"
	"os/exec"
	"time"
)

// readFootprint asks the Mac's own ps and top: top's MEM is Activity
// Monitor's Memory, which ps's figures aren't, and it may read every process.
func readFootprint() *Footprint {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ps, err := exec.CommandContext(ctx, "/bin/ps", "-A", "-ww", "-o", "pid=,ppid=,comm=").Output()
	if err != nil {
		return nil
	}
	top, err := exec.CommandContext(ctx, "/usr/bin/top", "-l", "1", "-stats", "pid,mem").Output()
	if err != nil {
		return nil
	}
	return addFootprint(parseProcesses(ps), parseTopMem(top), ResponsibleFor)
}
