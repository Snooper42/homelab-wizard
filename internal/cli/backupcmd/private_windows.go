package backupcmd

import "golang.org/x/sys/windows"

// onlyThisAccount lets no other account of this computer open dir, or what is
// made in it: this account, Windows itself and administrators only. Windows
// has no 0700, and a homelab outside the account's own profile (on another
// drive) passes on that drive's permissions, which let everyone signed in
// read.
func onlyThisAccount(dir string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	// P: nothing from the folder above. OICI: for every file and folder in it.
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	allowed, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, allowed, nil)
}
