package qbitconf

import (
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
)

// verify checks a password the way qBittorrent does
// (Utils::Password::PBKDF2::verify): base64 salt and key, split on ':',
// PBKDF2-HMAC-SHA512 with 100,000 rounds and a 64-byte key.
func verify(t *testing.T, stored, password string) bool {
	t.Helper()
	salt64, key64, ok := strings.Cut(stored, ":")
	if !ok {
		t.Fatalf("no ':' in %q", stored)
	}
	salt, err1 := base64.StdEncoding.DecodeString(salt64)
	key, err2 := base64.StdEncoding.DecodeString(key64)
	if err1 != nil || err2 != nil || len(salt) != 16 || len(key) != 64 {
		t.Fatalf("salt %d bytes (%v), key %d bytes (%v)", len(salt), err1, len(key), err2)
	}
	got, err := pbkdf2.Key(sha512.New, password, salt, 100000, 64)
	if err != nil {
		t.Fatal(err)
	}
	return string(got) == string(key)
}

func TestFirstConfigSignsInWithThePassword(t *testing.T) {
	data, err := First("admin", "s3cret-pw")
	if err != nil {
		t.Fatal(err)
	}
	conf := string(data)
	m := regexp.MustCompile(`(?m)^WebUI\\Password_PBKDF2="@ByteArray\(([^)]+)\)"$`).FindStringSubmatch(conf)
	if m == nil {
		t.Fatalf("no password line:\n%s", conf)
	}
	if !verify(t, m[1], "s3cret-pw") || verify(t, m[1], "other") {
		t.Fatal("the stored hash doesn't check out as qBittorrent checks it")
	}
	if !Verify(data, "s3cret-pw") || Verify(data, "other") || Verify([]byte("[Preferences]\n"), "") {
		t.Fatal("Verify disagrees")
	}
	// The image's own defaults stay (it copies them only when there's no file).
	for _, want := range []string{`WebUI\Username=admin`, "[LegalNotice]\nAccepted=true", `Downloads\SavePath=/downloads/`, `Downloads\TempPath=/downloads/incomplete/`, `WebUI\ServerDomains=*`, `WebUI\LocalHostAuth=false`} {
		if !strings.Contains(conf, want) {
			t.Errorf("missing %q in:\n%s", want, conf)
		}
	}
	if strings.Contains(conf, "s3cret-pw") {
		t.Fatal("the password itself is in the file")
	}
	again, _ := First("admin", "s3cret-pw")
	if string(again) == conf {
		t.Fatal("two files share a salt")
	}
}

func TestFirstConfigNeedsAPassword(t *testing.T) {
	if _, err := First("admin", ""); err == nil {
		t.Fatal("no error for an empty password")
	}
	if _, err := First("ad\nmin", "pw"); err == nil {
		t.Fatal("no error for a user name that would break the file")
	}
}

// A qBittorrent made before the wizard keeps its own password; SetLogin puts
// the homelab's in its settings file (while it's stopped), changing nothing
// else, and adds the lines when the file has none.
func TestSetLogin(t *testing.T) {
	old := []byte("[BitTorrent]\nSession\\Port=6881\n\n[Preferences]\nDownloads\\SavePath=/downloads/\nWebUI\\Password_PBKDF2=\"@ByteArray(c2FsdA==:a2V5)\"\nWebUI\\Port=8082\nWebUI\\Username=someone\n")
	got, err := SetLogin(old, "admin", "new-pass")
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !Verify(got, "new-pass") || Verify(got, "old") {
		t.Errorf("password not set:\n%s", s)
	}
	for _, keep := range []string{"Session\\Port=6881", "Downloads\\SavePath=/downloads/", "WebUI\\Port=8082", "WebUI\\Username=admin\n"} {
		if !strings.Contains(s, keep) {
			t.Errorf("lost or wrong %q:\n%s", keep, s)
		}
	}
	if strings.Count(s, "Password_PBKDF2") != 1 || strings.Contains(s, "someone") {
		t.Errorf("old login left:\n%s", s)
	}
	// No login lines yet (the image's defaults): added under [Preferences].
	got, err = SetLogin([]byte("[LegalNotice]\nAccepted=true\n\n[Preferences]\nWebUI\\Address=*\n"), "admin", "p")
	if err != nil || !Verify(got, "p") || !strings.Contains(string(got), "[Preferences]\nWebUI\\Address=*\nWebUI\\Username=admin\nWebUI\\Password_PBKDF2=") {
		t.Errorf("added: %v\n%s", err, got)
	}
	if _, err := SetLogin(old, "admin", ""); err == nil {
		t.Error("an empty password was set")
	}
}

// From 5.3 qBittorrent keeps its login under [WebUI] and reads nothing under
// [Preferences]: a password written there changed nothing, yet read as given
// (seen on a real homelab, Dec 27).
func TestSetLoginFrom53(t *testing.T) {
	old, err := SetLogin([]byte("[Preferences]\n"), "admin", "ignored")
	if err != nil {
		t.Fatal(err)
	}
	conf := append([]byte("[Meta]\nMigrationVersion=12\n\n"), old...)
	conf = append(conf, "Downloads\\SavePath=/data/\n\n[WebUI]\nPort=8082\nUsername=someone\nPassword_PBKDF2=\"@ByteArray(c2FsdA==:a2V5)\"\n\n[Zed]\nUsername=kept\n"...)
	if Verify(conf, "ignored") || User(conf) != "someone" {
		t.Errorf("read where qBittorrent no longer looks: user %q", User(conf))
	}
	got, err := SetLogin(conf, "admin", "new-pass")
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !Verify(got, "new-pass") || User(got) != "admin" {
		t.Errorf("not set:\n%s", s)
	}
	if !strings.Contains(s, "[WebUI]\nPort=8082\nUsername=admin\nPassword_PBKDF2=") || !strings.Contains(s, "Downloads\\SavePath=/data/") || !strings.Contains(s, "[Zed]\nUsername=kept") {
		t.Errorf("wrong place, or something else changed:\n%s", s)
	}
	if strings.Count(s, "Password_PBKDF2") != 1 || strings.Contains(s, "someone") {
		t.Errorf("an old login left:\n%s", s)
	}
	// No [WebUI] yet: made. An older version still reads [Preferences].
	if got, err = SetLogin([]byte("[Meta]\nMigrationVersion=11\n"), "admin", "p"); err != nil || !Verify(got, "p") || !strings.Contains(string(got), "[WebUI]\nUsername=admin\n") {
		t.Errorf("made: %v\n%s", err, got)
	}
	if got, err = SetLogin([]byte("[Meta]\nMigrationVersion=10\n"), "admin", "p"); err != nil || !Verify(got, "p") || !strings.Contains(string(got), "[Preferences]\nWebUI\\Username=admin\n") {
		t.Errorf("before 5.3: %v\n%s", err, got)
	}
}
