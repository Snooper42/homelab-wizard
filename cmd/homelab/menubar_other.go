//go:build !(darwin && menubar)

package main

import "context"

// around runs a command as it is: the menu bar item is a program of its own (menubar_darwin.go).
func around(_ context.Context, _ context.CancelFunc, _ []string, command func() int) int {
	return command()
}
