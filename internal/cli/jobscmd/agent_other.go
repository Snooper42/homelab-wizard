//go:build !darwin

package jobscmd

// startTrayHelper: elsewhere the tray starts with the app's own autostart.
func startTrayHelper(string) {}
