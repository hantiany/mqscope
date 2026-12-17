#!/bin/bash
# Run "make package-mac" to build the executable and package it for this Mac.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() {
    printf 'Packaging failed: %s\n' "$1" >&2
    exit 1
}

[[ "$(uname -s)" == Darwin ]] || fail "macOS is required"
version=${VERSION:-0.1.0}
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "VERSION must have three numeric components"
arch=$(uname -m)
archive="MQScope-macos-$arch.zip"
app="MQScope.app"

[[ ! -L dist && -d dist && -x dist/MQScope ]] || fail "run make build in this checkout first"
for input in dist/MQScope build/appicon.icns LICENSE THIRD_PARTY_NOTICES.txt; do
    [[ -f "$input" && ! -L "$input" && -s "$input" ]] || fail "expected a nonempty regular file at $input"
done
# Some Xcode versions parse every argument after -verify_arch as an architecture.
lipo dist/MQScope -verify_arch "$arch" || fail "the executable must support $arch"
for output in "dist/$app" "dist/$archive"; do
    [[ ! -L "$output" ]] || fail "refusing to replace a symbolic link at $output"
done

# Assemble in a fresh directory so incomplete builds cannot overwrite an app.
stage=$(mktemp -d "$PWD/dist/.mqscope.XXXXXXXX")
contents="$stage/$app/Contents"
mkdir -p "$contents/MacOS" "$contents/Resources"
install -m 755 dist/MQScope "$contents/MacOS/MQScope"
install -m 644 build/appicon.icns LICENSE THIRD_PARTY_NOTICES.txt "$contents/Resources/"
cat > "$contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleIdentifier</key><string>io.github.hantiany.mqscope</string>
    <key>CFBundleName</key><string>MQScope</string>
    <key>CFBundleDisplayName</key><string>MQScope</string>
    <key>CFBundleExecutable</key><string>MQScope</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
    <key>CFBundleShortVersionString</key><string>$version</string>
    <key>CFBundleVersion</key><string>$version</string>
    <key>CFBundleIconFile</key><string>appicon.icns</string>
    <key>NSHighResolutionCapable</key><true/>
    <key>NSPrincipalClass</key><string>NSApplication</string>
</dict>
</plist>
PLIST
plutil -lint "$contents/Info.plist"

# Ad hoc signing works on a clean CI runner without a signing identity.
codesign --force --sign - --timestamp=none "$stage/$app"
codesign --verify --strict --verbose=2 "$stage/$app"
ditto -c -k --norsrc --keepParent "$stage/$app" "$stage/$archive"
unzip -tq "$stage/$archive"

# Keep any previous outputs intact, including files added to an existing bundle.
if [[ -e "dist/$app" || -e "dist/$archive" ]]; then
    backup=$(mktemp -d "$PWD/dist/.previous.XXXXXXXX")
    printf 'Preserving previous outputs in %s\n' "$backup"
    for output in "dist/$app" "dist/$archive"; do
        if [[ -e "$output" ]]; then
            mv "$output" "$backup/"
        fi
    done
fi

mv "$stage/$app" "$stage/$archive" dist/
rmdir "$stage"
printf 'Built dist/%s and dist/%s\n' "$app" "$archive"
