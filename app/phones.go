package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// QR is an app's address as a QR code (an SVG data: URL), for opening it
// on a phone with its camera.
func (a *App) QR(address string) (string, error) {
	if !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://") {
		return "", fmt.Errorf("%q is not a web address", address)
	}
	return companion.QRDataURL(address)
}

// Phones lists the phones paired with the phone companion.
func (a *App) Phones() []companion.Phone {
	return companion.NewStore(companion.StorePath(a.root)).Phones()
}

// PhonePairing is a one-time code for a phone, the links that carry it,
// and the first link as a QR code (an image's data: URL).
type PhonePairing struct {
	Code  string   `json:"code"`
	Links []string `json:"links"`
	QR    string   `json:"qr"`
	// WallQR is the first link's QR code for a TV or a wall screen (the
	// link with &kiosk, so nothing is typed onto it): Settings › Phones'
	// Pair a wall screen.
	WallQR string `json:"wallQR"`
	// Off: PHONE_COMPANION=false, so nothing answers the links.
	Off bool `json:"off"`
}

// PairPhone makes a one-time code (it works once, for 10 minutes) for a
// phone named name, allowed to make changes or only to look, and on
// Finances nothing (""), to look ("view"), or to change them ("edit").
func (a *App) PairPhone(name string, canChange bool, finances string) (PhonePairing, error) {
	if !core.IsRoot(a.root) {
		return PhonePairing{}, errors.New("choose the homelab folder in Setup first")
	}
	code, err := companion.NewStore(companion.StorePath(a.root)).NewPairing(name, canChange, finances)
	if err != nil {
		return PhonePairing{}, err
	}
	return a.pairing(code)
}

// PairPerson makes a one-time code for a household member's phone: it is
// theirs from the moment they scan it, with their own apps and their own
// Finances, and never shows the homelab itself.
func (a *App) PairPerson(username string) (PhonePairing, error) {
	who, err := people.Member(a.root, username)
	if err != nil {
		return PhonePairing{}, err
	}
	code, err := companion.NewStore(companion.StorePath(a.root)).NewPersonPairing(who.Username, who.Name)
	if err != nil {
		return PhonePairing{}, err
	}
	return a.pairing(code)
}

// SetPhonePerson gives a phone to a household member, or back to you with
// "". Theirs shows only their own apps and their own Finances.
func (a *App) SetPhonePerson(id, username string) ([]companion.Phone, error) {
	store := companion.NewStore(companion.StorePath(a.root))
	name := ""
	if username != "" {
		who, err := people.Member(a.root, username)
		if err != nil {
			return store.Phones(), err
		}
		name = who.Name
	}
	_, err := store.SetPerson(id, username, name)
	return store.Phones(), err
}

func (a *App) pairing(code string) (PhonePairing, error) {
	var err error
	env := core.Env(a.root)
	lan, _ := domain.LANAddress()
	p := PhonePairing{Code: code, Links: companion.Links(env, lan, code), Off: strings.EqualFold(env["PHONE_COMPANION"], "false")}
	if len(p.Links) > 0 {
		if p.QR, err = companion.QRDataURL(p.Links[0]); err == nil {
			p.WallQR, err = companion.QRDataURL(p.Links[0] + "&kiosk")
		}
	}
	return p, err
}

// SetPhoneCanChange lets a phone start, stop, restart, and back up, or
// makes it read-only again.
func (a *App) SetPhoneCanChange(id string, on bool) ([]companion.Phone, error) {
	store := companion.NewStore(companion.StorePath(a.root))
	_, err := store.SetCanChange(id, on)
	return store.Phones(), err
}

// SetPhoneFinances hides Finances from a phone (""), shows only the money
// card on its Status ("card", for a wall screen), shows them ("view"), or
// lets it change them ("edit").
func (a *App) SetPhoneFinances(id, level string) ([]companion.Phone, error) {
	store := companion.NewStore(companion.StorePath(a.root))
	_, err := store.SetFinances(id, level)
	return store.Phones(), err
}

// SetPhoneUntil ends what a phone may do beyond looking (changes, and
// Finances) in hours from now; 0 keeps it until you change it.
func (a *App) SetPhoneUntil(id string, hours int) ([]companion.Phone, error) {
	store := companion.NewStore(companion.StorePath(a.root))
	var until time.Time
	if hours > 0 {
		until = time.Now().Add(time.Duration(hours) * time.Hour)
	}
	_, err := store.SetUntil(id, until)
	return store.Phones(), err
}

// RemovePhone unpairs a phone: its token stops working at once.
func (a *App) RemovePhone(id string) ([]companion.Phone, error) {
	store := companion.NewStore(companion.StorePath(a.root))
	_, err := store.Remove(id)
	return store.Phones(), err
}
