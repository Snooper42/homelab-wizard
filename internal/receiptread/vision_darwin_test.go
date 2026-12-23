package receiptread

import (
	"context"
	"path/filepath"
	"testing"
)

// macOS's own reader, on a drawn receipt held a little askew: the shop, the
// day, the total, and the things that add up to it.
func TestThisMacReadsAReceipt(t *testing.T) {
	r, err := Read(context.Background(), filepath.Join("testdata", "receipt.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Read || r.Total != 23.60 || r.Day != "2026-12-20" || len(r.Items) != 4 || len(r.Top) == 0 || r.Top[0] != "CORNER MARKET" {
		t.Fatalf("%+v", r)
	}
	if _, err := Read(context.Background(), filepath.Join(t.TempDir(), "none.jpg")); err == nil {
		t.Error("a picture that isn't there was read")
	}
}
