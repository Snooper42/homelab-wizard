// Command stays is a job that goes on while its app is replaced: it says which build it is, and ends, as one that gave
// up, when it is asked to. TestAJobGoesOnThroughAnUpdateForReal.
package main

import (
	"bytes"
	"compress/flate"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"
)

var build = "none"

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, build, " ", os.Getpid()) })
	// Code nothing has run yet: it is read from the program's file only now, moved aside or deleted.
	http.HandleFunc("/cold", func(w http.ResponseWriter, _ *http.Request) {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 64, 64)), nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		z, _ := flate.NewWriter(&b, 9)
		_, _ = z.Write(b.Bytes())
		_ = z.Close()
		_, _ = io.WriteString(w, regexp.MustCompile(`x{0,9}y+?`).ReplaceAllString("cold", "")+" ok")
	})
	http.HandleFunc("/end", func(http.ResponseWriter, *http.Request) {
		go func() { time.Sleep(200 * time.Millisecond); os.Exit(3) }()
	})
	srv := &http.Server{Addr: os.Args[len(os.Args)-1], ReadHeaderTimeout: 10 * time.Second}
	fmt.Fprintln(os.Stderr, srv.ListenAndServe())
	os.Exit(1)
}
