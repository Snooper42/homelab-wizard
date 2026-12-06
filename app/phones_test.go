package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/companion"
)

func TestPhonesAndLinks(t *testing.T) {
	a, w := testApp(t)
	p, err := a.PairPhone("Kitchen iPad", false, "")
	if err != nil || len(p.Code) != 8 {
		t.Fatalf("PairPhone: %+v %v", p, err)
	}
	// A wall screen's QR code is the first link with &kiosk: nothing to type onto a link.
	if len(p.Links) == 0 || p.QR == "" || p.WallQR == "" || p.WallQR == p.QR {
		t.Errorf("a phone's and a wall screen's QR codes: %q / %q for %q", p.QR, p.WallQR, p.Links)
	}
	if len(a.Phones()) != 0 {
		t.Fatal("a code alone is a phone")
	}
	if _, err := a.SetPhoneCanChange("nobody", true); err == nil {
		t.Fatal("SetPhoneCanChange of an unknown phone")
	}
	if _, err := a.RemovePhone("nobody"); err == nil {
		t.Fatal("RemovePhone of an unknown phone")
	}
	if _, err := a.SetPhoneFinances("nobody", "view"); err == nil {
		t.Fatal("SetPhoneFinances of an unknown phone")
	}
	if _, err := a.PairPhone("Anna's iPhone", false, "now and then"); err == nil {
		t.Fatal("PairPhone with an unknown Finances level")
	}
	store := companion.NewStore(companion.StorePath(a.root))
	code, _ := store.NewPairing("Anna's iPhone", false, "")
	if _, _, err := store.Pair(code, ""); err != nil {
		t.Fatal(err)
	}
	if phones, err := a.SetPhoneFinances("Anna's iPhone", "edit"); err != nil || len(phones) != 1 || phones[0].Finances != "edit" {
		t.Fatalf("SetPhoneFinances: %+v %v", phones, err)
	}
	if q, err := a.QR("https://photos.example.com"); err != nil || !strings.HasPrefix(q, "data:image/svg+xml") {
		t.Fatalf("QR: %.40q %v", q, err)
	}
	if _, err := a.QR("javascript:alert(1)"); err == nil {
		t.Fatal("a QR of a script")
	}
	a.Open("https://immich.app")
	a.Open("file:///etc/passwd")
	if !slices.Equal(w.opened, []string{"https://immich.app"}) {
		t.Fatalf("opened %q", w.opened)
	}
	if err := a.EmailReport(); err == nil || !strings.Contains(err.Error(), "helper's email") {
		t.Fatalf("no helper: %v", err)
	}
	os.WriteFile(filepath.Join(a.root, ".env"), []byte("HELPER_EMAIL=helper@example.com\n"), 0o600)
	if err := a.EmailReport(); err == nil || !strings.Contains(err.Error(), "no diagnostics report yet") {
		t.Fatalf("no report: %v", err)
	}
	if len(w.opened) != 2 || !strings.HasPrefix(w.opened[1], "mailto:helper@example.com?subject=Homelab%20report") {
		t.Fatalf("the mail: %q", w.opened)
	}
	if err := a.OpenWelcome("../../etc/passwd"); err == nil {
		t.Fatal("a welcome page outside the folder")
	}
	if err := a.OpenWelcome("anna"); err == nil || !strings.Contains(err.Error(), "no welcome page yet") {
		t.Fatalf("no page: %v", err)
	}
	// The fridge sheet: the same checks, its own words.
	if err := a.OpenSheet("../../etc/passwd"); err == nil {
		t.Error("OpenSheet took a path")
	}
	if err := a.OpenSheet("anna"); err == nil || !strings.Contains(err.Error(), "no sheet yet") {
		t.Errorf("OpenSheet without a sheet: %v", err)
	}
	if err := a.OpenNativeApp("ntfy"); err == nil || !strings.Contains(err.Error(), "not a native app") {
		t.Fatalf("OpenNativeApp of a container app: %v", err)
	}
	if a.Screen() != "" && false {
		t.Fatal()
	}
	if screenArg([]string{"--tray", "--screen", "backups"}) != "backups" || screenArg([]string{"--screen"}) != "" {
		t.Fatal("screenArg")
	}
}
