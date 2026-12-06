#!/usr/bin/env bash
# Computes content-addressed cache keys for the Android native artifacts built
# by mobile/android/build.sh:
#   core    libmihomo.so and liblauncher.so (arm64-v8a, armeabi-v7a)
#   bridge  bridge.aar (mobile/bridge + transitive local packages)
#
# Usage:
#   scripts/android-cache-key.sh <core|bridge> [--describe|--files]
set -euo pipefail

TARGET="${1:-}"
MODE="${2:-key}"
case "$TARGET" in
core | bridge) ;;
*)
	echo "usage: $0 <core|bridge> [--describe|--files]" >&2
	exit 1
	;;
esac
case "$MODE" in
key | --describe | --files) ;;
*)
	echo "usage: $0 <core|bridge> [--describe|--files]" >&2
	exit 1
	;;
esac

ROOT="${ANDROID_CACHE_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
BUILD_SH="$ROOT/mobile/android/build.sh"

if command -v sha256sum >/dev/null 2>&1; then
	SHA256_CMD=(sha256sum)
else
	SHA256_CMD=(shasum -a 256)
fi

sha256_stdin() {
	"${SHA256_CMD[@]}" | awk '{print $1}'
}

MIHOMO_VERSION="$(sed -n 's/^MIHOMO_VERSION=//p' "$BUILD_SH" | head -1)"
NDK_VERSION="$(sed -n 's/^NDK_VERSION=//p' "$BUILD_SH" | head -1)"
MIHOMO_TAGS="$(sed -n 's/.*-tags \([^ \\]*\).*/\1/p' "$BUILD_SH" | head -1)"
GO_VERSION="${ANDROID_CACHE_GO_VERSION:-$(go env GOVERSION)}"

for var in MIHOMO_VERSION NDK_VERSION MIHOMO_TAGS GO_VERSION; do
	if [ -z "${!var}" ]; then
		echo "failed to determine $var for Android cache key" >&2
		exit 1
	fi
done

list_files() {
	(
		cd "$ROOT"
		if [ "$TARGET" = core ]; then
			printf '%s\n' "mobile/android/build.sh"
			find mobile/android/launcher mobile/android/owner \
				-type f ! -name '*_test.go' ! -path '*/testdata/*' ! -path '*/.*'
		else
			printf '%s\n' \
				"go.mod" \
				"go.sum" \
				"mobile/android/build.sh" \
				"mobile/bridge/go.mod" \
				"mobile/bridge/go.sum"
			find mobile/bridge internal \
				-type f ! -name '*_test.go' ! -path '*/testdata/*' ! -path '*/.*'
			find skins -maxdepth 1 \
				-type f \( -name '*.go' -o -name '*.json' \) ! -name '*_test.go'
		fi
	) | LC_ALL=C sort -u
}

if [ "$MODE" = --files ]; then
	list_files
	exit 0
fi

manifest() {
	if [ "$TARGET" = core ]; then
		printf 'schema=android-core-v1\n'
		printf 'mihomo_version=%s\n' "$MIHOMO_VERSION"
		printf 'go_version=%s\n' "$GO_VERSION"
		printf 'ndk_version=%s\n' "$NDK_VERSION"
		printf 'build_tags=%s\n' "$MIHOMO_TAGS"
		printf 'abis=arm64-v8a,armeabi-v7a\n'
	else
		local gomobile_version bridge_flags
		gomobile_version="$(awk '
			$1 == "golang.org/x/mobile" { print $2; exit }
			$1 == "require" && $2 == "golang.org/x/mobile" { print $3; exit }
		' "$ROOT/mobile/bridge/go.mod")"
		bridge_flags="$(sed -n 's/^[[:space:]]*\(gomobile bind .*\)$/\1/p' "$BUILD_SH" | head -1)"
		if [ -z "$gomobile_version" ] || [ -z "$bridge_flags" ]; then
			echo "failed to determine gomobile metadata for bridge cache key" >&2
			exit 1
		fi
		printf 'schema=android-bridge-v1\n'
		printf 'mihomo_version=%s\n' "$MIHOMO_VERSION"
		printf 'go_version=%s\n' "$GO_VERSION"
		printf 'ndk_version=%s\n' "$NDK_VERSION"
		printf 'gomobile_version=%s\n' "$gomobile_version"
		printf 'build_tags=%s\n' "$bridge_flags"
	fi
	(
		cd "$ROOT"
		list_files | tr '\n' '\0' | xargs -0 "${SHA256_CMD[@]}" | sed -E 's/^([0-9a-f]+) [ *](.*)$/file \1  \2/'
	)
}

if [ "$MODE" = --describe ]; then
	manifest
	exit 0
fi

digest="$(manifest | sha256_stdin)"
printf '%s-%s\n' "$TARGET" "${digest:0:24}"
