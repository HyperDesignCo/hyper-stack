#!/bin/bash
# Builds "Hyper Stack.app" and HyperStack-mac.dmg from the two Mac programs, then
# signs and notarizes them. Runs on a Mac (the release workflow).
#
#   scripts/mac-app.sh <version> <folder with hyper-darwin-arm64 and -amd64>
#
# The DMG is written into that folder, and the two bare programs are signed in
# place (install.sh downloads those). A redis-server in the folder (from
# scripts/mac-redis.sh) is signed too and packed as redis-darwin.tar.gz. Without the signing variables everything is
# only ad-hoc signed, so the packaging can still be tried:
#   MACOS_CERT_P12 (base64), MACOS_CERT_PASSWORD,
#   APPLE_API_KEY (.p8 text), APPLE_API_KEY_ID, APPLE_API_ISSUER_ID
set -euo pipefail

version="$1"; dir="$2"
root="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
keychain="$work/signing.keychain-db"
cleanup() {
  security delete-keychain "$keychain" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

number="${version#v}"
case "$number" in [0-9]*.[0-9]*.[0-9]*) number="${number%%-*}" ;; *) number="0.0.0" ;; esac

app="$work/stage/Hyper Stack.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create "$dir/hyper-darwin-arm64" "$dir/hyper-darwin-amd64" -output "$app/Contents/MacOS/hyper"
chmod +x "$app/Contents/MacOS/hyper"
(cd "$root" && go run ./scripts/mkicon "$work/icon.iconset")
iconutil -c icns "$work/icon.iconset" -o "$app/Contents/Resources/icon.icns"
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Hyper Stack</string>
  <key>CFBundleDisplayName</key><string>Hyper Stack</string>
  <key>CFBundleIdentifier</key><string>com.hyper-design.hyperstack</string>
  <key>CFBundleExecutable</key><string>hyper</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$number</string>
  <key>CFBundleVersion</key><string>$number</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSAppTransportSecurity</key><dict><key>NSAllowsLocalNetworking</key><true/></dict>
  <key>NSHumanReadableCopyright</key><string>Hyper Design. MIT License.</string>
</dict>
</plist>
PLIST
plutil -lint "$app/Contents/Info.plist"

identity="-"
if [ -n "${MACOS_CERT_P12:-}" ]; then
  pass="$(openssl rand -hex 16)"
  echo "$MACOS_CERT_P12" | base64 --decode > "$work/cert.p12"
  security create-keychain -p "$pass" "$keychain"
  security set-keychain-settings -lut 3600 "$keychain"
  security unlock-keychain -p "$pass" "$keychain"
  security import "$work/cert.p12" -k "$keychain" -P "$MACOS_CERT_PASSWORD" -T /usr/bin/codesign
  # Apple's intermediate certificate, in case the machine does not have it.
  curl -fsSL https://www.apple.com/certificateauthority/DeveloperIDG2CA.cer -o "$work/g2.cer"
  security import "$work/g2.cer" -k "$keychain" || true
  security set-key-partition-list -S apple-tool:,apple: -s -k "$pass" "$keychain" >/dev/null
  security list-keychains -d user -s "$keychain" $(security list-keychains -d user | tr -d '"')
  identity="$(security find-identity -v -p codesigning "$keychain" | awk '/Developer ID Application/ {print $2; exit}')"
  [ -n "$identity" ] || { echo "No valid 'Developer ID Application' identity in MACOS_CERT_P12" >&2; exit 1; }
fi

sign() {
  if [ "$identity" = "-" ]; then codesign --force --sign - "$@"
  else codesign --force --options runtime --timestamp --sign "$identity" "$@"; fi
}

# notarize <file>: uploads it to Apple and waits; prints Apple's log if refused.
notarize() {
  echo "$APPLE_API_KEY" > "$work/key.p8"
  local auth=(--key "$work/key.p8" --key-id "$APPLE_API_KEY_ID" --issuer "$APPLE_API_ISSUER_ID")
  xcrun notarytool submit "$1" "${auth[@]}" --wait --timeout 30m --output-format json | tee "$work/notary.json"
  echo
  local status id
  status="$(plutil -extract status raw -o - "$work/notary.json")"
  if [ "$status" != "Accepted" ]; then
    id="$(plutil -extract id raw -o - "$work/notary.json")"
    xcrun notarytool log "$id" "${auth[@]}" || true
    echo "Apple did not accept $1 ($status)" >&2
    exit 1
  fi
}

for arch in arm64 amd64; do sign --identifier com.hyper-design.hyperstack.cli "$dir/hyper-darwin-$arch"; done
if [ -f "$dir/redis-server" ]; then sign --identifier com.hyper-design.hyperstack.redis "$dir/redis-server"; fi
sign "$app"
codesign --verify --strict --verbose=2 "$app"

ln -s /Applications "$work/stage/Applications"
dmg="$dir/HyperStack-mac.dmg"
rm -f "$dmg"
hdiutil create -volname "Hyper Stack" -srcfolder "$work/stage" -ov -format UDZO "$dmg"

if [ "$identity" != "-" ]; then
  sign "$dmg"
  # The DMG submission covers the app inside it; the bare programs go in a zip.
  notarize "$dmg"
  xcrun stapler staple "$dmg"
  mkdir "$work/cli"
  cp "$dir/hyper-darwin-arm64" "$dir/hyper-darwin-amd64" "$work/cli/"
  if [ -f "$dir/redis-server" ]; then cp "$dir/redis-server" "$work/cli/"; fi
  ditto -c -k "$work/cli" "$work/cli.zip"
  notarize "$work/cli.zip"
  xcrun stapler validate "$dmg"
  spctl --assess --type open --context context:primary-signature --verbose=2 "$dmg"
else
  echo "No signing certificate: the DMG is NOT signed or notarized."
fi
if [ -f "$dir/redis-server" ]; then
  tar -czf "$dir/redis-darwin.tar.gz" -C "$dir" redis-server
  rm "$dir/redis-server"
fi
ls -l "$dir"
