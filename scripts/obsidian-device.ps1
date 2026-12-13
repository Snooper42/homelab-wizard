# Sets up Obsidian on this Windows PC for the homelab's LiveSync (CouchDB):
# installs Obsidian if missing (winget), makes the vault, installs and turns on
# the Self-hosted LiveSync plugin in it, registers the vault with Obsidian,
# opens it, then hands Obsidian the Setup URI from `homelab notes setup-uri`
# (from the clipboard, or a file). LiveSync then asks for the URI's passphrase.
#
#   powershell -ExecutionPolicy Bypass -File scripts\obsidian-device.ps1
#   ... -File scripts\obsidian-device.ps1 -Vault "My Vault" -UriFile C:\uri.txt
#   & ([scriptblock]::Create((irm <raw URL of this file>)))   without the repository
#
# The Setup URI is encrypted with its passphrase; type the passphrase by hand.
# Nothing here prints either.
param(
  [string]$Vault = "Notes",
  [string]$UriFile = ""
)
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"   # Invoke-WebRequest is slow with it on

$PluginId  = "obsidian-livesync"
$PluginUrl = "https://github.com/vrtmrz/obsidian-livesync/releases/latest/download"
$VaultDir  = Join-Path ([Environment]::GetFolderPath("MyDocuments")) $Vault
$ConfigDir = Join-Path $env:APPDATA "obsidian"
$Exe       = Join-Path $env:LOCALAPPDATA "Programs\Obsidian\Obsidian.exe"

function Say($m) { Write-Host $m -ForegroundColor Cyan }

# 1. Obsidian
if (-not (Test-Path $Exe)) {
  if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
    throw "Install Obsidian from https://obsidian.md, then run this again."
  }
  Say "Installing Obsidian..."
  winget install -e --id Obsidian.Obsidian --scope user --accept-source-agreements --accept-package-agreements | Out-Host
}

# 2. The vault and the plugin
$PluginDir = Join-Path $VaultDir ".obsidian\plugins\$PluginId"
New-Item -ItemType Directory -Force -Path $PluginDir | Out-Null
Say "Installing Self-hosted LiveSync into $VaultDir..."
foreach ($f in "main.js", "manifest.json", "styles.css") {
  Invoke-WebRequest -UseBasicParsing -Uri "$PluginUrl/$f" -OutFile (Join-Path $PluginDir $f)
}
$Utf8 = New-Object System.Text.UTF8Encoding $false
$Cp = Join-Path $VaultDir ".obsidian\community-plugins.json"
$list = @()
if (Test-Path $Cp) { $list = @(Get-Content $Cp -Raw | ConvertFrom-Json) }
if ($list -notcontains $PluginId) { $list += $PluginId }
[IO.File]::WriteAllText($Cp, (ConvertTo-Json -InputObject @($list) -Compress), $Utf8)

# 3. Register the vault with Obsidian (it must be closed while we do)
if (Get-Process -Name Obsidian -ErrorAction SilentlyContinue) {
  Read-Host "Quit Obsidian, then press Enter" | Out-Null
}
New-Item -ItemType Directory -Force -Path $ConfigDir | Out-Null
$Json = Join-Path $ConfigDir "obsidian.json"
$cfg = if (Test-Path $Json) { Get-Content $Json -Raw | ConvertFrom-Json } else { [pscustomobject]@{} }
if (-not $cfg.PSObject.Properties["vaults"]) { $cfg | Add-Member vaults ([pscustomobject]@{}) }
$found = $false
foreach ($p in $cfg.vaults.PSObject.Properties) {
  $isThis = ($p.Value.path -eq $VaultDir)
  $p.Value | Add-Member -Force open $isThis
  if ($isThis) { $found = $true }
}
if (-not $found) {
  $id = -join ((1..16) | ForEach-Object { "{0:x}" -f (Get-Random -Maximum 16) })
  $ts = [DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
  $cfg.vaults | Add-Member $id ([pscustomobject]@{ path = $VaultDir; ts = $ts; open = $true })
}
[IO.File]::WriteAllText($Json, ($cfg | ConvertTo-Json -Depth 10 -Compress), $Utf8)

# Obsidian.exe takes an obsidian:// URI as its argument, with no length limit
# that Start-Process (ShellExecute) has.
function Open-Uri($u) {
  if (Test-Path $Exe) { Start-Process -FilePath $Exe -ArgumentList "`"$u`"" } else { Start-Process $u }
}

# 4. Open the vault
Say 'Opening Obsidian. When it asks, choose "Trust author and enable plugins".'
Open-Uri ("obsidian://open?vault=" + [Uri]::EscapeDataString($Vault))

# 5. The Setup URI
if ($UriFile) {
  $uri = (Get-Content $UriFile -Raw).Trim()
} else {
  Read-Host "Copy the Setup URI (from ./homelab notes setup-uri `"$Vault`" on the Mac), then press Enter" | Out-Null
  $uri = ((Get-Clipboard -Raw) -as [string]).Trim()
}
if (-not $uri.StartsWith("obsidian://setuplivesync")) {
  throw "That isn't a LiveSync Setup URI (it starts with obsidian://setuplivesync). Copy it again, or save it to a file and use -UriFile."
}
Start-Sleep -Seconds 4
Open-Uri $uri
Say "Done here. In Obsidian: type the passphrase, then choose the option for ANOTHER device: it downloads the notes from the server."
Say 'If nothing appeared: copy the URI, then in Obsidian run "Self-hosted LiveSync: Use the copied setup URI" from the command palette.'
