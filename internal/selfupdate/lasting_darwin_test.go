//go:build forreal

package selfupdate

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// madeSigner is scripts/signing-cert.sh's certificate in a keychain of the test's own, by the name codesign takes.
func madeSigner(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("bash", "../../scripts/signing-cert.sh", "--into", dir)
	secret := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	p12, err := base64.StdEncoding.DecodeString(secret("MACOS_CERT_P12"))
	if err != nil {
		t.Fatal(err)
	}
	cert, kc := filepath.Join(dir, "cert.p12"), filepath.Join(dir, "build.keychain-db")
	if err := os.WriteFile(cert, p12, 0o600); err != nil {
		t.Fatal(err)
	}
	// The keychains searched, put back after.
	var before []string
	for _, l := range strings.Split(run("security", "list-keychains", "-d", "user"), "\n") {
		if l = strings.Trim(strings.TrimSpace(l), `"`); l != "" {
			before = append(before, l)
		}
	}
	run("security", "create-keychain", "-p", "made-up", kc)
	t.Cleanup(func() {
		exec.Command("security", append([]string{"list-keychains", "-d", "user", "-s"}, before...)...).Run()
		exec.Command("security", "delete-keychain", kc).Run()
	})
	run("security", "unlock-keychain", "-p", "made-up", kc)
	run("security", "import", cert, "-k", kc, "-P", secret("MACOS_CERT_PASSWORD"), "-T", "/usr/bin/codesign")
	run("security", "set-key-partition-list", "-S", "apple-tool:,apple:,codesign:", "-s", "-k", "made-up", kc)
	run("security", append([]string{"list-keychains", "-d", "user", "-s", kc}, before...)...)
	return secret("MACOS_SIGN_IDENTITY")
}

// scripts/signing-cert.sh's certificate, used as release.yml uses it, on two
// builds of one app: both have the same signer, so macOS takes the second for
// the first and keeps what was allowed. Signed ad hoc, as without it, neither
// has a lasting one. codesign itself checks the second build against the
// requirement macOS remembers of the first.
func TestTheSigningCertificateLastsForReal(t *testing.T) {
	ctx, signer := context.Background(), madeSigner(t)
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	build := func(program, signer string) string {
		app := filepath.Join(t.TempDir(), "Homelab Wizard.app")
		if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
			t.Fatal(err)
		}
		run("cp", program, filepath.Join(app, "Contents", "MacOS", "app"))
		plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>test.example.wizard</string><key>CFBundleExecutable</key><string>app</string></dict></plist>`
		if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
			t.Fatal(err)
		}
		run("codesign", "--force", "--sign", signer, app)
		return app
	}
	one, two := build("/bin/echo", signer), build("/bin/cat", signer)
	req := requirementOf(ctx, one)
	if req == "" || req != requirementOf(ctx, two) {
		t.Fatalf("two builds, two signers: %q and %q", req, requirementOf(ctx, two))
	}
	run("codesign", "--verify", "-R="+req, two)
	if (Installed{Kind: KindMac, Path: one}).ForgetsDrives(ctx) {
		t.Error("a build with a lasting signature still says the drives are asked about again")
	}
	if err := keepsSigner(ctx, one, two); err != nil {
		t.Errorf("an update by the same signer is refused: %v", err)
	}
	adhoc := build("/bin/echo", "-")
	if !(Installed{Kind: KindMac, Path: adhoc}).ForgetsDrives(ctx) {
		t.Error("an ad hoc build is said to keep the drives")
	}
	if err := keepsSigner(ctx, adhoc, one); err != nil {
		t.Errorf("the first signed update is refused: %v", err)
	}
}
