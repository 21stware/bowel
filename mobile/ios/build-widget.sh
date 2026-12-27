#!/bin/bash
# Builds the iOS app's widgets and its switch for Control Center
# (mobile/ios/Widget), an app extension, into
# build/widget/<kind>/BowelWidget.appex, which the release names in
# mygo.json's ios.extensions, beside the tunnel. Its identifier is the app's
# and ".widget". Like the tunnel (build-tunnel.sh) it is signed with an App
# Group and Network Extensions, which turning the VPN on and off takes, and
# built here with both in an ad hoc signature. For the simulator they are in
# the program instead, as Xcode puts them: macOS, whose process it is there,
# ends one that claims Network Extensions in a signature without a profile.
#
# Usage: mobile/ios/build-widget.sh [device|simulator]
# VERSION and BUILD_NUMBER, when set, are the app's (default: mygo.json's version).
set -euo pipefail
cd "$(dirname "$0")/../.."
kind=${1:-device}
case $kind in
device) sdk=iphoneos platform=iPhoneOS suffix= ;;
simulator) sdk=iphonesimulator platform=iPhoneSimulator suffix=-simulator ;;
*)
  echo "usage: $0 [device|simulator]" >&2
  exit 2
  ;;
esac
min=$(jq -r '.ios.minimumSystemVersion // "17.0"' mygo.json)
version=${VERSION:-$(jq -r .version mygo.json)}
build=${BUILD_NUMBER:-$version}
id=$(jq -r '.ios.identifier // .identifier' mygo.json).widget
triple=arm64-apple-ios$min$suffix
src=mobile/ios/Widget
ent=$src/Widget.entitlements

# The App Group is the app's, by which the widgets find what it leaves them.
group() { /usr/libexec/PlistBuddy -c "Print :com.apple.security.application-groups:0" "$1"; }
[ "$(group "$ent")" = "$(group mobile/ios/Bowel.entitlements)" ] || { echo "$ent: its App Group is not the app's" >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
appex=build/widget/$kind/BowelWidget.appex
rm -rf "$appex"
mkdir -p "$appex"
sdkroot=$(xcrun --sdk "$sdk" --show-sdk-path)
sources=("$src"/*.swift internal/iosvpn/swift/Sources/Iosvpn/TunnelSwitch.swift)

# What the system reads of the switches without running them, as Xcode makes
# it: the compiler writes down the constants of the types that conform to
# these protocols, and Apple's tool makes Metadata.appintents of them. A
# widget's switch does nothing without it.
echo '["AppIntent","EntityQuery","AppEntity","TransientEntity","AppEnum","AppShortcutProviding","AppShortcutsProvider","AnyResolverProviding","AppIntentsPackage","DynamicOptionsProvider"]' >"$tmp/protocols.json"
claims=()
[ "$kind" = device ] || claims=(-Xlinker -sectcreate -Xlinker __TEXT -Xlinker __entitlements -Xlinker "$ent")
xcrun --sdk "$sdk" swiftc -target "$triple" -sdk "$sdkroot" -O -wmo -swift-version 5 \
  -module-name BowelWidget -parse-as-library -application-extension \
  -emit-const-values-path "$tmp/widget.swiftconstvalues" -Xfrontend -const-gather-protocols-file -Xfrontend "$tmp/protocols.json" \
  -Xlinker -e -Xlinker _NSExtensionMain -Xlinker -dead_strip \
  ${claims[@]+"${claims[@]}"} "${sources[@]}" -o "$appex/BowelWidget"
printf '%s\n' "${sources[@]}" >"$tmp/sources.txt"
echo "$tmp/widget.swiftconstvalues" >"$tmp/constvalues.txt"
xcrun appintentsmetadataprocessor --toolchain-dir "$(xcode-select -p)/Toolchains/XcodeDefault.xctoolchain" \
  --module-name BowelWidget --sdk-root "$sdkroot" --xcode-version "$(xcodebuild -version | awk '/Build/{print $3}')" \
  --platform-family iOS --deployment-target "$min" --target-triple "$triple" \
  --source-file-list "$tmp/sources.txt" --swift-const-vals-list "$tmp/constvalues.txt" \
  --output "$appex" --force >"$tmp/metadata.log" 2>&1 || { cat "$tmp/metadata.log" >&2; exit 1; }
[ -s "$appex/Metadata.appintents/extract.actionsdata" ] || { cat "$tmp/metadata.log" >&2; echo "no App Intents metadata" >&2; exit 1; }

# The app's flags, as pictures of the size the widgets draw them at. They are
# round by a mask, which is left to the widget: a drawing's mask is not among
# what Apple's tool is sure to take.
flags=$tmp/Flags.xcassets
mkdir "$flags"
echo '{"info":{"author":"xcode","version":1}}' >"$flags/Contents.json"
for svg in assets/flags/*.svg; do
  set=$flags/flag-$(basename "$svg" .svg).imageset
  mkdir "$set"
  sed -e 's/width="512" height="512"/width="20" height="20"/' -e 's/ mask="url(#a)"//' -e 's/<mask .*<\/mask>//' "$svg" >"$set/flag.svg"
  ! grep -q mask "$set/flag.svg" || { echo "$svg: a mask that is not the round one" >&2; exit 1; }
  echo '{"images":[{"filename":"flag.svg","idiom":"universal"}],"info":{"author":"xcode","version":1}}' >"$set/Contents.json"
done

# (Whole paths: actool's work is done by a process that may have been started
# in another folder.)
xcrun actool "$PWD/$src/Assets.xcassets" "$flags" --compile "$PWD/$appex" --platform "$sdk" --minimum-deployment-target "$min" \
  --target-device iphone --target-device ipad --output-format human-readable-text --errors --warnings >"$tmp/actool.log" 2>&1 || { cat "$tmp/actool.log" >&2; exit 1; }
[ -s "$appex/Assets.car" ] || { cat "$tmp/actool.log" >&2; echo "no Assets.car" >&2; exit 1; }
cp -R "$src"/*.lproj "$appex/"

cat >"$appex/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key><string>en</string>
	<key>CFBundleDisplayName</key><string>Bowel</string>
	<key>CFBundleExecutable</key><string>BowelWidget</string>
	<key>CFBundleIdentifier</key><string>$id</string>
	<key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
	<key>CFBundleName</key><string>BowelWidget</string>
	<key>CFBundlePackageType</key><string>XPC!</string>
	<key>CFBundleShortVersionString</key><string>$version</string>
	<key>CFBundleVersion</key><string>$build</string>
	<key>CFBundleSupportedPlatforms</key><array><string>$platform</string></array>
	<key>DTPlatformName</key><string>$sdk</string>
	<key>MinimumOSVersion</key><string>$min</string>
	<key>UIDeviceFamily</key><array><integer>1</integer><integer>2</integer></array>
	<key>UIRequiredDeviceCapabilities</key><array><string>arm64</string></array>
	<key>NSExtension</key>
	<dict>
		<key>NSExtensionPointIdentifier</key><string>com.apple.widgetkit-extension</string>
	</dict>
</dict>
</plist>
EOF
plutil -lint -s "$appex/Info.plist"
if [ "$kind" = device ]; then
  codesign --force --sign - --entitlements "$ent" --generate-entitlement-der "$appex"
else
  codesign --force --sign - "$appex"
fi
echo "$appex ($id $version/$build, $(du -sh "$appex" | cut -f1))"
