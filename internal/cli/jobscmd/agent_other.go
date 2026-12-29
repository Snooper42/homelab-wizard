//go:build !darwin && !windows

package jobscmd

// startTrayHelper: elsewhere the tray starts with the app's own autostart.
func startTrayHelper(string) {}
