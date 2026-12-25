#!/usr/bin/env bash
set -euo pipefail
f=tools/reference-first-web-target/main.go
sed -i 's/^\t\tHandler: handler,$/\t\tHandler: review03sDeadline(handler),/' $f
[ "$(grep -c review03sDeadline $f)" = 1 ]
go test -count=1 -v -run '^TestReview03S' ./tools/reference-first-web-target
