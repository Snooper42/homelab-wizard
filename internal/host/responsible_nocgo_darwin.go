//go:build !cgo

package host

// ResponsibleFor can't be asked without cgo: 0, not known.
func ResponsibleFor(int) int { return 0 }
