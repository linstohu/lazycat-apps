#!/bin/sh
set -eu
cd "$(dirname "$0")"

usage() {
    printf '%s\n' 'Usage: ./release.sh amd64 [--image registry.lazycat.cloud/...:tag]' >&2
    exit 2
}

[ "${1:-}" = amd64 ] || usage

stage=$(mktemp -d "${TMPDIR:-/tmp}/metacubexd-lpk.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

case "$#" in
    1)
        upstream='ghcr.io/metacubex/metacubexd-server@sha256:614e120fc1a653f6bcd633f18ea4ddcac0a8578906109dc39fbc2d6bdfb2972e'
        printf '%s\n' 'Copying the pinned AMD64 image to the Lazycat registry.' >&2
        (
            copy_status=0
            lzc-cli appstore copy-image --arch amd64 --trace-level verbose "$upstream" 2>&1 || copy_status=$?
            printf '%s\n' "$copy_status" > "$stage/copy.status"
        ) | tee "$stage/copy.log"
        copy_status=$(cat "$stage/copy.status")
        [ "$copy_status" -eq 0 ] || exit "$copy_status"

        image=$(awk '
            /^[[:space:]]*(uploaded:|lazycat-registry:)[[:space:]]*/ {
                sub(/^[[:space:]]*(uploaded:|lazycat-registry:)[[:space:]]*/, "")
                sub(/[[:space:]]+$/, "")
                image = $0
            }
            END { print image }
        ' "$stage/copy.log")
        ;;
    3)
        [ "$2" = --image ] || usage
        image=$3
        ;;
    *) usage ;;
esac

case "$image" in
    *[!a-zA-Z0-9._/@:-]*)
        printf '%s\n' 'The registry returned an invalid image reference.' >&2
        exit 1
        ;;
esac
case "$image" in
    registry.lazycat.cloud/*/*:*) ;;
    *)
        printf '%s\n' 'A versioned image under registry.lazycat.cloud is required to build the LPK.' >&2
        exit 1
        ;;
esac

version=$(sed -n 's/^version: *//p' package.yml)
name="MetaCubeXD-$version-amd64.lpk"

cp lzc-build.yml package.yml build.sh icon.png go.mod go.sum "$stage/"
cp -R gateway "$stage/"
cp LICENSE "$stage/gateway/content/LICENSE-LPK"
rm -f "$stage"/gateway/content/bin/web-linux-*
sed "s|@MIRRORED_IMAGE@|$image|g" lzc-manifest.yml.in > "$stage/lzc-manifest.yml"

lzc-cli project release "$stage" -o "$stage/$name"
lzc-cli lpk lint "$stage/$name"
mv -f "$stage/$name" "./$name"
printf 'Built %s using %s\n' "$name" "$image"
