//go:build !darwin

package main

// purgeable is macOS's alone: elsewhere the free space is all there is.
func purgeable(string, uint64) uint64 { return 0 }
