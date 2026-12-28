//go:build !darwin

package main

// One program that stays is the Mac's (onerow.go): elsewhere the window and the background part are two.

func handOver() bool                          { return false }
func moveApart(bool) error                    { return nil }
func openApp()                                {}
func windowTaken() bool                       { return false }
func rowProgram()                             {}
func rowWindow(*App)                          {}
func rowTray(open func(string), ended func()) {}

// dockIcon is a variable so tests see it.
var dockIcon = func(bool) {}

// A page is ended and loaded again only on a Mac; variables so tests see them.
var (
	endPage  = func(func() bool) {}
	pageBack = func(reload func()) { reload() }
)
