#!/usr/bin/env bash
# switch.sh <as-is|dsh07|c07>, from the root of the checked tree
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); d=tools/reference-first-web-target
if [ "$1" != as-is ]; then
  cp "$here/recovery_$1.go.txt" internal/targetgen/screen_recovery.go
  sed -i 's/screenRecoveryResult(form, view); }/screenRecoveryResult(form, view, stale); }/' internal/targetgen/screen.go
  grep -q 'screenRecoveryResult(form, view, stale); }' internal/targetgen/screen.go
fi
cp "$here/review03n_test.go.txt" $d/zz_review03n_test.go; cp "$here/review03n.mjs" $d/testdata/
f=$(grep -l "^func runWriterPair" $d/*_test.go)
sed -i 's/^\tcheckWriterRecovery(t, p)$/\tif true {\n\t\treview03nSwitch(t, p, sessionKey, csrfIssuer)\n\t\treturn\n\t}\n&/; s/^\t\tcfg\["writer"\] = writer$/&\n\t\tcfg["links"] = map[string]string{"editor": "subject-order-editor", "editor2": "subject-order-editor", "viewer": "subject-order-viewer"}/; s/\[\]string{"forward", "reverse", "legacy"}/[]string{"forward"}/' $f
[ "$(grep -c 'review03nSwitch\|cfg\["links"\]\|\[\]string{"forward"}' $f)" = 3 ]
sed '/^for scenario in forward reverse legacy; do$/{x;s/^/x/;/^xx$/{x;Q};x}' $d/run-writer-pair.sh > $d/zz-switch.sh
bash $d/zz-switch.sh
