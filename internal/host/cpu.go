package host

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
)

// CPUUsed is how busy the whole machine's processor is, 0 to 100, as its own
// monitor says it, 0 where it can't be told. Not the apps' alone: Analytics
// said 3.6% while the Mac said 61% (the owner, Dec 20), the apps' containers
// being a small part of what the Mac runs.
func CPUUsed() float64 { return cpuUsed() }

// parsePSCPU adds up ps's %CPU column (one process a line, each counted
// against one core) and gives it as a share of all cores, 0 to 100.
func parsePSCPU(data []byte, cores int) float64 {
	if cores < 1 {
		return 0
	}
	var sum float64
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		f := strings.Fields(strings.ReplaceAll(s.Text(), ",", "."))
		if len(f) == 0 {
			continue
		}
		if n, err := strconv.ParseFloat(f[0], 64); err == nil && n > 0 {
			sum += n
		}
	}
	return clampPercent(sum / float64(cores))
}

// parseProcStat reads Linux's /proc/stat cpu line: the ticks spent busy and
// in all, so two readings give how busy it was between them.
func parseProcStat(data []byte) (busy, total uint64, ok bool) {
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 5 || f[0] != "cpu" {
			continue
		}
		for i, v := range f[1:] {
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			total += n
			if i != 3 && i != 4 { // idle and iowait
				busy += n
			}
		}
		return busy, total, true
	}
	return 0, 0, false
}

func clampPercent(p float64) float64 {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}
