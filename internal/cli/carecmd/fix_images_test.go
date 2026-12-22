package carecmd

import (
	"path/filepath"
	"testing"
)

func TestImagesPath(t *testing.T) {
	engine, none := t.TempDir(), filepath.Join(t.TempDir(), "none")
	for _, c := range []struct{ system, engine, want string }{
		{"darwin", engine, "/home/sam"}, // a Mac's engine keeps them in the home folder
		{"linux", engine, engine},
		{"linux", none, "/home/sam"}, // a rootless engine
		{"windows", engine, "/home/sam"},
	} {
		if got := imagesPath(c.system, "/home/sam", c.engine); got != c.want {
			t.Errorf("imagesPath(%s, %s) = %s, want %s", c.system, c.engine, got, c.want)
		}
	}
}
