package stream

import (
	"bytes"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/links"
)

// What asks whether a film opens before its link moves here gets the whole file's size and length from this player.
func TestALinkIsSeenToOpenHere(t *testing.T) {
	h := home(t)
	// A Matroska header that says 100 minutes: EBML, then a segment with its info's scale and duration (a float of ms).
	head := []byte{0x1a, 0x45, 0xdf, 0xa3, 0x80, 0x18, 0x53, 0x80, 0x67, 0x93, 0x15, 0x49, 0xa9, 0x66, 0x8e,
		0x2a, 0xd7, 0xb1, 0x83, 0x0f, 0x42, 0x40, 0x44, 0x89, 0x84, 0x4a, 0xb7, 0x1b, 0x00}
	h.data = append(head, bytes.Repeat([]byte{0xec, 0x80}, 1<<20)...)
	v, err := links.Probe(t.Context(), nil, h.base, h.url)
	if err != nil || v.Size != int64(len(h.data)) || v.Minutes != 100 {
		t.Errorf("%+v, %v; want %d bytes, 100 minutes", v, err, len(h.data))
	}
	if _, err := links.Probe(t.Context(), nil, h.base, Address(h.base, hash, film, "another")); err == nil {
		t.Error("an address signed with another secret opens")
	}
}
