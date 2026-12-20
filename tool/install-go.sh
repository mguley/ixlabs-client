#!/usr/bin/env bash
#
# Installs the Go toolchain ixlabs-client is built with into .tools/go<version> in
# this repository, after checking the download against the SHA-256 checksum
# published at https://go.dev/dl/. Nothing outside the repository changes, so
# it needs no sudo. Running it again with Go installed changes nothing.
#
# To move to a new Go release, update version and both checksums here, the go
# directive in go.mod, and the version in the README.

set -euo pipefail

repo=$(cd -- "$(dirname -- "$0")/.." && pwd)
version=1.27.5

if [[ "$(uname -s)" != Linux ]]; then
  echo "This script supports Linux only; get Go $version from https://go.dev/dl/." >&2
  exit 1
fi

case "$(uname -m)" in
  x86_64)
    arch=amd64
    expected=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
    ;;
  aarch64|arm64)
    arch=arm64
    expected=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb
    ;;
  *)
    echo "This script supports Linux amd64 and arm64." >&2
    exit 1
    ;;
esac

dest="$repo/.tools/go$version"
path_hint() {
  # shellcheck disable=SC2016 # $PATH is for the user's shell to expand
  printf 'In your current shell run:\nexport PATH="%s/go/bin:$PATH"\n' "$dest"
}

if [[ -e "$dest" || -L "$dest" ]]; then
  # GOTOOLCHAIN=local: report this go binary's version, without switching
  # to another toolchain.
  if [[ "$(GOTOOLCHAIN=local "$dest/go/bin/go" env GOVERSION 2>/dev/null)" == "go$version" ]]; then
    echo "Go $version is already installed in $dest."
    path_hint
    exit 0
  fi
  echo "$dest exists but holds no working Go $version; inspect it, or remove it and run this script again." >&2
  exit 1
fi

mkdir -p "$repo/.tools"

stage=$(mktemp -d "$repo/.tools/go-download.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT

archive="$stage/go.tar.gz"
curl --fail --location --retry 3 --proto '=https' --tlsv1.2 "https://go.dev/dl/go$version.linux-$arch.tar.gz" -o "$archive"

echo "Verifying Go $version ($arch) SHA-256 checksum..."
printf '%s  %s\n' "$expected" "$archive" | sha256sum --check

tar -xzf "$archive" -C "$stage"
mkdir "$dest"
mv "$stage/go" "$dest/go"

GOTOOLCHAIN=local "$dest/go/bin/go" version
echo "Go $version installed in $dest."
path_hint
