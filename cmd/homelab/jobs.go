package main

import (
	"fmt"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d KB", n/1024)
}

// dockerUsage is what the engine keeps on disk, for people: "images 24.1GB
// (12.3GB unused), build cache 1.1GB (1.1GB unused)".
func dockerUsage(us []docker.Usage) string {
	var parts []string
	for _, u := range us {
		if u.Size == "" || u.Size == "0B" {
			continue
		}
		part := strings.ToLower(u.Type) + " " + u.Size
		if unused := u.Unused(); unused != "" && unused != "0B" {
			part += " (" + unused + " unused)"
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "nothing yet"
	}
	return strings.Join(parts, ", ")
}
