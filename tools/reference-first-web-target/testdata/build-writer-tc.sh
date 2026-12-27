#!/usr/bin/env bash
# Build a local, disposable traffic-control helper from the trusted Linux
# installation. Never send checkout files or credentials into the build.
set -euo pipefail
dir=$(mktemp -d)
trap 'rm -rf -- "$dir"' EXIT
tc=/usr/sbin/tc
[[ -x $tc ]]
ldd "$tc" | awk '{for(i=1;i<=NF;i++) if ($i ~ /^\//)print $i}' |
    while read -r lib; do cp -L --parents "$lib" "$dir"; done
cp -L --parents "$tc" "$dir"
printf 'FROM scratch\nCOPY . /\nENTRYPOINT ["/usr/sbin/tc"]\n' > "$dir/Dockerfile"
docker build --quiet "$dir"
