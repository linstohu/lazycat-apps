#!/bin/sh
set -eu

cd "$(dirname "$0")"
source_dir=${OBSYNC_SOURCE:-../../obsync}
upstream_commit=cc771d7158e177aaae53c606b95c25409aab49009f87010bd9d4fed09e1a901a
if ! git -C "$source_dir" cat-file -e "$upstream_commit^{commit}" 2>/dev/null; then
    printf 'Obsync commit %s is unavailable in %s. Set OBSYNC_SOURCE to a checkout containing it.\n' \
        "$upstream_commit" "$source_dir" >&2
    exit 1
fi

version=$(awk '/^version: / { print $2 }' package.yml)
name="Obsync-$version-amd64.lpk"
mkdir -p dist
stage=$(mktemp -d "$PWD/dist/.release.XXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 1' HUP INT TERM

# Debian 12.15 slim and CouchDB 3.5.3 Linux/amd64 image manifests.
debian_source=docker.io/library/debian@sha256:311f7a192fd9a92b165a86b32fa3aae9005b11849bfb1db2d4fd784559ee464f
couchdb_source=docker.io/library/couchdb@sha256:ab6a15465b006104bb3c54c59ea4250ed6534cbc15f4f4ff02c98e6188e7d2eb

mirror_image() {
    image=$1
    source_image=$2
    if [ -z "$image" ]; then
        (
            copy_status=0
            lzc-cli appstore copy-image --arch amd64 --trace-level verbose "$source_image" 2>&1 || copy_status=$?
            printf '%s\n' "$copy_status" > "$stage/copy.status"
        ) | tee "$stage/copy.log" >&2
        copy_status=$(cat "$stage/copy.status")
        [ "$copy_status" -eq 0 ] || return "$copy_status"
        image=$(awk '/^[[:space:]]*(uploaded:|lazycat-registry:)[[:space:]]*/ {
            sub(/^[[:space:]]*(uploaded:|lazycat-registry:)[[:space:]]*/, "")
            sub(/[[:space:]]+$/, "")
            image = $0
        } END { print image }' "$stage/copy.log")
    fi

    if ! printf '%s\n' "$image" | LC_ALL=C awk '
        NR == 1 && /^registry\.lazycat\.cloud\/[a-zA-Z0-9._\/-]+:[a-f0-9]+$/ { valid = 1 }
        END { exit ! (NR == 1 && valid) }
    '; then
        printf 'Expected a versioned Lazycat registry image for %s.\n' "$source_image" >&2
        return 1
    fi
    printf '%s\n' "$image"
}

debian_image=$(mirror_image "${OBSYNC_DEBIAN_IMAGE:-}" "$debian_source")
couchdb_image=$(mirror_image "${OBSYNC_COUCHDB_IMAGE:-}" "$couchdb_source")

# Package a clean upstream tree without relying on the checkout's working files.
git -C "$source_dir" archive --output="$stage/source.tar" --format=tar "$upstream_commit"
mkdir "$stage/source" "$stage/content"
tar -xf "$stage/source.tar" -C "$stage/source"
rm "$stage/source.tar"
printf '\n' >> "$stage/source/Dockerfile"
cat runtime/Dockerfile.fragment >> "$stage/source/Dockerfile"
docker buildx build --platform linux/amd64 --target lazycat-export \
    --output "type=local,dest=$stage/content" "$stage/source"

cp package.yml lzc-deploy-params.yml lzc-build.yml icon.png "$stage/"
sed -e "s|@DEBIAN_IMAGE@|$debian_image|g" -e "s|@COUCHDB_IMAGE@|$couchdb_image|g" \
    lzc-manifest.yml.in > "$stage/lzc-manifest.yml"
cp runtime/start-obsync runtime/start-managed-obsync "$stage/content/"
cp runtime/config.toml "$stage/content/obsync.toml"
cp "$stage/source/LICENSE" "$stage/content/LICENSE-Obsync"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GO111MODULE=off go build \
    -trimpath -ldflags='-s -w' -o "$stage/content/obsync-admin-gateway" ./runtime/gateway

lzc-cli project lint "$stage"
lzc-cli project release "$stage" -o "$stage/$name"
lzc-cli lpk lint "$stage/$name"
mv -f "$stage/$name" "dist/$name"
printf 'dist/%s\n' "$name"
