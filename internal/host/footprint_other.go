//go:build !darwin

package host

// readFootprint: on Linux the containers are the computer's own programs,
// and Windows doesn't say; Analytics keeps the apps' sum there.
func readFootprint() *Footprint { return nil }
