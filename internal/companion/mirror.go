package companion

import (
	"bytes"
	"html"
	"slices"
)

// The mirror: Homelab Wizard on another computer, showing the homelab's
// computer (the host) 1:1 and running no homelab of its own. Each of the
// desktop app's methods is one of three: served (homelab serve answers it
// for the mirror as for a phone), OnTheMirror (the mirror's own window does
// it, on the computer it runs on), or OnlyOnHost (it needs someone at the
// host: the mirror says "Only on the Mac" and the server refuses it).
// cmd/homelab's TestEveryAppMethodIsServedOrHostOnly fails on a method that
// is none of them.

// OnTheMirror are the desktop app's methods that act on the computer the
// window is on, never the host: its own look, Dock count, browser, menu bar
// item, app menu, own updates (with no homelab there, only the app's own
// build), a file saved there, and the mirror's own pairing.
var OnTheMirror = []string{
	"Appearance", "SetAppearance", "SetAttention", "Open",
	"TrayAtLogin", "SetTrayAtLogin", "MenuEntry", "SetMenuEntry",
	"PendingAppUpdate", "SetInstallOnQuit", "InstallAppUpdate", "ClearUpdated",
	"UpdateState", "LookForUpdates", "UpdateNow",
	"ExportFinances", "ChooseRoot", "CreateHomelab",
	"MirrorState", "MirrorFind", "MirrorPair", "MirrorForget", "MirrorCall",
}

// OnlyOnHost are the desktop app's methods that need someone at the host:
// its own folder pickers and file manager, its runtime and native apps,
// what runs in its background, taking the homelab off it or moving it
// (rule 6: never remotely), the homelab files' upgrade, a setup step's own
// commands (some ask for the host's password), Finances' print (a page the
// host's browser prints; Finances is frozen until its section), and Library's Tidy Up (Lane B
// serves it next).
var OnlyOnHost = []string{
	"ChooseFolder", "Move", "Uninstall", "UninstallPlan",
	"StartRuntime", "OpenNativeApp", "RevealReport", "EmailReport", "Background", "Health",
	"UpgradeCheck",
	"RunSetup", "RunSetupChoice",
	"PrintFinances", "FinancesBank", "FinancesConnectBank", "FinancesReadBank", "FinancesTurnOffBank",
	"TidyChooseFiles", "TidyCover", "TidyDrives", "TidyFindAlbums", "TidyFindTitles", "TidyLock",
	"TidyPickFolder", "TidyPickMediaFolder", "TidyPlace", "TidyReveal", "TidyReview", "TidyRun",
	"TidySetInbox", "TidySetMediaRoot", "TidySetPace", "TidyStaged", "TidyStop", "TidyStopElsewhere",
	"TidyUnstage", "TidyUp",
}

// BonjourType is the Bonjour service homelab serve registers on the home
// Wi-Fi (the system's own dns-sd or Avahi) for a mirror to find it by name.
// Its TXT says the version (v=) and the https address (secure=), where the
// mirror pairs: changes from another computer need it, as from a phone.
const BonjourType = "_homelab-wizard._tcp"

// HostOnly is what the server and the mirror say of a method in OnlyOnHost.
const HostOnly = "Only on the Mac"

// IsHostOnly is whether a method needs someone at the host.
func IsHostOnly(method string) bool { return slices.Contains(OnlyOnHost, method) }

// IsOnTheMirror is whether a method acts on the mirror's own computer.
func IsOnTheMirror(method string) bool { return slices.Contains(OnTheMirror, method) }

// MirrorPage marks the desktop app's index.html as a mirror of host (its
// name, as the foot says it, and its system, Hello's OS): html.mirror, which
// the frontend reads before its first call, so every call goes to the host
// from the start.
func MirrorPage(index []byte, host, hostOS string) []byte {
	return bytes.Replace(index, []byte(`<html lang="en">`),
		[]byte(`<html lang="en" class="mirror" data-host="`+html.EscapeString(host)+`" data-host-os="`+html.EscapeString(hostOS)+`">`), 1)
}
