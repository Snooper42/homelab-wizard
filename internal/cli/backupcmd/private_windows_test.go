package backupcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// A folder on a drive everyone may read: what comes back for a check is for this account alone, files made in it later too.
func TestOnlyThisAccountOpensWhatComesBack(t *testing.T) {
	allowed := func(path string) string {
		t.Helper()
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return sd.String()
	}
	const everyone = ";;;WD)"
	drive := t.TempDir()
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(drive, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	night := filepath.Join(drive, "night")
	if err := os.Mkdir(night, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := allowed(night); !strings.Contains(got, everyone) {
		t.Fatalf("the folder should begin open to everyone, as its drive is: %s", got)
	}
	if err := onlyThisAccount(night); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(night, "vaultwarden", "db.sqlite3")
	if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{night, filepath.Dir(file), file} {
		got := allowed(p)
		if strings.Contains(got, everyone) || strings.Count(got, "(") != 3 || !strings.Contains(got, ";;;SY)") || !strings.Contains(got, ";;;BA)") {
			t.Errorf("%s: %s, want this account (%s), Windows and administrators only", filepath.Base(p), got, user.User.Sid)
		}
	}
	if _, err := os.ReadFile(file); err != nil {
		t.Errorf("this account can't read it: %v", err)
	}
	if err := ClearRestore(night); err != nil {
		t.Errorf("or remove it: %v", err)
	}
}
