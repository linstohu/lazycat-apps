#!/bin/sh
set -eu

if [ "$(uname -m)" != x86_64 ]; then
    printf '%s\n' 'This MetaCubeXD package requires AMD64.' >&2
    exit 1
fi

exec /lzcapp/pkg/content/bin/web-linux-amd64
