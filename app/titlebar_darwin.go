package main

import "os/exec"

// titleSetting is what a double-click on a title bar does on this Mac ("" when never picked).
var titleSetting = func() string {
	out, err := exec.Command("defaults", "read", "-g", "AppleActionOnDoubleClick").Output()
	if err != nil {
		return ""
	}
	return string(out)
}
