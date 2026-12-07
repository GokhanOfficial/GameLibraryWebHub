#!/usr/bin/env sh
# Downloads the pinned sqlc release into ./bin/ and verifies its checksum.
# sqlc is not pinned as a Go `tool` directive: current sqlc releases need a
# newer Go toolchain than this module targets and pull in a very large
# dependency graph. Bump SQLC_VERSION and the checksums together.
set -eu

SQLC_VERSION="1.31.1"

root="$(cd "$(dirname "$0")/.." && pwd)"
bindir="$root/bin"
target="$bindir/sqlc"

if [ -x "$target" ] && [ "$("$target" version 2>/dev/null)" = "v$SQLC_VERSION" ]; then
  exit 0
fi

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$(uname -m)" in
  x86_64 | amd64) arch="amd64" ;;
  aarch64 | arm64) arch="arm64" ;;
  *) echo "install-sqlc: unsupported architecture $(uname -m)" >&2; exit 1 ;;
esac

case "${os}_${arch}" in
  linux_amd64)  sha="497ae4fcdfa64c5b0c311ffe4c2bd991e43991e82e5367792ed78bc2dca27354" ;;
  linux_arm64)  sha="b7cae247740d0c51a1e657479e5b2d21e6fef428f596682a01bc55bf4ab8a23d" ;;
  darwin_amd64) sha="c5af76772e3785d21663a62697056b383f07629979b1bd25b93872e73dbd519b" ;;
  darwin_arm64) sha="21602158c99eb1f2bae197a66abfb1941d1e9e50b23125bb193349c6b1acc71e" ;;
  *) echo "install-sqlc: unsupported platform ${os}_${arch}" >&2; exit 1 ;;
esac

archive="sqlc_${SQLC_VERSION}_${os}_${arch}.tar.gz"
url="https://github.com/sqlc-dev/sqlc/releases/download/v${SQLC_VERSION}/${archive}"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "install-sqlc: downloading $archive"
curl -fsSL --retry 3 -o "$tmp/$archive" "$url"

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$tmp/$archive" | cut -d' ' -f1)"
else
  actual="$(shasum -a 256 "$tmp/$archive" | cut -d' ' -f1)"
fi
if [ "$actual" != "$sha" ]; then
  echo "install-sqlc: checksum mismatch for $archive" >&2
  exit 1
fi

mkdir -p "$bindir"
tar -xzf "$tmp/$archive" -C "$tmp" sqlc
mv "$tmp/sqlc" "$target"
chmod +x "$target"
echo "install-sqlc: installed $("$target" version) at bin/sqlc"
