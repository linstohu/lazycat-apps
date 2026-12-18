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

# The local LPK builder inspects the final base images in Docker's image store.
# BuildKit's cache alone is insufficient for this inspection.
base_images=$(awk '$1 == "FROM" { print $2 }' runtime/Dockerfile.fragment lzc-build.yml)
for base_image in $base_images; do
    cached_platform=$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$base_image" 2>/dev/null || :)
    if [ "$cached_platform" != linux/amd64 ]; then
        docker pull --platform linux/amd64 "$base_image"
    fi
done

version=$(awk '/^version: / { print $2 }' package.yml)
name="Obsync-$version-amd64.lpk"
mkdir -p dist
stage=$(mktemp -d "$PWD/dist/.release.XXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 1' HUP INT TERM

# Package a clean upstream tree without relying on the checkout's working files.
git -C "$source_dir" archive --output="$stage/source.tar" --format=tar "$upstream_commit"
mkdir -p "$stage/source/lazycat"
tar -xf "$stage/source.tar" -C "$stage/source"
rm "$stage/source.tar"
cp runtime/start-obsync runtime/config.toml "$stage/source/lazycat/"
printf '\n' >> "$stage/source/Dockerfile"
cat runtime/Dockerfile.fragment >> "$stage/source/Dockerfile"

cp package.yml lzc-manifest.yml lzc-deploy-params.yml lzc-build.yml icon.png "$stage/"
mkdir "$stage/content"
cp runtime/start-managed-obsync "$stage/content/"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GO111MODULE=off go build \
    -trimpath -ldflags='-s -w' -o "$stage/content/obsync-admin-gateway" ./runtime/gateway
if [ "$(lzc-cli --version)" = 'lzc-cli 2.0.9' ]; then
    release_cli=$(node tools/prepare-lzc-cli.mjs "$(command -v lzc-cli)" "$stage/cli")
    node "$release_cli" project release "$stage" -o "$stage/$name"
else
    lzc-cli project release "$stage" -o "$stage/$name"
fi

mkdir "$stage/verify"
tar -xf "$stage/$name" -C "$stage/verify" images
node tools/verify-embedded-images.mjs "$stage/verify/images"
lzc-cli lpk lint "$stage/$name"
mv -f "$stage/$name" "dist/$name"
printf 'dist/%s\n' "$name"
