#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 || -z $1 ]]; then
    echo "Usage: $0 NEW_OUTPUT_DIRECTORY" >&2
    exit 2
fi

script=$(realpath -e -- "$0")
repo=$(CDPATH= cd -- "$(dirname -- "$script")/.." && pwd -P)
# Resolve the existing parent, not the destination: mkdir must reject even a
# dangling symlink or an empty directory at the requested destination.
parent=$(CDPATH= cd -- "$(dirname -- "$1")" && pwd -P)
out=$parent/$(basename -- "$1")
umask 077
mkdir -- "$out"
trap 'rm -rf -- "$out"' EXIT
trap 'exit 1' HUP INT TERM

bundle=weld-linux-amd64
stage=$out/$bundle
mkdir -m 755 -- "$stage" "$stage/bin"
cd -- "$repo"

# Use only the installed toolchain and cached modules. Ignore workspace settings
# and build flags from both the environment and the go env -w settings file.
export GOOS=linux GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0
export GOTOOLCHAIN=local GOWORK=off GOENV=off GOFLAGS= GOPROXY=off GONOPROXY=none GOSUMDB=off GOVCS='*:off'
# -mod=readonly can still write go.sum. Give Go disposable copies of both files.
cp -- go.mod "$out/build.mod"
cp -- go.sum "$out/build.sum"

stage_app() {
    local app=$1 pkg=$2 theme=$3 css
    go build -mod=readonly -modfile="$out/build.mod" -trimpath -buildvcs=false -o "$stage/bin/$app" "$pkg"
    chmod 755 -- "$stage/bin/$app"
    for css in base.css light.css dark.css; do
        install -D -m 644 -- "$theme/$css" "$stage/$theme/$css"
    done

    # Supply a default before the original arguments. Go's flag parser then
    # lets an explicit --theme-dir override it without parsing argv twice.
    {
        printf '#!/bin/sh\nset -eu\n'
        printf 'app=%s\ntheme=%s\n' "$app" "$theme"
        printf '%s\n' 'launcher=$(realpath -e -- "$0")' 'bundle=$(dirname -- "$launcher")' \
            'exec "$bundle/bin/$app" "--theme-dir=$bundle/$theme" "$@"'
    } > "$stage/$app"
    chmod 755 -- "$stage/$app"
}

stage_app prism ./cmd/prism themes/prism
stage_app demo ./cmd/demo themes/demo
stage_app onewindow ./examples/onewindow examples/onewindow/theme
stage_app splitbill ./examples/splitbill examples/splitbill/theme
install -d -m 755 -- "$stage/themes/catppuccin"
install -m 644 -- themes/catppuccin/{base.css,light.css,dark.css,LICENSE} "$stage/themes/catppuccin/"
rm -- "$out/build.mod" "$out/build.sum"
install -m 644 -- LICENSE THIRD_PARTY_NOTICES.md "$stage/"
install -D -m 644 -- internal/icons/LICENSE.txt "$stage/internal/icons/LICENSE.txt"

(
    cd -- "$stage"
    find . -type f ! -name SHA256SUMS -print0 | LC_ALL=C sort -z | xargs -0 sha256sum > SHA256SUMS
    chmod 644 SHA256SUMS
)
cd -- "$out"
tar --format=ustar --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner \
    -czf "$bundle.tar.gz" -- "$bundle"
sha256sum -- "$bundle.tar.gz" > SHA256SUMS
printf 'Created %s and SHA256SUMS in %s\n' "$bundle.tar.gz" "$out"
trap - EXIT
