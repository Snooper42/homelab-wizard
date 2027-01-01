package companion

import (
	"bytes"
	"html"
	"slices"
	"strings"
)

// The mirror: Homelab Wizard on another computer, showing the homelab's
// computer (the host) 1:1 and running no homelab of its own. Each of the
// desktop app's methods is one of three: served (homelab serve answers it
// for the mirror as for a phone), OnTheMirror (the mirror's own window does
// it, on the computer it runs on), or OnlyOnHost (it needs someone at the
// host: the mirror says "Only on the Mac", or the PC, and the server refuses it).
// cmd/homelab's TestEveryAppMethodIsServedOrHostOnly fails on a method that
// is none of them.

// OnTheMirror are the desktop app's methods that act on the computer the
// window is on, never the host: its own look, Dock count, title bar, browser, menu bar
// item, app menu, own updates (with no homelab there, only the app's own
// build), a file saved there, and the mirror's own pairing.
var OnTheMirror = []string{
	"Appearance", "SetAppearance", "SetAttention", "Open", "TitleDoubleClick",
	"TrayAtLogin", "SetTrayAtLogin", "LoginItemOff", "UseLoginItem", "MenuEntry", "SetMenuEntry",
	"PendingAppUpdate", "SetInstallOnQuit", "InstallAppUpdate", "ClearUpdated",
	"UpdateState", "LookForUpdates", "UpdateNow",
	"ExportFinances", "ChooseRoot", "CreateHomelab",
	"MirrorState", "MirrorFind", "MirrorPair", "MirrorForget", "MirrorCall",
}

// OnlyOnHost are the desktop app's methods that need someone at the host:
// its own folder pickers and file manager, installing its runtime, its native apps,
// what runs in its background, taking the homelab off it or moving it
// (rule 6: never remotely), the homelab files' upgrade, a setup step's own
// commands (some ask for the host's password), Finances' print (a page the
// host's browser prints; Finances is frozen until its section), and Library's own on the host's
// window: its folder pickers, Show in Finder, and what was dropped on it or chosen there, which
// waits in that window to be organized.
var OnlyOnHost = []string{
	"MacCheck",
	"ChooseFolder", "MissingFolder", "Move", "MoveLeft", "RestoreBackup", "RestoreFolder", "RestoreLeft", "DeleteAside", "SetSecondCopy", "SecondCopyOff", "MakeSecondCopy", "StopSecondCopy", "EmptyTrash", "Uninstall", "UninstallPlan",
	"InstallRuntime", "OpenNativeApp", "RevealReport", "EmailReport", "Background", "Health",
	"UpgradeCheck",
	"RunSetup", "RunSetupChoice",
	"PrintFinances", "PrintMonth", "FinancesConnectBank", "FinancesTurnOffBank",
	// A bank's secrets typed in, and its end; signing in to one, on Plaid's own page, is for a phone too.
	"FinancesPlaidKeys", "FinancesPlaidDisconnect",
	"TidyChooseFiles", "TidyChooseBios", "TidyConnectRomm", "TidyPickFolder", "TidyPickMediaFolder", "TidyReveal", "TidyStaged", "TidyUnstage",
	// Where the libraries live: the folder the apps are given.
	"TidySetMediaRoot",
	// The Obsidian vaults: a device joins them, and one is made, at the host (rule 6's
	// spirit). How each syncs (Notes) is to read anywhere.
	"AcceptNotesDevice", "AddNotesVault",
	// Pocket ID's No passkey?: a link that signs its admin in, so only at the host.
	"WayIntoPocketID",
	// Free up space (homelab links space): it takes files off the drive.
	"FreeUpSpace", "StopFreeUpSpace", "EmptyRecycleBin",
	// Drop anything (app/drop.go): files on the host, dropped on its own window, and the key it adds photos with.
	"DropBox", "DropChoose", "DropOff", "DropSend", "DropStop", "DropKey",
}

// OnlyOnHostJobs are Library's jobs (TidyRun's kind and action) that need someone at the host
// (rule 6; the owner, Dec 22): those that remove media (free the space, remove duplicates, throw a
// download away, delete the backup), every Undo, and organizing what was dropped on the host's
// window; and every job that changes many files at once (shrinking, merging, the music swap, a batch
// of book fixes, filing all that waits). From a phone, a browser or another computer: looking, one
// download at a time, Stop, and Fix all with its Undo ("fix all", "fix undo"; the owner, Dec 24): it
// only names, tags and moves extra copies to the Trash, and its Undo reaches nothing but the last one.
var OnlyOnHostJobs = []string{
	"music free-space", "music delete-backup", "movies dedupe", "tv dedupe", "movies leftovers", "tv leftovers", "movies letgo", "tv letgo", "movies names", "tv names", "movies series", "movies series-undo", "inbox discard",
	"music undo", "books undo", "audiobooks undo", "inbox undo", "trash restore",
	"inbox organize", "comics file", "comics undo", "games file", "games undo", "games bios",
	"music run", "music finalize", "music lyrics", "music genres", "music playlists", "music file", "music explicit", "music cleanup",
	"movies run", "movies collect", "movies file", "tv run", "tv collect", "tv file",
	"audiobooks run", "audiobooks file", "audiobooks shelf", "audiobooks shelf-undo", "books apply", "books build",
	"inbox scan", "scrubber scan",
}

// looks are the arguments that make one of OnlyOnHostJobs only look, changing nothing: exactly
// these, so none can be added beside them.
var looks = map[string]string{"music lyrics": "--check", "music genres": "", "music explicit": "", "music cleanup": "", "movies names": "", "movies series": "", "tv names": "", "audiobooks shelf": "", "inbox scan": ""}

// IsHostOnlyJob is whether Library's job kind and action, with these arguments, needs someone at the host.
func IsHostOnlyJob(kind, action string, args ...string) bool {
	job := kind + " " + action
	if look, ok := looks[job]; ok && strings.Join(args, " ") == look {
		return false
	}
	return slices.Contains(OnlyOnHostJobs, job)
}

// BonjourType is the Bonjour service homelab serve registers on the home
// Wi-Fi (the system's own dns-sd or Avahi) for a mirror to find it by name.
// Its TXT says the version (v=) and the https address (secure=), where the
// mirror pairs: changes from another computer need it, as from a phone.
const BonjourType = "_homelab-wizard._tcp"

// HostOnly is what the server and the mirror say of a method in OnlyOnHost, by the
// host's system (a GOOS): a PC's homelab never says the Mac. The page says it the same
// way (hostOnlyWords, web/src/mirror.ts).
func HostOnly(hostOS string) string {
	switch hostOS {
	case "darwin":
		return "Only on the Mac"
	case "windows":
		return "Only on the PC"
	}
	return "Only on the computer"
}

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
