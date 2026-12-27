package main

import "github.com/Snooper42/homelab-wizard/internal/cli/homelabcmd"

// The commands as the tests here run them (internal/cli/homelabcmd).
type homelab = homelabcmd.Homelab

var (
	newHomelab = homelabcmd.New
	run        = homelabcmd.Run
)
