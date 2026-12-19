package host

import (
	"context"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

func memory() uint64 {
	n, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	return n
}

// vmStat is the Mac's vm_stat; tests replace it.
var vmStat = func() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/usr/bin/vm_stat").Output()
}

func memoryUsed() uint64 {
	out, err := vmStat()
	if err != nil {
		return 0
	}
	return parseVMStat(out)
}

func booted() time.Time {
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil || tv.Sec <= 0 {
		return time.Time{}
	}
	return time.Unix(tv.Sec, int64(tv.Usec)*1000)
}
