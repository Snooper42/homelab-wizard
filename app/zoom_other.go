//go:build !darwin

package main

// Windows and Linux: their maximise button fills the screen, as it does for every app there.
func zoomHooks()  {}
func zoomButton() {}
