#!/bin/bash
# Sets up Obsidian on this device for the homelab's LiveSync (CouchDB): installs
# Obsidian if missing, makes the vault, installs and turns on the Self-hosted
# LiveSync plugin in it, registers the vault with Obsidian, opens it, then
# hands Obsidian the Setup URI from `homelab notes setup-uri` (clipboard, a
# file, or pasted). LiveSync then asks for the URI's passphrase.
#
# macOS (Homebrew), SteamOS / Steam Deck / any Linux with Flatpak (Desktop Mode).
#
#   scripts/obsidian-device.sh                       vault "Notes" in ~/Documents
#   scripts/obsidian-device.sh "My Vault"            another vault name
#   scripts/obsidian-device.sh "Notes" ~/uri.txt     read the Setup URI from a file
#   bash <(curl -fsSL <raw URL of this file>)        without the repository
#   scripts/obsidian-device.sh --from proton         first device: copy the notes
#                                                    folder in Proton Drive into
#                                                    the vault, then upload them
#   scripts/obsidian-device.sh --from ~/somewhere    the same, from any folder
#
# --from copies and never moves: the source folder is left as it was, and a
# note already in the vault is not overwritten. The vault is not kept inside a
# cloud drive's folder: two sync engines on one folder fight, and a file the
# drive makes online-only looks deleted to LiveSync, which deletes it everywhere.
#
# The Setup URI is encrypted with its passphrase; type the passphrase by hand,
# never store it next to the URI. Nothing here prints either.
set -euo pipefail

FROM=""
ARGS=()
while [ $# -gt 0 ]; do
  case "$1" in
    --from) FROM="${2:?--from needs a folder, or proton}"; shift 2 ;;
    --from=*) FROM="${1#--from=}"; shift ;;
    *) ARGS+=("$1"); shift ;;
  esac
done
VAULT_NAME="${ARGS[0]:-Notes}"
URI_FILE="${ARGS[1]:-}"
VAULT_DIR="${OBSIDIAN_VAULT_DIR:-$HOME/Documents/$VAULT_NAME}"
PLUGIN_ID="obsidian-livesync"
PLUGIN_URL="https://github.com/vrtmrz/obsidian-livesync/releases/latest/download"
FLATPAK_ID="md.obsidian.Obsidian"

