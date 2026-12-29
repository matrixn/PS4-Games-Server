#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p dist runtime/packages
make docker IMAGE=ps4-games-server TAG=local
image=ps4-games-server:local
id=$(docker run --rm -d "$image")
trap 'docker rm -fv "$id" >/dev/null 2>&1 || true' EXIT
for attempt in {1..15}; do
    if docker exec "$id" ps4-server health -config /config/config.json; then
        docker save -o dist/ps4-games-server-local.tar "$image"
        exit 0
    fi
    sleep 1
done
echo "Container failed health check" >&2
exit 1
