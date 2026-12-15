#!/bin/sh
set -eu
cd "$(dirname "$0")"

CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags='-s -w' -o gateway/content/bin/web-linux-amd64 ./gateway
