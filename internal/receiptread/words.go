package receiptread

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// ErrNoReader is this computer having nothing that reads a picture.
var ErrNoReader = errors.New("this computer can't read pictures")

// one picture is read at a time: it takes every core for a second or two.
var one sync.Mutex

// Words reads a picture's words; tests replace it.
var Words = func(ctx context.Context, picture string) ([]Word, error) {
	if runtime.GOOS == "darwin" {
		return visionWords(ctx, picture)
	}
	return tesseractWords(ctx, picture)
}

// Read reads a photo of a receipt, a file on this computer. A PDF, or a
// picture with no words, gives a Receipt that isn't Read.
func Read(ctx context.Context, picture string) (Receipt, error) {
	if strings.EqualFold(filepath.Ext(picture), ".pdf") {
		return Receipt{}, nil
	}
	one.Lock()
	defer one.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ws, err := Words(ctx, picture)
	if errors.Is(err, ErrNoReader) {
		return Receipt{}, nil
	}
	if err != nil {
		return Receipt{}, err
	}
	return Parse(ws, time.Now()), nil
}

// visionWords asks macOS's own text recognition, through osascript's
// JavaScript, so the CLI needs no cgo.
func visionWords(ctx context.Context, picture string) ([]Word, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", visionJS, picture).Output() // #nosec G204 -- a fixed program; the path is an argument, never code
	if err != nil {
		return nil, errors.New("the picture couldn't be read")
	}
	var ws []Word
	if err := json.Unmarshal(out, &ws); err != nil {
		return nil, errors.New("the picture couldn't be read")
	}
	return ws, nil
}

// Vision measures from the bottom left; Word from the top left. Its level 0
// is the accurate one. A prefix of a word is never "corrected" into another:
// receipts are full of short forms.
const visionJS = `ObjC.import('Foundation'); ObjC.import('Vision');
function run(argv) {
  var req = $.VNRecognizeTextRequest.alloc.init;
  req.recognitionLevel = 0;
  req.usesLanguageCorrection = false;
  var h = $.VNImageRequestHandler.alloc.initWithURLOptions($.NSURL.fileURLWithPath(argv[0]), $.NSDictionary.dictionary);
  if (!h.performRequestsError($.NSArray.arrayWithObject(req), null)) throw new Error('unread');
  var out = [], found = req.results;
  for (var i = 0; i < found.count; i++) {
    var o = found.objectAtIndex(i), c = o.topCandidates(1);
    if (!c.count) continue;
    var a = o.topLeft, b = o.topRight, d = o.bottomLeft, e = o.bottomRight, w = b.x - a.x;
    out.push({ t: ObjC.unwrap(c.objectAtIndex(0).string), x: a.x, y: 1 - (a.y + b.y + d.y + e.y) / 4, w: w, h: a.y - d.y, s: w > 0 ? (a.y - b.y) / w : 0 });
  }
  return JSON.stringify(out);
}`

// tesseractWords asks Tesseract, where it is installed (Linux).
func tesseractWords(ctx context.Context, picture string) ([]Word, error) {
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return nil, ErrNoReader
	}
	// 6: one block of lines, as a receipt is.
	out, err := procattr.Hide(exec.CommandContext(ctx, bin, picture, "stdout", "--psm", "6", "tsv")).Output() // #nosec G204 -- a fixed program; the path is one this app made
	if err != nil {
		return nil, errors.New("the picture couldn't be read")
	}
	return tsvWords(string(out)), nil
}

// tsvWords reads Tesseract's table: a page's row gives the picture's size, a
// word's its place.
func tsvWords(tsv string) []Word {
	var ws []Word
	var pw, ph float64
	for _, l := range strings.Split(tsv, "\n") {
		c := strings.Split(strings.TrimRight(l, "\r"), "\t")
		if len(c) < 12 {
			continue
		}
		n := func(i int) float64 { v, _ := strconv.ParseFloat(c[i], 64); return v }
		if c[0] == "1" {
			pw, ph = n(8), n(9)
		}
		if c[0] != "5" || pw == 0 || ph == 0 || strings.TrimSpace(c[11]) == "" || n(10) < 30 {
			continue
		}
		ws = append(ws, Word{Text: c[11], X: n(6) / pw, Y: (n(7) + n(9)/2) / ph, W: n(8) / pw, H: n(9) / ph})
	}
	return ws
}
