#!/bin/bash
# Builds and signs the .ipa for the App Store and TestFlight, and checks what
# it claims. It uploads nothing. It needs, on this Mac, Willingforce LLC's
# Apple Distribution certificate and the App Store provisioning profiles
# "Bowel App Store", "Bowel Tunnel App Store" and "Bowel Widget App Store"
# (developer.apple.com), whose App IDs are the app's, and it with ".tunnel"
# and ".widget"; and for the Apple TV app, which has no widgets, "Bowel TV App
# Store" and "Bowel TV Tunnel App Store".
#
# Usage: mobile/ios/build-app-store.sh <build number> [ios|tvos]
# App Store Connect takes a build number once for each version of a platform's
# app, and a higher one with each upload.
set -euo pipefail
cd "$(dirname "$0")/../.."
build=${1:-}
os=${2:-ios}
[[ $build =~ ^[1-9][0-9]*$ && $os =~ ^(ios|tvos)$ ]] || { echo "usage: $0 <build number> [ios|tvos]" >&2; exit 2; }
case $os in
ios) kind=device name=Bowel ;;
tvos) kind=tvos name="Bowel TV" ;;
esac

[ -e resources/geo/GeoSite.dat ] && [ -e resources/licenses/mihomo/LICENSE ] || GOOS=ios ./scripts/fetch-core.sh
BUILD_NUMBER=$build ./mobile/ios/build-tunnel.sh "$kind"
[ "$os" = tvos ] || BUILD_NUMBER=$build ./mobile/ios/build-widget.sh device

# The tunnel and the widgets are named here and not in mygo.json, as in the
# release workflow: development builds need no gomobile build of the one, nor
# a profile for the other.
tmp=$(mktemp -d)
cp mygo.json "$tmp/mygo.json"
trap 'cp "$tmp/mygo.json" mygo.json; rm -rf "$tmp"' EXIT
jq --arg build "$build" --arg os "$os" --arg kind "$kind" --arg name "$name" '.[$os] += {
  distribution: "app-store", provisioningProfile: "\($name) App Store", buildNumber: $build,
  extensions: [{
    path: "build/tunnel/\($kind)/PacketTunnel.appex", provisioningProfile: "\($name) Tunnel App Store",
    entitlements: "mobile/ios/PacketTunnel/PacketTunnel.entitlements"
  }, (select($os == "ios") | {
    path: "build/widget/device/BowelWidget.appex", provisioningProfile: "Bowel Widget App Store",
    entitlements: "mobile/ios/Widget/Widget.entitlements"
  })]}' "$tmp/mygo.json" >mygo.json
go tool mygo build -platform "$os" .

version=$(jq -r .version "$tmp/mygo.json")
ipa=build/$os-arm64/bowel-$version.ipa
unzip -q "$ipa" -d "$tmp/ipa"
app=$(ls -d "$tmp"/ipa/Payload/*.app)
codesign --verify --deep --strict "$app"
# The languages the App Store lists, and iOS asks for permissions in.
for lang in en zh-Hans zh-Hant ja; do
  [ -s "$app/$lang.lproj/InfoPlist.strings" ] || { echo "$ipa has no $lang.lproj" >&2; exit 1; }
done
bundles=("$app" "$app/PlugIns/PacketTunnel.appex")
[ "$os" = tvos ] || bundles+=("$app/PlugIns/BowelWidget.appex")
for b in "${bundles[@]}"; do
  id=com.willingforce.bowel
  case $b in
  */PacketTunnel.appex) id=$id.tunnel ;;
  */BowelWidget.appex) id=$id.widget ;;
  esac
  got="$(plutil -extract CFBundleIdentifier raw "$b/Info.plist") $(plutil -extract CFBundleVersion raw "$b/Info.plist")"
  [ "$got" = "$id $build" ] || { echo "$b is $got, not $id $build" >&2; exit 1; }
  [ "$(plutil -extract UIRequiredDeviceCapabilities json -o - "$b/Info.plist")" = '["arm64"]' ] ||
    { echo "$id does not say it needs arm64, which App Store Connect refuses" >&2; exit 1; }
  # (Not grep -q on the pipe: it closes early, which pipefail takes for a failure.)
  signed=$(codesign -dvv "$b" 2>&1)
  grep -q '^Authority=Apple Distribution: Willingforce LLC (939CP8MJL6)$' <<<"$signed" ||
    { echo "$id is not signed by Willingforce LLC" >&2; exit 1; }
  codesign -d --entitlements - --xml "$b" 2>/dev/null | plutil -convert json -o - - | jq -e --arg id "939CP8MJL6.$id" '. == {
    "application-identifier": $id, "beta-reports-active": true, "get-task-allow": false,
    "com.apple.developer.team-identifier": "939CP8MJL6",
    "com.apple.developer.networking.networkextension": ["packet-tunnel-provider"],
    "com.apple.security.application-groups": ["group.com.willingforce.bowel"]}' >/dev/null ||
    { echo "$id claims more or less than it should" >&2; exit 1; }
done
echo "$ipa: $version ($build), signed for the App Store"
