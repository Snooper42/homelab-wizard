#!/bin/bash
# Makes the certificate the Mac builds are signed with, and puts it in this repository's Actions secrets, so macOS takes
# each update for the same app and stops asking again to read the drives (docs/Releasing.md, "A lasting signature for free").
#
#   bash <(curl -fsSL https://raw.githubusercontent.com/Snooper42/homelab-wizard/main/scripts/signing-cert.sh)
#   scripts/signing-cert.sh --repo you/your-fork     another repository
#   scripts/signing-cert.sh --into <folder>          files instead of secrets (the test on GitHub's Mac)
#
#   scripts/signing-cert.sh --replace                a new certificate in place of the one there: every copy of the app
#                                                    already installed refuses its updates, and is installed again by hand
#
# Run it once. With the gh command signed in it saves the secrets itself; without, it opens GitHub's page for each one
# with the value on the clipboard. The key is never shown, and no copy of it stays on this Mac.
set -euo pipefail
repo=Snooper42/homelab-wizard into="" replace="" name="Homelab Wizard Signing"
while [ $# -gt 0 ]; do
  case "$1" in
    --repo) repo="$2"; shift 2 ;;
    --into) into="$2"; shift 2 ;;
    --replace) replace=1; shift ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

# An installed copy takes only builds by its own signer (internal/selfupdate, keepsSigner), and the key can't be read
# back from GitHub: a second run would cut every one of them off from its updates.
if [ -z "$into$replace" ]; then
  if command -v gh >/dev/null && gh auth status >/dev/null 2>&1; then
    have="$(gh secret list --repo "$repo")" || { echo "GitHub didn't say whether there is a certificate already. Nothing was changed." >&2; exit 1; }
    if grep -q '^MACOS_CERT_P12[[:space:]]' <<<"$have"; then
      echo "There is a certificate already, and nothing was changed. With another one, installed copies of the app refuse their updates." >&2
      exit 1
    fi
  else
    echo "Go on only if GitHub's list has no MACOS_CERT_P12 yet: https://github.com/$repo/settings/secrets/actions"
    echo "With a second certificate, installed copies of the app refuse their updates."
    printf 'Is it missing there? Type yes: '
    read -r answer < /dev/tty
    [ "$answer" = yes ] || { echo "Nothing was changed."; exit 1; }
  fi
fi

umask 077
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cat > "$work/cert.cnf" <<CNF
[req]
distinguished_name = dn
x509_extensions = ext
prompt = no
[dn]
CN = $name
[ext]
basicConstraints = critical,CA:false
keyUsage = critical,digitalSignature
extendedKeyUsage = critical,codeSigning
CNF
# macOS's own openssl: its .p12 is one the keychain reads (a newer OpenSSL's isn't).
ssl=openssl; [ -x /usr/bin/openssl ] && ssl=/usr/bin/openssl
$ssl req -x509 -newkey rsa:2048 -nodes -days 7300 -config "$work/cert.cnf" -keyout "$work/key.pem" -out "$work/cert.pem" 2>/dev/null
$ssl rand -hex 24 | tr -d '\n' > "$work/password"
$ssl pkcs12 -export -name "$name" -inkey "$work/key.pem" -in "$work/cert.pem" -out "$work/cert.p12" -passout "file:$work/password"
base64 < "$work/cert.p12" | tr -d '\n' > "$work/MACOS_CERT_P12"
mv "$work/password" "$work/MACOS_CERT_PASSWORD"
printf %s "$name" > "$work/MACOS_SIGN_IDENTITY"

secrets="MACOS_CERT_P12 MACOS_CERT_PASSWORD MACOS_SIGN_IDENTITY"
if [ -n "$into" ]; then
  for s in $secrets; do cp "$work/$s" "$into/$s"; done
  exit 0
fi

if command -v gh >/dev/null && gh auth status >/dev/null 2>&1; then
  for s in $secrets; do gh secret set "$s" --repo "$repo" < "$work/$s" >/dev/null; echo "Saved $s"; done
else
  command -v pbcopy >/dev/null || { echo "Run this on the Mac, or sign in with gh first." >&2; exit 1; }
  trap 'rm -rf "$work"; pbcopy </dev/null' EXIT
  echo "Three pages open on GitHub, one after another. On each: type the name, paste, and press Add secret."
  n=0
  for s in $secrets; do
    n=$((n + 1))
    pbcopy < "$work/$s"
    printf '\n%s of 3\n  Name:    %s\n  Secret:  press Command-V (it is on the clipboard)\n' "$n" "$s"
    open "https://github.com/$repo/settings/secrets/actions/new"
    printf 'Press Return here once it is added. '
    read -r _ < /dev/tty
  done
fi
printf '\nDone. The next release is signed with it. macOS asks about the drives once more after that update, then no more.\n'
