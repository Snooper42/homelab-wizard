package backup

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// inTheCloud asks Foundation whether a folder is kept in a cloud drive
// (FileManager's isUbiquitousItem), through osascript's JavaScript, so the
// CLI needs no cgo. Tests replace it.
var inTheCloud = func(dir string) bool { return askCloud(dir) == "true" }

// askCloud is macOS's answer, "true" or "false", or "" for none.
func askCloud(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", inTheCloudJS)
	c.Env = withCloudPath(dir)
	out, err := c.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

const inTheCloudJS = `ObjC.import('Foundation');
var dir = $.NSProcessInfo.processInfo.environment.objectForKey('` + cloudPathEnv + `');
String(Boolean($.NSFileManager.defaultManager.isUbiquitousItemAtURL($.NSURL.fileURLWithPath(dir))));`

// finderSays reads one of Finder's own switches.
var finderSays = func(key string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "com.apple.finder").Output()
	return err == nil && switchedOn(out, key)
}
