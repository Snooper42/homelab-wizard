//go:build !darwin

package main

// titleSetting: Windows and Linux draw their own title bar, so the page never asks there.
var titleSetting = func() string { return "" }
