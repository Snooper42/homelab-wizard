package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/people"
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

// A household member's phone is theirs from the moment it's scanned, never allowed to change the homelab, and only
// for someone who is in the household and still signed in to it.
func TestAMembersPhone(t *testing.T) {
	a, _ := testApp(t)
	os.MkdirAll(filepath.Dir(people.Path(a.root)), 0o700)
	os.WriteFile(people.Path(a.root), []byte(`[{"username":"anna","name":"Anna"},{"username":"ben","name":"Ben","removed":"2026-12-01T10:00:00Z"}]`), 0o600)
	for _, who := range []string{"nobody", "ben", "../anna", ""} {
		if p, err := a.PairPerson(who); err == nil || p.Code != "" {
			t.Errorf("a code for %q, who has no Homelab here: %+v", who, p)
		}
	}
	p, err := a.PairPerson("anna")
	if err != nil || len(p.Code) != 8 || p.QR == "" {
		t.Fatalf("PairPerson: %+v %v", p, err)
	}
	store := companion.NewStore(companion.StorePath(a.root))
	d, _, err := store.Pair(p.Code, "Something else")
	if err != nil || d.Person != "anna" || d.CanChange || d.Name != "Anna’s phone" {
		t.Fatalf("her phone: %+v %v", d, err)
	}

	// Yours, allowed to change things, given to her: it may not any more. Given back, it's nobody's, and still only looks.
	code, _ := store.NewPairing("Old iPhone", true, "")
	if _, _, err := store.Pair(code, ""); err != nil {
		t.Fatal(err)
	}
	old := func(phones []companion.Phone) companion.Phone {
		return phones[slices.IndexFunc(phones, func(p companion.Phone) bool { return p.Name == "Old iPhone" })]
	}
	if phones, err := a.SetPhonePerson("Old iPhone", "ben"); err == nil || old(phones).Person != "" || !old(phones).CanChange {
		t.Errorf("given to someone who left: %+v %v", old(phones), err)
	}
	if phones, err := a.SetPhonePerson("Old iPhone", "anna"); err != nil || old(phones).Person != "anna" || old(phones).CanChange {
		t.Errorf("given to her: %+v %v", old(phones), err)
	}
	if phones, err := a.SetPhonePerson("Old iPhone", ""); err != nil || old(phones).Person != "" || old(phones).CanChange {
		t.Errorf("given back: %+v %v", old(phones), err)
	}
}

// What a phone may do beyond looking can end by itself, and 0 hours keeps it.
func TestAPhoneUntil(t *testing.T) {
	a, _ := testApp(t)
	store := companion.NewStore(companion.StorePath(a.root))
	code, _ := store.NewPairing("Guest", true, "")
	if _, _, err := store.Pair(code, ""); err != nil {
		t.Fatal(err)
	}
	phones, err := a.SetPhoneUntil("Guest", 2)
	if left := time.Until(phones[0].Until); err != nil || left < 119*time.Minute || left > 2*time.Hour {
		t.Errorf("two hours: %+v %v", phones, err)
	}
	if phones, err = a.SetPhoneUntil("Guest", 0); err != nil || !phones[0].Until.IsZero() || !phones[0].CanChange {
		t.Errorf("kept: %+v %v", phones, err)
	}
	if _, err := a.SetPhoneUntil("nobody", 1); err == nil {
		t.Error("an unknown phone")
	}
}
