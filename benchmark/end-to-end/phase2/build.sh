#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
out="$root/benchmark/.local/phase2"
mkdir -p "$out"
git -C "$root" archive fff7a7c1541173ff4c1b894a770d84168c419558 | tar -x -C "$out"
cd "$out"
for app in coordinator worker; do
    go build -o "$out/$app" "./cmd/$app"
done
go build -o "$out/golem-driver" "$here/driver.go"