say() { printf '\033[1m%s\033[0m\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

OS="$(uname -s)"

# 1. Obsidian ---------------------------------------------------------------
if [ "$OS" = Darwin ]; then
  CONFIG_DIR="$HOME/Library/Application Support/obsidian"
  if [ ! -d /Applications/Obsidian.app ] && [ ! -d "$HOME/Applications/Obsidian.app" ]; then
    command -v brew >/dev/null || die "Install Homebrew (https://brew.sh) or Obsidian (https://obsidian.md), then run this again."
    say "Installing Obsidian..."
    brew install --cask obsidian
  fi
  open_uri() { open "$1"; }
  is_running() { pgrep -xq Obsidian; }
else
  if command -v obsidian >/dev/null && ! flatpak info "$FLATPAK_ID" >/dev/null 2>&1; then
    CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/obsidian"
  else
    command -v flatpak >/dev/null || die "Install Flatpak or Obsidian (https://obsidian.md), then run this again."
    if ! flatpak info "$FLATPAK_ID" >/dev/null 2>&1; then
      say "Installing Obsidian from Flathub (for this user, no password needed)..."
      flatpak remote-add --user --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo
      flatpak install --user -y --noninteractive flathub "$FLATPAK_ID"
    fi
    CONFIG_DIR="$HOME/.var/app/$FLATPAK_ID/config/obsidian"
  fi
  open_uri() {
    if command -v xdg-open >/dev/null; then xdg-open "$1" >/dev/null 2>&1 &
    else flatpak run "$FLATPAK_ID" "$1" >/dev/null 2>&1 &
    fi
  }
  is_running() { pgrep -x obsidian >/dev/null || flatpak ps 2>/dev/null | grep -q "$FLATPAK_ID"; }
fi

# 2. The vault, its notes, and the plugin ----------------------------------
if [ "$FROM" = proton ]; then
  shopt -s nullglob nocaseglob
  found=("$HOME"/Library/CloudStorage/ProtonDrive-*/notes)
  shopt -u nullglob nocaseglob
  [ ${#found[@]} -eq 1 ] || die "Found ${#found[@]} notes folders in Proton Drive (~/Library/CloudStorage/ProtonDrive-.../notes); name the one to use: --from <folder>."
  FROM="${found[0]}"
fi
if [ -n "$FROM" ]; then
  [ -d "$FROM" ] || die "No folder at $FROM."
  case "$VAULT_DIR/" in "$FROM"/*) die "The vault can't be inside $FROM.";; esac
  case "$VAULT_DIR" in */Library/CloudStorage/*|*/Library/Mobile\ Documents/*) die "Keep the vault out of a cloud drive's folder.";; esac
  say "Copying the notes from $FROM (online-only files are downloaded first; this can take a while)..."
  mkdir -p "$VAULT_DIR"
  # -n: never overwrite a note already in the vault. The source is only read.
  # cp -n exits non-zero when it skips a file that is already there; the
  # check below is what says whether every file arrived.
  cp -Rn "$FROM/." "$VAULT_DIR/" 2> >(grep -v "non-portable" >&2) || true
  missing=0
  while IFS= read -r -d '' f; do
    [ -e "$VAULT_DIR/${f#./}" ] || { missing=$((missing + 1)); printf '  not copied: %s\n' "${f#./}" >&2; }
  done < <(cd "$FROM" && find . -type f -print0)
  [ "$missing" -eq 0 ] || die "$missing files did not copy (listed above). Make the folder available offline in Proton Drive, then run this again."
  say "Copied $(cd "$FROM" && find . -type f -name '*.md' | wc -l | tr -d ' ') notes. The Proton Drive folder is untouched."
fi
PLUGIN_DIR="$VAULT_DIR/.obsidian/plugins/$PLUGIN_ID"
mkdir -p "$PLUGIN_DIR"
say "Installing Self-hosted LiveSync into $VAULT_DIR..."
for f in main.js manifest.json styles.css; do
  curl -fsSL --retry 3 -o "$PLUGIN_DIR/$f" "$PLUGIN_URL/$f" || die "Could not download LiveSync's $f from GitHub."
done
CP="$VAULT_DIR/.obsidian/community-plugins.json"
if [ ! -s "$CP" ]; then
  printf '["%s"]\n' "$PLUGIN_ID" > "$CP"
elif ! grep -q "\"$PLUGIN_ID\"" "$CP"; then
  # Add it to the existing list: ["a","b"] -> ["a","b","obsidian-livesync"]
  sed -i.bak -e "s/\][[:space:]]*$/,\"$PLUGIN_ID\"]/" -e "s/\[,/[/" "$CP" && rm -f "$CP.bak"
fi

# 3. Register the vault with Obsidian (it must be closed while we do) -------
if is_running; then
  say "Quit Obsidian, then press Return."
  read -r _ </dev/tty
fi
mkdir -p "$CONFIG_DIR"
JSON="$CONFIG_DIR/obsidian.json"
VAULT_ID="$(od -An -N8 -tx1 /dev/urandom | tr -d ' \n')"
TS="$(($(date +%s) * 1000))"
if [ "$OS" = Darwin ]; then
  osascript -l JavaScript - "$JSON" "$VAULT_DIR" "$VAULT_ID" "$TS" <<'JXA'
function run(a) {
  var p = a[0], s = $.NSString.stringWithContentsOfFileEncodingError(p, $.NSUTF8StringEncoding, null);
  var c = s.isNil() ? {} : JSON.parse(s.js);
  c.vaults = c.vaults || {};
  for (var k in c.vaults) { c.vaults[k].open = false; if (c.vaults[k].path === a[1]) { c.vaults[k].open = true; a[2] = null; } }
  if (a[2]) c.vaults[a[2]] = { path: a[1], ts: Number(a[3]), open: true };
  $(JSON.stringify(c)).writeToFileAtomicallyEncodingError(p, true, $.NSUTF8StringEncoding, null);
}
JXA
else
  python3 - "$JSON" "$VAULT_DIR" "$VAULT_ID" "$TS" <<'PY'
import json, os, sys
p, path, vid, ts = sys.argv[1:]
c = json.load(open(p)) if os.path.exists(p) and os.path.getsize(p) else {}
v = c.setdefault("vaults", {})
for e in v.values():
    e["open"] = e.get("path") == path
if not any(e.get("path") == path for e in v.values()):
    v[vid] = {"path": path, "ts": int(ts), "open": True}
json.dump(c, open(p, "w"))
PY
fi

# 4. Open the vault ---------------------------------------------------------
say "Opening Obsidian. When it asks, choose \"Trust author and enable plugins\"."
open_uri "obsidian://open?vault=${VAULT_NAME// /%20}"

# 5. The Setup URI ----------------------------------------------------------
read_clipboard() {
  if [ "$OS" = Darwin ]; then pbpaste
  elif command -v wl-paste >/dev/null; then wl-paste -n 2>/dev/null
  elif command -v xclip >/dev/null; then xclip -o -selection clipboard 2>/dev/null
  elif command -v qdbus6 >/dev/null; then qdbus6 org.kde.klipper /klipper getClipboardContents 2>/dev/null
  elif command -v qdbus >/dev/null; then qdbus org.kde.klipper /klipper getClipboardContents 2>/dev/null
  fi
}
URI=""
if [ -n "$URI_FILE" ]; then
  URI="$(tr -d '\r\n' < "$URI_FILE")"
else
  say "Copy the Setup URI (from \`./homelab notes setup-uri \"$VAULT_NAME\"\` on the Mac), then press Return."
  read -r _ </dev/tty
  URI="$(read_clipboard | tr -d '\r\n' || true)"
  if [[ "$URI" != obsidian://setuplivesync* ]]; then
    say "Not on the clipboard. Paste it here and press Return:"
    # Non-canonical, so a URI longer than the terminal's line limit isn't cut.
    stty -icanon </dev/tty 2>/dev/null || true
    read -rs URI </dev/tty; echo
    stty icanon </dev/tty 2>/dev/null || true
  fi
fi
[[ "$URI" == obsidian://setuplivesync* ]] || die "That isn't a LiveSync Setup URI (it starts with obsidian://setuplivesync)."

sleep 4
open_uri "$URI"
if [ -n "$FROM" ]; then
  say "Done here. In Obsidian: type the passphrase, then choose the option for the FIRST device: it uploads this vault's notes to the server."
else
  say "Done here. In Obsidian: type the passphrase, then choose the option for ANOTHER device: it downloads the notes from the server."
fi
say "If nothing appeared: copy the URI, then in Obsidian run \"Self-hosted LiveSync: Use the copied setup URI\" from the command palette."
