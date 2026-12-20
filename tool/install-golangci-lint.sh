#!/usr/bin/env bash
#
# Installs golangci-lint into .tools/golangci-lint<version>/bin in this
# repository, after checking the release archive against the SHA-256 checksum
# from the release's checksums file. Nothing outside the repository changes,
# so it needs no sudo. Running it again with the linter installed changes
# nothing.
#
# golangci-lint refuses to check a module whose go directive names a newer
# Go than the one it was built with, so the version here must be built with
# Go 1.27 or newer: 2.16.0 is built with go1.27.4. To move to a new release,
# update version and both checksums here, the version in the README, and
# GOLANGCI_LINT_VERSION in .github/workflows/ci.yml.

set -euo pipefail

repo=$(cd -- "$(dirname -- "$0")/.." && pwd)
version=2.16.0

if [[ "$(uname -s)" != Linux ]]; then
  echo "This script supports Linux only; see https://golangci-lint.run/docs/welcome/install/." >&2
  exit 1
fi

case "$(uname -m)" in
  x86_64)
    arch=amd64
    expected=9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
    ;;
  aarch64|arm64)
    arch=arm64
    expected=528fd13315d32c624407cbd1f8e0193cbb469c3911ff5c998fbc5a40091e1066
    ;;
  *)
    echo "This script supports Linux amd64 and arm64." >&2
    exit 1
    ;;
esac

dest="$repo/.tools/golangci-lint$version"
path_hint() {
  # shellcheck disable=SC2016 # $PATH is for the user's shell to expand
  printf 'In your current shell run:\nexport PATH="%s/bin:$PATH"\n' "$dest"
}

if [[ -e "$dest" || -L "$dest" ]]; then
  if [[ "$("$dest/bin/golangci-lint" version --short 2>/dev/null)" == "$version" ]]; then
    echo "golangci-lint $version is already installed in $dest."
    path_hint
    exit 0
  fi
  echo "$dest exists but holds no working golangci-lint $version; inspect it, or remove it and run this script again." >&2
  exit 1
fi

mkdir -p "$repo/.tools"

stage=$(mktemp -d "$repo/.tools/golangci-lint-download.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT

release="golangci-lint-$version-linux-$arch"
archive="$stage/$release.tar.gz"

curl --fail --location --retry 3 --proto '=https' --tlsv1.2 \
  "https://github.com/golangci/golangci-lint/releases/download/v$version/$release.tar.gz" \
  -o "$archive"

echo "Verifying golangci-lint $version ($arch) SHA-256 checksum..."
printf '%s  %s\n' "$expected" "$archive" | sha256sum --check

tar -xzf "$archive" -C "$stage" "$release/golangci-lint"

mkdir -p "$stage/install/bin"
install -m 0755 "$stage/$release/golangci-lint" "$stage/install/bin/golangci-lint"

mv -T -- "$stage/install" "$dest"

"$dest/bin/golangci-lint" version
echo "golangci-lint $version installed in $dest."
path_hint
