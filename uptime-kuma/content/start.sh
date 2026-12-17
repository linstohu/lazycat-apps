#!/bin/sh
set -eu

cd /app
exec /usr/bin/dumb-init --single-child -- node /lzcapp/pkg/content/start.cjs
