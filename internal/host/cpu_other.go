//go:build !linux && !darwin

package host

func cpuUsed() float64 { return 0 }
