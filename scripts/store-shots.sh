#!/usr/bin/env bash
# Makes the App Store's pictures, build/store/screenshots/<language>/<device>/:
# the app's screens as iOS shows them, the system's own bars among them, each
# under a line of words (store-card.html), as JPEG, which has no alpha channel
# for App Store Connect to refuse. The screens are the demo's (demo_store.go),
# in a build of its own, for the simulator can't run the core. The simulators
# are made for it and deleted after. Needs Xcode, Google Chrome and sips.
#
#   scripts/store-shots.sh [language…]     zh zh-Hant en ja
#
# DEVICES="iphone ipad" and SCENES="1-home …" pick some of them, and NO_BUILD=1
# takes build/ios-simulator/bowel.app as it is.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CHROME="${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}"
OUT="$ROOT/build/store/screenshots"
ID=com.willingforce.bowel
SCENES="${SCENES:-1-home 2-groups 3-activity 4-providers 5-dark}"
TMP="$(mktemp -d)"; SIM=""
trap '[ -z "$SIM" ] || xcrun simctl delete "$SIM"; rm -rf "$TMP"' EXIT
cd "$ROOT"
[ $# -gt 0 ] || set -- zh zh-Hant en ja
[ -n "${NO_BUILD:-}" ] || GOFLAGS=-tags=storedemo go tool mygo build -platform ios/simulator . >"$TMP/build.log" 2>&1 || { tail -20 "$TMP/build.log"; exit 1; }

# speak has the simulator's system in language $1, which the date over an
# iPad's screen is in, and has its apps take the whole screen. An iPhone's
# status bar has no words.
speak() {
  local lang region
  case "$1" in
    zh) lang=zh-Hans region=zh_CN ;; zh-Hant) lang=zh-Hant region=zh_TW ;; ja) lang=ja region=ja_JP ;; *) lang=en-US region=en_US ;;
  esac
  xcrun simctl spawn "$SIM" defaults write -g AppleLanguages -array "$lang"
  xcrun simctl spawn "$SIM" defaults write -g AppleLocale "$region"
  for key in SBMedusaMultitaskingEnabled SBChamoisWindowingEnabled SBFlexibleWindowingEnabled; do
    xcrun simctl spawn "$SIM" defaults write com.apple.springboard "$key" -bool NO
  done
  # Not SpringBoard alone: the status bar is then gone from over an app.
  xcrun simctl shutdown "$SIM"
  xcrun simctl boot "$SIM"
  xcrun simctl bootstatus "$SIM" >/dev/null
}

for device in ${DEVICES:-iphone ipad}; do # one simulator at a time
  model="iPhone 17" size=1206x2622
  [ "$device" = iphone ] || model="iPad Pro 13-inch (M5)" size=2064x2752
  SIM="$(xcrun simctl create "Bowel store pictures" "$model" 2>/dev/null)"
  xcrun simctl boot "$SIM"
  xcrun simctl bootstatus "$SIM" >/dev/null
  xcrun simctl install "$SIM" build/ios-simulator/bowel.app
  for lang in "$@"; do
    [ "$device" = iphone ] || speak "$lang"
    xcrun simctl status_bar "$SIM" override --time 9:41 --batteryState charged --batteryLevel 100 --wifiBars 3 --cellularBars 4
    mkdir -p "$TMP/$lang/$device"
    for scene in $SCENES; do
      look=light; [ "$scene" != 5-dark ] || look=dark
      xcrun simctl ui "$SIM" appearance "$look"
      for try in 1 2 3; do # SpringBoard may still be starting
        SIMCTL_CHILD_BOWEL_DEMO_LANG="$lang" SIMCTL_CHILD_BOWEL_DEMO_SCENE="$scene" SIMCTL_CHILD_BOWEL_DEMO_SKINS="$ROOT/skins" \
          xcrun simctl launch --terminate-running-process "$SIM" "$ID" >/dev/null 2>&1 && break
        [ "$try" -lt 3 ] || { echo "$lang $device $scene: the demo doesn't open" >&2; exit 1; }
        sleep 4
      done
      sleep 5
      xcrun simctl io "$SIM" screenshot "$TMP/$lang/$device/$scene.png" >/dev/null 2>&1
      got="$(sips -g pixelWidth -g pixelHeight "$TMP/$lang/$device/$scene.png" | awk '/pixel/{printf "%s%s", s, $2; s="x"}')"
      [ "$got" = "$size" ] || { echo "$lang $device $scene: $got, want $size" >&2; exit 1; }
    done
  done
  xcrun simctl delete "$SIM"; SIM=""

  for lang in "$@"; do
    mkdir -p "$OUT/$lang/$device"
    for scene in $SCENES; do
      "$CHROME" --headless --hide-scrollbars --allow-file-access-from-files --user-data-dir="$TMP/chrome" --force-device-scale-factor=1 --window-size="${size/x/,}" \
        --screenshot="$TMP/card.png" "file://$ROOT/scripts/store-card.html?$lang&$device&$scene&file://$TMP/$lang/$device/$scene.png" >/dev/null 2>&1
      sips -s format jpeg -s formatOptions 92 "$TMP/card.png" --out "$OUT/$lang/$device/$scene.jpg" >/dev/null
    done
  done
done
sips -g pixelWidth -g pixelHeight -g hasAlpha "$OUT"/*/*/*.jpg | awk '/^\//{n++} /pixelWidth/{w=$2} /pixelHeight/{h=$2} /hasAlpha/{print w "×" h " alpha=" $2}' | sort | uniq -c
