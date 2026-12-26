#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 || -z $1 ]]; then
    echo "Usage: $0 PACKAGE_OUTPUT_DIRECTORY" >&2
    exit 2
fi

bundle=weld-linux-amd64
out=$(CDPATH= cd -- "$1" && pwd -P)
# Only extract our own local build, not an archive from an untrusted source.
(cd -- "$out" && sha256sum --strict -c SHA256SUMS)
tmp=$(realpath -e -- "${TMPDIR:-/tmp}")
work=$(mktemp -d "$tmp/weld-package-smoke.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
trap 'exit 1' HUP INT TERM
mkdir -- "$work/extract here" "$work/unrelated cwd"
tar --no-same-owner --keep-old-files -xzf "$out/$bundle.tar.gz" -C "$work/extract here"
root="$work/relocated bundle"
mv -- "$work/extract here/$bundle" "$root"
(cd -- "$root" && sha256sum --strict -c SHA256SUMS)
cd -- "$work/unrelated cwd"

export LC_ALL=C SDL_VIDEODRIVER=dummy SDL_RENDER_DRIVER=software
export NO_AT_BRIDGE=1 DBUS_SESSION_BUS_ADDRESS=disabled: AT_SPI_BUS_ADDRESS=disabled:
unset DISPLAY WAYLAND_DISPLAY

fail() { echo "smoke: $*" >&2; exit 1; }
run_for() { timeout -k 2s "$@"; }
expect_status() {
    local expected=$1 status=0
    shift
    "$@" || status=$?
    [[ $status == "$expected" ]] || fail "expected exit $expected, got $status: $*"
}

for app in prism demo onewindow; do
    run_for 15s "$root/$app" --help > "$app help.txt" 2>&1
    grep -Fq -- '-theme-dir' "$app help.txt"
done

for app in prism demo; do
    for palette in light dark; do
        png="$app $palette.png"
        run_for 30s "$root/$app" --backend renderer --theme "$palette" --screenshot "$png"
        [[ $(file -b -- "$png") == "PNG image data,"* ]] || fail "expected PNG: $png"
    done
    if cmp -s -- "$app light.png" "$app dark.png"; then
        fail "$app's light and dark screenshots are identical"
    fi
    # Demo's screenshot mode short-circuits interaction smoke; run them separately.
    run_for 30s "$root/$app" --backend renderer --smoke-test

    cp -R -- "$root/themes/$app" "$app custom theme"
    run_for 30s "$root/$app" --backend renderer --theme-dir "$app custom theme" \
        --screenshot "$app custom.png"
    [[ $(file -b -- "$app custom.png") == "PNG image data,"* ]] || fail "expected custom PNG for $app"
    expect_status 1 run_for 15s "$root/$app" --backend renderer --theme-dir="missing $app theme" \
        --screenshot "$app missing.png" 2> "$app missing.log"
    grep -Fq -- "missing $app theme/base.css" "$app missing.log"
    [[ ! -e "$app missing.png" ]] || fail "$app wrote a screenshot after failing to load CSS"
done

# Demo rejects an explicit empty theme-dir as a flag error; omission uses the
# packaged default. Verify that the launcher does not discard an empty value.
expect_status 2 run_for 15s "$root/demo" --theme-dir= 2> 'demo flag.log'
grep -Fq -- 'theme directory must not be empty' 'demo flag.log'

# OneWindow has no one-shot mode. Verify it stays open with the shipped theme
# and that it tries to load the dark palette from an explicit override.
expect_status 124 run_for 2s "$root/onewindow" --backend renderer
mkdir -- 'onewindow custom theme'
cp -- "$root/examples/onewindow/theme/"{base,light}.css 'onewindow custom theme/'
expect_status 1 run_for 15s "$root/onewindow" --backend renderer \
    --theme-dir 'onewindow custom theme' 2> 'onewindow missing.log'
grep -Fq -- 'onewindow custom theme/dark.css' 'onewindow missing.log'

printf 'Headless smoke passed for Prism, Demo, and OneWindow.\n'
