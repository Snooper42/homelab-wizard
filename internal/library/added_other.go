//go:build !darwin

package library

import "os"

// addedAt is when a folder last changed: Go gives no date it was made here (added_darwin.go has it).
func addedAt(fi os.FileInfo) int64 { return fi.ModTime().Unix() }
