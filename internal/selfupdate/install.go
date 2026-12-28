package selfupdate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// The ways the app can be installed, each replaced by its own build.
const (
	KindMac             = "mac"              // an .app; Path is the bundle
	KindWindows         = "windows"          // the installer's folder; Path is the folder
	KindWindowsPortable = "windows-portable" // the portable zip's folder; Path is the folder
	KindAppImage        = "appimage"         // Path is the AppImage file
	KindDeb             = "deb"              // Path is the program, /usr/bin/homelab-wizard
	KindRPM             = "rpm"
	KindArch            = "arch"
)

// Installed is how this copy of the app was installed; Kind is "" for one
// that cannot replace itself (a local build, or a copy run from elsewhere).
type Installed struct {
	Kind string
	Path string
}

// AsksPermission reports whether putting a new build in place asks for an
// administrator's password (the Windows installer, a Linux package), so it
// is not done unasked when the app quits.
func (in Installed) AsksPermission() bool {
	switch in.Kind {
	case KindWindows, KindDeb, KindRPM, KindArch:
		return true
	}
	return false
}

// packageProgram is where the Linux packages put the app.
const packageProgram = "/usr/bin/homelab-wizard"

// Current is how this copy was installed. Tests replace it.
var Current = func() Installed {
	exe, err := os.Executable()
	if err != nil {
		return Installed{}
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return detect(runtime.GOOS, exe, os.Getenv, func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
}

// detect tells the kind of install from the program's path, the
// environment, and which files exist.
func detect(goos, exe string, getenv func(string) string, exists func(string) bool) Installed {
	switch goos {
	case "darwin":
		if i := strings.Index(exe, ".app/Contents/"); i >= 0 {
			return Installed{KindMac, exe[:i+len(".app")]}
		}
	case "windows":
		// Split by hand, so tests on other systems read Windows paths too.
		i := strings.LastIndexAny(exe, `\/`)
		if i < 0 {
			break
		}
		dir := exe[:i]
		switch {
		case exists(dir + `\uninstall.exe`):
			return Installed{KindWindows, dir}
		case exists(dir + `\homelab.exe`):
			return Installed{KindWindowsPortable, dir}
		}
	case "linux":
		if p := getenv("APPIMAGE"); p != "" {
			return Installed{KindAppImage, p}
		}
		if exe != packageProgram {
			return Installed{}
		}
		switch {
		case exists("/var/lib/dpkg/info/homelab-wizard.list"):
			return Installed{KindDeb, exe}
		case exists("/usr/bin/pacman"):
			return Installed{KindArch, exe}
		case exists("/usr/bin/rpm"):
			return Installed{KindRPM, exe}
		}
	}
	return Installed{}
}

// asset is the release file that replaces this kind of install.
func (in Installed) asset(r Release) (Asset, bool) {
	return in.assetFor(r, runtime.GOARCH)
}

func (in Installed) assetFor(r Release, goarch string) (Asset, bool) {
	match := func(prefix, suffix string) (Asset, bool) {
		for _, a := range r.Assets {
			if strings.HasPrefix(a.Name, prefix) && strings.HasSuffix(a.Name, suffix) {
				return a, true
			}
		}
		return Asset{}, false
	}
	switch in.Kind {
	case KindMac:
		if a, ok := match(macAssets[goarch], ".dmg"); ok {
			return a, true
		}
		return match(MacAsset, MacAsset)
	case KindWindows, KindWindowsPortable:
		// The installer's folder takes the portable build's files too:
		// they are the files it installs, put in place by Windows's own
		// PowerShell. Windows blocks a new unsigned installer run as an
		// administrator (SmartScreen, Smart App Control), so it is only
		// for a release without them.
		name := "Homelab-Wizard-Windows-portable.zip"
		if goarch == "arm64" {
			name = "Homelab-Wizard-Windows-ARM64-portable.zip"
		}
		if a, ok := match(name, ""); ok || in.Kind == KindWindowsPortable {
			return a, ok
		}
		return match("Homelab-Wizard-Windows-Setup.exe", "")
	}
	if goarch != "amd64" {
		return Asset{}, false // the Linux builds are for x86-64 only
	}
	switch in.Kind {
	case KindAppImage:
		return match("Homelab-Wizard-x86_64.AppImage", "")
	case KindDeb:
		return match("homelab-wizard_", "_amd64.deb")
	case KindRPM:
		return match("homelab-wizard-", ".x86_64.rpm")
	case KindArch:
		return match("homelab-wizard-", "-x86_64.pkg.tar.zst")
	}
	return Asset{}, false
}

// swapLinux starts swapLinuxScript, detached, for an AppImage or a package.
func swapLinux(in Installed, pid, staged, reopen string) error {
	install := ""
	switch in.Kind {
	case KindDeb:
		install = "apt-get install -y --reinstall --allow-downgrades"
	case KindRPM:
		install = "rpm -U --replacepkgs --oldpackage"
	case KindArch:
		install = "pacman -U --noconfirm"
	}
	if install != "" {
		if _, err := exec.LookPath("pkexec"); err != nil {
			return errors.New("installing the new package needs pkexec (polkit), which is not installed; install the download from the release page instead")
		}
	}
	c := exec.Command("/bin/sh", "-c", swapLinuxScript, "sh", pid, in.Path, staged, reopen, install, LogPath())
	c.SysProcAttr = detached()
	return StartHelper(c)
}

// swapLinuxScript waits for the app to quit, puts the new build in place
// (an AppImage by renaming it over the old one; a package through pkexec,
// which asks for the password), and opens the new app or restarts the tray
// item. $1 is the app's process, $2 the AppImage or program, $3 the
// download, $4 1 to open it, $5 the package install command ("" for an
// AppImage), $6 the log (LogPath), whose ERROR line says why the build did
// not go in place. The tray's pattern is written [h]omelab-wizard so it does not
// match this script's own command line, which holds its text.
const swapLinuxScript = `pid="$1"; app="$2"; new="$3"; reopen="$4"; install="$5"; log="$6"
note() { [ -n "$log" ] && echo "$(date +%Y-%m-%dT%H:%M:%S) $*" >>"$log"; }
[ -n "$log" ] && mkdir -p "$(dirname "$log")" && echo "$(date +%Y-%m-%dT%H:%M:%S) update: $new into $app" >"$log"
i=0; while kill -0 "$pid" 2>/dev/null && [ $i -lt "${HW_SWAP_WAIT:-300}" ]; do sleep 0.2; i=$((i+1)); done
if kill -0 "$pid" 2>/dev/null; then kill "$pid" 2>/dev/null; i=0; while kill -0 "$pid" 2>/dev/null && [ $i -lt 25 ]; do sleep 0.2; i=$((i+1)); done; fi
if kill -0 "$pid" 2>/dev/null; then note "ERROR: the app was still open after it was asked to quit, so the new build was not put in place: quit it, then update again"; exit 0; fi
tray=0; pgrep -f "[h]omelab-wizard --tray" >/dev/null 2>&1 && tray=1
if [ -z "$install" ]; then
  if cp "$new" "$app.new" && chmod +x "$app.new" && mv -f "$app.new" "$app"; then note done; else note "ERROR: the new AppImage could not be put in place of $app"; fi
  rm -f "$app.new"
else
  pkexec $install "$new"; rc=$?
  case $rc in
    0) note done ;;
    126|127) note "ERROR: the password to install the new package was not given" ;;
    *) note "ERROR: installing the new package ended with $rc" ;;
  esac
fi
rm -f "$new"
pkill -f "[h]omelab-wizard --tray" 2>/dev/null
if [ "$reopen" = 1 ]; then nohup "$app" >/dev/null 2>&1 &
elif [ "$tray" = 1 ]; then nohup "$app" --tray >/dev/null 2>&1 &
fi`

// swapWindows writes swapWindowsScript beside the download and starts it
// in a hidden PowerShell.
func swapWindows(in Installed, pid, staged, reopen string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	script := filepath.Join(filepath.Dir(staged), "swap.ps1")
	if err := os.WriteFile(script, []byte(swapWindowsScript), 0o644); err != nil {
		return err
	}
	c := procattr.Hide(exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", script,
		"-AppPid", pid, "-Dir", in.Path, "-Exe", filepath.Base(exe), "-Staged", staged, "-Kind", in.Kind, "-Reopen", reopen, "-Log", LogPath()))
	return StartHelper(c)
}

// swapWindowsScript waits for the app to quit (only while that process id
// is still the app's: Windows soon gives a quit process's id to another,
// and waiting on that held every update a minute), stops everything running
// from its folder (the tray item, and the background agent with the jobs
// it started), puts the new build in place, then starts the agent again
// from the sign-in entry (its own two parts, started as sign-in does: a
// command prompt would stay open beside the agent) and opens the app, or the tray item if it was
// running. The portable zip is unpacked over the folder (by .NET's own
// zip reader, not Expand-Archive: a newer Archive module on Windows
// PowerShell calls an overload .NET Framework lacks, as GitHub's Windows
// image of Nov 16, 2026 showed; a file that would land outside the folder
// stops it): all of it beside the old files first, then each swapped in,
// tried for half a minute while something holds one (an antivirus reading
// it), and every old file put back when one can't be: never half an app
// ($HW_SWAP_TRIES is the tests' shorter wait). It runs as this account
// where it may write there, else by Windows's own PowerShell run as an
// administrator (Program Files), which asks for approval once. A release
// with only the installer runs it silently instead. Each step goes in the
// log (LogPath), and an ERROR line says why it did not happen, which the
// app shows when it opens on the old build.
// #nosec G101 -- a PowerShell script, no credentials
const swapWindowsScript = `param([int]$AppPid, [string]$Dir, [string]$Exe, [string]$Staged, [string]$Kind, [int]$Reopen, [string]$Log)
$ErrorActionPreference = 'Continue'
function Unpack {
  param([string]$Zip, [string]$To)
  $ErrorActionPreference = 'Stop'
  Add-Type -AssemblyName System.IO.Compression.FileSystem
  $tries = if ($env:HW_SWAP_TRIES) { [int]$env:HW_SWAP_TRIES } else { 60 }
  $move = { param($from, $dest, $name)
    for ($i = 1; ; $i++) {
      try { [IO.File]::Move($from, $dest); return } catch {
        if ($i -ge $tries) { throw ($name + ' could not be replaced: ' + $_.Exception.GetBaseException().Message) }
        Start-Sleep -Milliseconds 500
      }
    }
  }
  $drop = { param($p) try { [IO.File]::Delete($p) } catch { } }
  $root = [IO.Path]::GetFullPath($To).TrimEnd('\') + '\'
  $files = @(); $moved = @()
  try {
    $z = [IO.Compression.ZipFile]::OpenRead($Zip)
    try {
      foreach ($e in $z.Entries) {
        $path = [IO.Path]::GetFullPath([IO.Path]::Combine($root, $e.FullName))
        if (-not $path.StartsWith($root, [StringComparison]::OrdinalIgnoreCase)) { throw ('the update has a file outside its folder: ' + $e.FullName) }
        if ($e.Name -eq '') { [void][IO.Directory]::CreateDirectory($path); continue }
        [void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($path))
        $files += $path
        [IO.Compression.ZipFileExtensions]::ExtractToFile($e, $path + '.hw-new', $true)
      }
    } finally { $z.Dispose() }
    foreach ($f in $files) {
      $name = [IO.Path]::GetFileName($f)
      & $drop ($f + '.hw-old')
      if ([IO.File]::Exists($f)) { & $move $f ($f + '.hw-old') $name }
      $moved += $f
      & $move ($f + '.hw-new') $f $name
    }
  } catch {
    $why = $_
    foreach ($f in $moved) {
      & $drop $f
      if ([IO.File]::Exists($f + '.hw-old')) { try { & $move ($f + '.hw-old') $f $f } catch { } }
    }
    foreach ($f in $files) { & $drop ($f + '.hw-new') }
    throw $why
  }
  foreach ($f in $files) { & $drop ($f + '.hw-old') }
}
function Note([string]$m) { if ($Log) { Add-Content -LiteralPath $Log -Value ((Get-Date -Format s) + ' ' + $m) -ErrorAction SilentlyContinue } }
if ($Log) { New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Log) -ErrorAction SilentlyContinue | Out-Null; Set-Content -LiteralPath $Log -Value ((Get-Date -Format s) + ' update: ' + $Staged + ' into ' + $Dir) -ErrorAction SilentlyContinue }
$waiting = Get-Process -Id $AppPid -ErrorAction SilentlyContinue
if ($waiting -and ($waiting.ProcessName + '.exe') -ieq $Exe) { Wait-Process -Id $AppPid -Timeout 60 -ErrorAction SilentlyContinue }
elseif ($waiting) { Note ('process ' + $AppPid + ' is ' + $waiting.ProcessName + ' now, not the app: it has quit') }
Note 'the app has quit'
$tray = @(Get-CimInstance Win32_Process -Filter "Name = '$Exe'" -ErrorAction SilentlyContinue | Where-Object { $_.CommandLine -like '*--tray*' }).Count -gt 0
Note ('the tray item was ' + $(if ($tray) { 'running' } else { 'not running' }))
Get-Process | Where-Object { $_.Path -and $_.Path.StartsWith($Dir + '\', [StringComparison]::OrdinalIgnoreCase) } | Stop-Process -Force -ErrorAction SilentlyContinue
Note ('stopped what ran from ' + $Dir)
Start-Sleep -Milliseconds 500
$app = Join-Path $Dir $Exe
$before = (Get-Item -LiteralPath $app -ErrorAction SilentlyContinue).LastWriteTimeUtc
try {
  if ($Staged -like '*.exe') {
    Note 'running the installer'
    Start-Process -FilePath $Staged -ArgumentList '/S', "/D=$Dir" -Verb RunAs -Wait -ErrorAction Stop
  } else {
    $probe = Join-Path $Dir ('.update-' + [guid]::NewGuid())
    $writable = $true
    try { [IO.File]::WriteAllText($probe, ''); Remove-Item -LiteralPath $probe -Force } catch { $writable = $false }
    if ($writable) {
      Note 'unpacking'
      Unpack $Staged $Dir
    } else {
      Note 'unpacking as an administrator'
      $q = { param($s) "'" + ($s -replace "'", "''") + "'" }
      $cmd = 'function Unpack {' + ${function:Unpack}.ToString() + '}; Unpack ' + (& $q $Staged) + ' ' + (& $q $Dir)
      $enc = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($cmd))
      $p = Start-Process -FilePath 'powershell.exe' -ArgumentList '-NoProfile', '-ExecutionPolicy', 'Bypass', '-WindowStyle', 'Hidden', '-EncodedCommand', $enc -Verb RunAs -Wait -PassThru -ErrorAction Stop
      if ($p.ExitCode -ne 0) { throw "unpacking as an administrator ended with $($p.ExitCode)" }
    }
  }
  $after = (Get-Item -LiteralPath $app -ErrorAction SilentlyContinue).LastWriteTimeUtc
  if ($before -and $after -eq $before) { Note "ERROR: $Exe was not replaced" } else { Note 'done' }
} catch {
  Note ('ERROR: ' + $_.Exception.Message)
}
Remove-Item -LiteralPath $Staged -Force -ErrorAction SilentlyContinue
$run = (Get-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -ErrorAction SilentlyContinue).'homelab-agent'
if ($run -match '^"([^"]+)" "([^"]+)"$') { Start-Process -FilePath $Matches[1] -ArgumentList ('"' + $Matches[2] + '"') -WindowStyle Hidden }
elseif ($run) { Start-Process -FilePath 'cmd.exe' -ArgumentList "/s /c ""$run""" -WindowStyle Hidden }
$app = Join-Path $Dir $Exe
if ($Reopen -eq 1) { Start-Process -FilePath $app }
elseif ($tray) { Start-Process -FilePath $app -ArgumentList '--tray' }
`
