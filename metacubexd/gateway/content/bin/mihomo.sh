#!/bin/sh
set -eu
umask 077

if [ "$#" -eq 1 ] && [ "$1" = -v ]; then
    exec /usr/local/bin/mihomo -v
fi

validate=false
if [ "${1:-}" = -t ]; then
    validate=true
    shift
fi

# The bundled supervisor always supplies the home directory and config path.
if [ "$#" -ne 4 ] || [ "$1" != -d ] || [ "$3" != -f ]; then
    printf '%s\n' 'Expected Mihomo arguments: [-t] -d HOME -f CONFIG' >&2
    exit 2
fi

prepare=/lzcapp/pkg/content/bin/web-linux-amd64
if [ "$validate" = true ]; then
    candidate=$(mktemp /run/metacubexd/mihomo-check.XXXXXXXX)
    trap 'rm -f "$candidate"' EXIT
    "$prepare" prepare-config "$4" "$candidate"

    # Keep the candidate private and let the supervisor signal Mihomo directly.
    exec 3<"$candidate"
    rm -f "$candidate"
    exec /usr/local/bin/mihomo -t -d "$2" -f /dev/fd/3
fi

# The agent uses loopback for readiness. The web service uses our private socket.
: "${CLASH_API_PORT:?Missing Mihomo control port}"
runtime="$2/.lazycat-mihomo.yaml"
"$prepare" prepare-config "$4" "$runtime"
rm -f /run/metacubexd/mihomo.sock
exec /usr/local/bin/mihomo \
    -ext-ctl "127.0.0.1:$CLASH_API_PORT" \
    -ext-ctl-unix /run/metacubexd/mihomo.sock -d "$2" -f "$runtime"
