package host

import (
	"context"
	"os/exec"
	"runtime"
	"time"
)

// psCPU lists every process's %CPU, as Activity Monitor's CPU column.
var psCPU = func() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/bin/ps", "-A", "-o", "%cpu=").Output()
}

func cpuUsed() float64 {
	out, err := psCPU()
	if err != nil {
		return 0
	}
	return parsePSCPU(out, runtime.NumCPU())
}
