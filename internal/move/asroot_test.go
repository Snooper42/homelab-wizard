package move

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Files this account may not read come from the one that may, with their mode
// and owner, and only those asked for. One that doesn't come leaves no bundle.
func TestPackWith(t *testing.T) {
	src, now := t.TempDir(), time.Now().Truncate(time.Second)
	for _, rel := range []string{".env", "data/appdata/npm/keys.json", "data/appdata/npm/same.json"} {
		write(t, src, rel, "x", now)
	}
	open = func(name string) (*os.File, error) {
		if strings.HasSuffix(name, ".json") {
			return nil, fs.ErrPermission
		}
		return os.Open(name)
	}
	t.Cleanup(func() { open = os.Open })
	const keys, same = "data/appdata/npm/keys.json", "data/appdata/npm/same.json"
	file := func(name, body string) *tar.Header {
		return &tar.Header{Typeflag: tar.TypeReg, Name: "./" + name, Mode: 0o600, Uid: 0, Size: int64(len(body)), ModTime: now, Linkname: body}
	}
	// reads answers as the container does, from what it is given by name; a
	// file asked for beside its twin comes as a link to it.
	reads := func(extra ...*tar.Header) AsRoot {
		return func(names []string, w io.Writer) error {
			tw := tar.NewWriter(w)
			for i, n := range names {
				h := file(n, "secret "+filepath.Base(n))
				if n == same && i > 0 {
					h = &tar.Header{Typeflag: tar.TypeLink, Name: "./" + n, Linkname: "./" + keys}
				}
				extra = append(extra, h)
			}
			for _, h := range extra {
				body := h.Linkname
				if h.Typeflag == tar.TypeReg {
					h.Linkname = ""
				}
				if err := tw.WriteHeader(h); err != nil {
					return err
				}
				if h.Typeflag == tar.TypeReg {
					if _, err := io.WriteString(tw, body); err != nil {
						return err
					}
				}
			}
			extra = nil
			return tw.Close()
		}
	}
	var b bytes.Buffer
	r, err := PackWith(src, Manifest{Made: now}, &b, reads())
	if err != nil || r.Files != 3 || r.AsRoot != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	got := map[string]string{}
	for tr := tar.NewReader(&b); ; {
		h, err := tr.Next()
		if err != nil {
			break
		}
		if body, _ := io.ReadAll(tr); h.Typeflag == tar.TypeReg {
			got[h.Name] = string(body)
		}
		if h.Name == keys && h.FileInfo().Mode().Perm() != 0o600 {
			t.Errorf("%s: %v", h.Name, h.FileInfo().Mode())
		}
	}
	if got[keys] != "secret keys.json" || got[same] != "secret same.json" {
		t.Errorf("packed: %q", got)
	}

	for name, x := range map[string]struct {
		asRoot AsRoot
		want   string
	}{
		"nothing comes":        {func([]string, io.Writer) error { return nil }, keys},
		"the container fails":  {func([]string, io.Writer) error { return errors.New("no such image") }, "no such image"},
		"one is missing":       {func(n []string, w io.Writer) error { return reads()(n[:1], w) }, same},
		"cut short":            {func(n []string, w io.Writer) error { _, _ = w.Write(make([]byte, 100)); return nil }, keys},
		"all came, then fails": {func(n []string, w io.Writer) error { return errors.Join(reads()(n, w), errors.New("exit status 1")) }, "exit status 1"},
		"something else":       {reads(file("../../etc/passwd", "x")), "was not asked for"},
		"the settings":         {reads(file(".env", "x")), "was not asked for"},
	} {
		r, err := PackWith(src, Manifest{Made: now}, io.Discard, x.asRoot)
		if err == nil || !strings.Contains(err.Error(), x.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
}

// A folder it may not look into comes with what is in it.
func TestPackWithAFolder(t *testing.T) {
	r := Result{unread: []string{"data/appdata/ts"}}
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	err := r.addAsRoot(tw, func(names []string, w io.Writer) error {
		in := tar.NewWriter(w)
		for _, h := range []*tar.Header{
			{Typeflag: tar.TypeDir, Name: "./data/appdata/ts/", Mode: 0o700},
			{Typeflag: tar.TypeDir, Name: "./data/appdata/ts/in/", Mode: 0o700},
			{Typeflag: tar.TypeReg, Name: "./data/appdata/ts/in/state", Mode: 0o600},
			{Typeflag: tar.TypeSymlink, Name: "./data/appdata/ts/now", Linkname: "in/state"},
			{Typeflag: tar.TypeFifo, Name: "./data/appdata/ts/pipe"},
		} {
			if err := in.WriteHeader(h); err != nil {
				return err
			}
		}
		return in.Close()
	})
	if err != nil || len(r.unread) != 0 {
		t.Fatalf("%v, still unread %v", err, r.unread)
	}
	_ = tw.Close()
	var names []string
	for tr := tar.NewReader(&b); ; {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names = append(names, h.Name)
	}
	if want := []string{"data/appdata/ts/in/", "data/appdata/ts/in/state", "data/appdata/ts/now"}; !slices.Equal(names, want) {
		t.Errorf("packed %q, want %q", names, want)
	}
}
