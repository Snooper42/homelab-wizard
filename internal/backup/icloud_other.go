//go:build !darwin

package backup

// Only a Mac keeps plain folders in the cloud; variables, so tests can be one.
var (
	inTheCloud = func(string) bool { return false }
	finderSays = func(string) bool { return false }
)
