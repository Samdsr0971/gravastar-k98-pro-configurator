#!/bin/sh
# Build + version info + self-signed Authenticode signature.
# Requires: Go, goversioninfo (go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo@latest),
# osslsigncode, and the private signing key (NOT in git) at $SIGN_KEY / $SIGN_CERT.
set -e
cd "$(dirname "$0")"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
goversioninfo -64 -icon app.ico -manifest app.manifest -o rsrc_windows_amd64.syso versioninfo.json
go build -ldflags "-H windowsgui -s -w" -o GravaStar-K98-Pro-Native.exe .
go build -ldflags "-s -w" -o GravaStar-K98-Pro-Native-Debug.exe .
SIGN_KEY="${SIGN_KEY:-$HOME/workspace/gravastar-signing-private/codesign.key}"
SIGN_CERT="${SIGN_CERT:-$HOME/workspace/gravastar-signing-private/codesign.crt}"
if [ -f "$SIGN_KEY" ] && command -v osslsigncode >/dev/null; then
  for f in GravaStar-K98-Pro-Native.exe GravaStar-K98-Pro-Native-Debug.exe; do
    osslsigncode sign -certs "$SIGN_CERT" -key "$SIGN_KEY" \
      -n "GravaStar K98 Pro Configurator" \
      -i "https://github.com/Samdsr0971/gravastar-k98-pro-configurator" \
      -h sha256 -ts http://timestamp.digicert.com \
      -in "$f" -out "$f.signed" && mv "$f.signed" "$f"
  done
  echo "Signed (self-signed certificate; see README)."
else
  echo "WARNING: signing key or osslsigncode missing; EXEs are unsigned."
fi
