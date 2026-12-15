#!/bin/sh
set -eu
umask 077

if [ "$(uname -m)" != x86_64 ]; then
    printf '%s\n' 'This MetaCubeXD package requires AMD64.' >&2
    exit 1
fi

: "${CONTROL_TOKEN:?Missing MetaCubeXD control token}"
: "${CLASH_SECRET:?Missing Mihomo control secret}"

mkdir -p /run/metacubexd /data
chmod 0700 /run/metacubexd /data
rm -f /run/metacubexd/control.sock

node /lzcapp/pkg/content/bin/initialize-profile.cjs

# Keep upstream's process supervision. Its shutdown hook stops Mihomo before exit.
exec /sbin/tini -- /docker-entrypoint.sh
