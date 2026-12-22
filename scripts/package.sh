#!/usr/bin/env bash
# Packages Clm0123 for every desktop platform.
#
#   ./scripts/package.sh                 # every platform into /tmp/clm0123-dist
#   ./scripts/package.sh -o dist         # or into dist/, in the tree (500 MB)
#   ./scripts/package.sh --current       # only this machine's
#   ./scripts/package.sh -v 1.2.0        # a version other than mygo.json's
#   ./scripts/package.sh -p linux/amd64,darwin/universal
#
# macOS needs a Mac for the .app and the .dmg; the other platforms compile
# anywhere, MyGo needing no cgo.
set -euo pipefail

cd "$(dirname "$0")/.."

APP_DIR="$(pwd)"
# Build somewhere else by default: the artefacts are 500 MB, and every
# write inside the project is snapshotted by the editor, which is how a
# 2.3 GB of backups appeared. Pass -o to keep them in the tree.
OUT="/tmp/clm0123-dist"
VERSION=""
PLATFORMS="darwin/universal,linux/amd64,linux/arm64,windows/amd64,windows/arm64"
SIGN=""
SKIP_DMG=""
SKIP_INSTALLER=""
SKIP_NOTARIZE="--skip-notarize"
CLEAN=1

usage() {
	sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'
	exit "${1:-0}"
}

while [ $# -gt 0 ]; do
	case "$1" in
	-v | --version)
		VERSION="$2"
		shift 2
		;;
	-p | --platforms)
		PLATFORMS="$2"
		shift 2
		;;
	-o | --out)
		OUT="$2"
		shift 2
		;;
	-s | --sign)
		SIGN="$2"
		shift 2
		;;
	--current)
		os="$(uname -s)"
		arch="$(uname -m)"
		case "$os" in
		Darwin) os="darwin" ;;
		Linux) os="linux" ;;
		*) echo "unsupported host: $os" >&2; exit 1 ;;
		esac
		case "$arch" in
		arm64 | aarch64) arch="arm64" ;;
		x86_64 | amd64) arch="amd64" ;;
		esac
		PLATFORMS="$os/$arch"
		shift
		;;
	--skip-dmg) SKIP_DMG="--skip-dmg"; shift ;;
	--skip-installer) SKIP_INSTALLER="--skip-installer"; shift ;;
	--keep) CLEAN=0; shift ;;
	-h | --help) usage 0 ;;
	*) echo "unknown option: $1" >&2; usage 1 ;;
	esac
done

command -v go >/dev/null || { echo "go is not installed" >&2; exit 1; }
if [ ! -d ../ui ]; then
	echo "warning: ../ui is missing, and go.mod replaces github.com/egoist/mygo with ../" >&2
fi

if [ "$CLEAN" = 1 ]; then
	rm -rf "$OUT"
fi
mkdir -p "$OUT"

args=(-platform "$PLATFORMS" -o "$OUT" -skip-notarize)
[ -n "$VERSION" ] && args+=(-version "$VERSION")
[ -n "$SIGN" ] && args+=(-sign "$SIGN")
[ -n "$SKIP_DMG" ] && args+=("$SKIP_DMG")
[ -n "$SKIP_INSTALLER" ] && args+=("$SKIP_INSTALLER")

build_helper() {
	GOOS="$1" GOARCH="$2" go build -o "$3" ./cmd/vpnhelper ||
		echo "warning: vpn-helper for $1/$2 failed" >&2
}

# macOS carries the helper inside the bundle, where MyGo copies resources/
# and signs what it finds. That resource is embedded in every app MyGo
# builds in one run, so macOS is built on its own: the others would carry a
# 33 MB helper they cannot use.
darwin_plats=""
other_plats=""
for p in $(echo "$PLATFORMS" | tr ',' ' '); do
	case "$p" in
	darwin*) darwin_plats="${darwin_plats:+$darwin_plats,}$p" ;;
	*) other_plats="${other_plats:+$other_plats,}$p" ;;
	esac
done

if [ -n "$other_plats" ]; then
	echo "==> packaging $other_plats"
	go run github.com/egoist/mygo/cmd/mygo build "${args[@]}" -platform "$other_plats" "$APP_DIR"
	for dir in "$OUT"/linux-* "$OUT"/windows-*; do
		[ -d "$dir" ] || continue
		case "$dir" in
		*linux-*) build_helper linux "${dir##*/linux-}" "${dir%/}/vpn-helper" ;;
		*windows-*) build_helper windows "${dir##*/windows-}" "${dir%/}/vpn-helper.exe" ;;
		esac
	done
fi

if [ -n "$darwin_plats" ]; then
	mkdir -p resources
	build_helper darwin arm64 /tmp/vh-arm64
	build_helper darwin amd64 /tmp/vh-amd64
	lipo -create -output resources/vpn-helper /tmp/vh-arm64 /tmp/vh-amd64
	echo "==> packaging $darwin_plats"
	go run github.com/egoist/mygo/cmd/mygo build "${args[@]}" -platform "$darwin_plats" "$APP_DIR"
	rm -f resources/vpn-helper
fi

# Windows has no installer here (NSIS runs on Windows, or with makensis in
# PATH): its executable goes out as a zip.
slug=$(grep -o '"slug"[^,]*' mygo.json | sed 's/.*"\(.*\)"/\1/')
version=$(grep -o '"version"[^,]*' mygo.json | sed 's/.*"\(.*\)"/\1/')
[ -n "$VERSION" ] && version="$VERSION"
for dir in "$OUT"/windows-*; do
	[ -d "$dir" ] || continue
	arch="${dir##*/windows-}"
	(cd "$dir" && zip -q -r "../$slug-$version-windows-$arch.zip" . -x '*.zip')
done

echo
echo "==> artifacts in $OUT"
list_artifacts() {
	find "$OUT" -maxdepth 3 -type f \( -name '*.dmg' -o -name '*.tar.gz' -o -name '*.deb' \
		-o -name '*.rpm' -o -name '*.exe' -o -name '*.zip' \) -print0 2>/dev/null |
		while IFS= read -r -d '' f; do
			printf "  %6s  %s\n" "$(du -h "$f" | cut -f1 | tr -d ' ')" "${f#"$OUT"/}"
		done
}
list_artifacts

# checksums, for a release page
if command -v shasum >/dev/null; then
	(
		cd "$OUT"
		find . -maxdepth 3 -type f \( -name '*.dmg' -o -name '*.tar.gz' -o -name '*.deb' \
			-o -name '*.rpm' -o -name '*.exe' -o -name '*.zip' \) -print0 |
			xargs -0 shasum -a 256 >checksums.txt 2>/dev/null || true
	)
	if [ -s "$OUT/checksums.txt" ]; then
		echo
		echo "==> $OUT/checksums.txt ($(wc -l <"$OUT/checksums.txt" | tr -d ' ') files)"
	fi
fi
