#!/bin/sh
# Renders the gallery's previews of skin packs into <out>/previews/<id>/:
# window-light.png, window-dark.png, map-light.png, map-dark.png (and
# card-*.png), as internal/skingallery.PreviewNames names them.
#
#   scripts/skin-previews.sh <out> [id ...]     # no ids: every pack in skins/
#
# With internal/skinpack in the tree, `bowel skin render` draws each pack
# with the real engine. Until then the app draws the packs it already has
# built in (christmas, paper) through its own UI (TestSkinPreviews), and
# the others get no preview: the gallery shows their accent instead.
set -eu
out=${1:?usage: skin-previews.sh <out> [id ...]}
shift
mkdir -p "$out"
ids=$*
if [ -z "$ids" ]; then
  ids=$(for f in skins/*/skin.json; do basename "$(dirname "$f")"; done)
fi
for id in $ids; do
  case $id in
    *[!a-z0-9-]* | "") echo "skin-previews: $id is not a skin id" >&2; exit 1 ;;
  esac
done

if [ -d internal/skinpack ]; then
  bin=${TMPDIR:-/tmp}/bowel-skin-previews
  CGO_ENABLED=0 go build -o "$bin" .
  for id in $ids; do
    [ -f "skins/$id/skin.json" ] || continue
    mkdir -p "$out/previews/$id"
    for surface in window map card; do
      for look in light dark; do
        # A light-only or dark-only pack, or one without a map, has no
        # such preview: render says so and the loop goes on.
        "$bin" skin render "skins/$id" --surface "$surface" --appearance "$look" --size 1280x800 \
          -o "$out/previews/$id/$surface-$look.png" || echo "skin-previews: no $surface-$look of $id"
      done
    done
  done
else
  echo "skin-previews: internal/skinpack is not in this tree; drawing the built-in packs with the app" >&2
  BOWEL_SKIN_PREVIEWS="$out" CGO_ENABLED=0 go test -count=1 -run '^TestSkinPreviews$' -v . | grep -E 'wrote|not drawn' || true
  # Only the packs asked for.
  for d in "$out"/previews/*/; do
    [ -d "$d" ] || continue
    case " $ids " in *" $(basename "$d") "*) ;; *) rm -rf "$d" ;; esac
  done
fi
find "$out" -name '*.png' | sort
