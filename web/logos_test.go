package web

import (
	"image"
	"image/png"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every app's logo is the same size in its square (the owner, Dec 4: "make every single logo fill up its square
// with a high res logo. so don't fill it entirely", and by pop-up, about 80% for every one): at least 512 px, its
// drawing's longer side 80% of the square, ±3, centred. web/logos.py makes them; this measures what it made, the
// way it measures: a pixel is the drawing when it differs from the square's corner by more than 24 in a channel.
func TestEveryLogoFillsAbout80PercentOfItsSquare(t *testing.T) {
	logos, err := fs.Glob(Files(), "applogos/*.png")
	if err != nil || len(logos) < 70 {
		t.Fatalf("logos: %d, %v", len(logos), err)
	}
	for _, name := range logos {
		f, err := Files().Open(name)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b := img.Bounds()
		if b.Dx() != b.Dy() || b.Dx() < 512 {
			t.Errorf("%s: %dx%d, want a square of at least 512 px", name, b.Dx(), b.Dy())
			continue
		}
		box := drawn(img)
		if box.Empty() {
			t.Errorf("%s: nothing drawn", name)
			continue
		}
		size := float64(b.Dx())
		fill := float64(max(box.Dx(), box.Dy())) / size
		if fill < 0.77 || fill > 0.83 {
			t.Errorf("%s: its drawing fills %.0f%% of the square, want 80%% ±3", name, fill*100)
		}
		// Centred: the margins either side within 2% of the square.
		left, right := box.Min.X-b.Min.X, b.Max.X-box.Max.X
		top, bottom := box.Min.Y-b.Min.Y, b.Max.Y-box.Max.Y
		if abs(left-right) > int(size*0.02) || abs(top-bottom) > int(size*0.02) {
			t.Errorf("%s: off centre (margins %d/%d, %d/%d)", name, left, right, top, bottom)
		}
	}
}

// drawn is the box of the pixels that differ from the top-left corner's colour by more than 24 in a channel.
func drawn(img image.Image) image.Rectangle {
	b := img.Bounds()
	r0, g0, b0, _ := img.At(b.Min.X, b.Min.Y).RGBA()
	box := image.Rectangle{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if diff(r, r0) > 24 || diff(g, g0) > 24 || diff(bl, b0) > 24 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

func diff(a, b uint32) int { return abs(int(a>>8) - int(b>>8)) }

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// The pages ask only for the logos listed in appLogos.ts: each listed one is there, and each there is listed. The
// proxy that keeps Docker's socket from the apps has Docker's, the one app that showed a letter.
func TestTheLogoListIsTheLogosShipped(t *testing.T) {
	src, err := os.ReadFile("src/status/appLogos.ts")
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, m := range regexp.MustCompile(`'([a-z0-9-]+)'`).FindAllStringSubmatch(string(src), -1) {
		listed = append(listed, m[1])
	}
	logos, _ := fs.Glob(Files(), "applogos/*.png")
	var shipped []string
	for _, l := range logos {
		shipped = append(shipped, strings.TrimSuffix(strings.TrimPrefix(l, "applogos/"), ".png"))
	}
	slices.Sort(listed)
	slices.Sort(shipped)
	if !slices.Equal(listed, shipped) {
		t.Fatalf("appLogos.ts lists %v\nweb/dist/applogos has %v", listed, shipped)
	}
	if !slices.Contains(shipped, "docker-socket-proxy") {
		t.Error("docker-socket-proxy has no logo")
	}
}

// Each logo has its smaller copies (web/logos.py's SMALLER), square and of their size, so AppMark's srcset finds
// them: a page drawing a mark at 34 or 88 pt decodes a 96 or 192 px picture, not a 512 px one (a megabyte each).
func TestEveryLogoHasItsSmallerCopies(t *testing.T) {
	logos, err := fs.Glob(Files(), "applogos/*.png")
	if err != nil || len(logos) < 70 {
		t.Fatalf("logos: %d, %v", len(logos), err)
	}
	for _, name := range logos {
		for _, size := range []int{96, 192} {
			small := strings.Replace(name, "applogos/", "applogos/"+strconv.Itoa(size)+"/", 1)
			f, err := Files().Open(small)
			if err != nil {
				t.Errorf("%s: no %d px copy (python3 web/logos.py --sizes)", name, size)
				continue
			}
			c, err := png.DecodeConfig(f)
			f.Close()
			if err != nil || c.Width != size || c.Height != size {
				t.Errorf("%s: %dx%d (%v), want %d px square", small, c.Width, c.Height, err, size)
			}
		}
	}
	// And no copy is left of a logo that's gone.
	for _, size := range []string{"96", "192"} {
		copies, _ := fs.Glob(Files(), "applogos/"+size+"/*.png")
		for _, c := range copies {
			if !slices.Contains(logos, strings.Replace(c, "applogos/"+size+"/", "applogos/", 1)) {
				t.Errorf("%s: a copy of no logo", c)
			}
		}
	}
}
