//go:build !windows

package receiptread

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestTesseractIsAsked(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "tesseract")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n[ \"$1\" = good.jpg ] || exit 1\nprintf '1\\t1\\t0\\t0\\t0\\t0\\t0\\t0\\t100\\t100\\t-1\\t\\n5\\t1\\t1\\t1\\t1\\t1\\t0\\t0\\t50\\t10\\t90\\tHello\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if ws, err := tesseractWords(context.Background(), "good.jpg"); err != nil || len(ws) != 1 || ws[0].Text != "Hello" {
		t.Errorf("%+v %v", ws, err)
	}
	if _, err := tesseractWords(context.Background(), "bad.jpg"); err == nil {
		t.Error("a failed run said nothing")
	}
}
