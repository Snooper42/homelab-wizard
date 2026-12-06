package cli

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// DigestTopic is where the weekly summary goes: the topic the watchdog
// reports the homelab's health to, so no new subscription is needed.
const DigestTopic = "tunnel-watchdog"

// NoteSent saves the note that a message went out, whole: one read
// half-written says not sent, and the message would go again. One that
// can't be saved is said, since the next night sends it again.
func (h *Homelab) NoteSent(path, what string, note any) {
	data, _ := json.Marshal(note)
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		err = lockedfile.Write(path, data, 0o600)
	}
	if err != nil {
		h.UI.Warn("couldn't note that %s went out (%v): it may be sent again", what, err)
	}
}
