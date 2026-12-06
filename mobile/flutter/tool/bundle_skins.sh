#!/bin/sh
# Copies every skin pack in the repository's skins/ into the app's assets,
# flat: skins/<id>/<path> becomes assets/skins/<id>~<path> with each / in
# <path> as ~. Flutter bundles only the files directly in a listed folder,
# so one folder in pubspec.yaml carries every pack, whatever skins/ holds.
#
# The Xcode build (Runner's Run Script phase) and the Gradle build
# (bundleSkins, before preBuild) run it; run it by hand before
# `flutter run` if those haven't. Usage: bundle_skins.sh [out]
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
src="${SKINS:-$here/../../skins}"
out="${1:-$here/assets/skins}"
mkdir -p "$out"
find "$out" -type f ! -name .gitkeep -exec rm -f {} +
for pack in "$src"/*/; do
  [ -f "$pack/skin.json" ] || continue
  id=$(basename "$pack")
  (cd "$pack" && find . -type f ! -name '.*' | sed 's|^\./||') | while IFS= read -r f; do
    cp "$pack/$f" "$out/$id~$(printf '%s' "$f" | tr / '~')"
  done
done
