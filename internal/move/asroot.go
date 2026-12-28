package move

import (
	"archive/tar"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// AsRoot writes a tar of names, relative to the homelab folder, to w, read by
// one that may read what this account may not.
type AsRoot func(names []string, w io.Writer) error

// addAsRoot packs r.unread as asRoot reads it, and takes out of r.unread what
// came. What is still there did not come, whatever asRoot says of it.
func (r *Result) addAsRoot(tw *tar.Writer, asRoot AsRoot) error {
	take := func(names []string) (linked []string, err error) {
		came, linked, err := r.copyFrom(tw, names, asRoot)
		if err == nil {
			r.unread = slices.DeleteFunc(r.unread, func(n string) bool { return came[n] })
		}
		return linked, err
	}
	for names := range slices.Chunk(slices.Clone(r.unread), 100) { // a command line has an end
		linked, err := take(names)
		if err != nil {
			return err
		}
		// The second name of one file comes as a link to the first, which a
		// bundle doesn't hold. Asked for by itself, it comes whole.
		for _, name := range linked {
			if !slices.Contains(r.unread, name) {
				r.unread = append(r.unread, name)
			}
			if _, err := take([]string{name}); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyFrom copies the tar asRoot makes of names into tw: those names and what
// is in them, nothing else, and only what Pack itself would pack.
func (r *Result) copyFrom(tw *tar.Writer, names []string, asRoot AsRoot) (came map[string]bool, linked []string, err error) {
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := asRoot(names, pw)
		pw.CloseWithError(err) // nil: that was all of it
		done <- err
	}()
	defer func() {
		_ = pr.Close()
		if ran := <-done; err == nil {
			err = ran
		}
	}()
	came = map[string]bool{}
	tr := tar.NewReader(pr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			_, err = io.Copy(io.Discard, pr) // what pads its end, so its writer ends well
			return came, linked, err
		}
		if err != nil {
			return nil, nil, err
		}
		name := path.Clean(h.Name)
		if !slices.ContainsFunc(names, func(n string) bool { return name == n || strings.HasPrefix(name, n+"/") }) {
			return nil, nil, fmt.Errorf("%s was not asked for", h.Name)
		}
		if skip(filepath.FromSlash(name)) {
			continue
		}
		out := &tar.Header{Typeflag: h.Typeflag, Name: name, Mode: h.Mode, Uid: h.Uid, Gid: h.Gid, ModTime: h.ModTime}
		switch h.Typeflag {
		case tar.TypeLink:
			linked = append(linked, name)
			continue
		case tar.TypeDir:
			if came[name] = true; slices.Contains(names, name) {
				continue // packed already: only what is in it could not be read
			}
			out.Name += "/"
		case tar.TypeSymlink:
			out.Linkname = h.Linkname
		case tar.TypeReg:
			out.Size = h.Size
		default:
			continue // sockets and pipes are made again by their apps
		}
		if err := tw.WriteHeader(out); err != nil {
			return nil, nil, err
		}
		if h.Typeflag == tar.TypeReg {
			n, err := io.CopyN(tw, tr, h.Size) // as much as it said, and no less
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", name, err)
			}
			r.Files, r.AsRoot, r.Size = r.Files+1, r.AsRoot+1, r.Size+n
		}
		came[name] = true
	}
}
