#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
out="$root/benchmark/.local/phase3"
mkdir -p "$out"
cd "$root"
for app in coordinator worker; do
    go build -o "$out/$app" "./cmd/$app"
done
go build -o "$out/golem-driver" "$here/driver.go"
