#!/usr/bin/env bash
# 計画の事実集合を、適用の前に照合する証跡の観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンが必要。
# この観測は読み取り専用で、Workspaceもリポジトリも変更しない
# （作業用のディレクトリを一時的に作るだけである）。
set -euo pipefail

evdir="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$evdir/../../.." && pwd)"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
go build -o "$tei" ./cmd/tei
ref="$repo/reference/workspace"
raw="$evdir/raw"
mkdir -p "$raw"

# 01: 記録した計画と、いまの事実が同じ。移動は無く、天井に apply が残る。
"$tei" plugin-plan -workspace "$ref" -environment development \
  -action disable -plugin tei.database.oracle > "$workdir/plan-disable.json"
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$workdir/plan-disable.json" > "$raw/01-recheck-matches.json"

# 02: Workspaceのmanifestが動いた後の照合。source-fingerprint が移動として
#     現れ、recorded と current の両方が読める。**移動は拒否ではない**（ok は
#     真のまま）。
cp -R "$ref" "$workdir/changed"
printf '\n# recheck moved the manifest\n' >> "$workdir/changed/tei.workspace.yaml"
"$tei" plugin-plan-recheck -workspace "$workdir/changed" \
  -plan "$workdir/plan-disable.json" > "$raw/02-recheck-moved.json"

# 03: 記録した計画の digest を書き換えた照合。**計画として作られたものでは
#     ない**ので拒否される（INVALID_PLAN_DIGEST）。
cat > "$workdir/tampered.json" <<'EOF'
{"schemaVersion":"tei.cli.plugin-plan/v0","ok":true,"result":{"schemaVersion":"tei.operations.plugin-plan/v0","action":"disable","environment":"development","requested":{"action":"disable","plugin":"tei.database.oracle","environment":"development"},"candidates":["tei.database.oracle"],"additional":[],"unchanged":[],"optionalFeaturesLost":[],"optionalFeaturesGained":[],"optionalDependencyNotModelled":true,"unresolved":[],"cycles":[],"conflicts":[],"reasons":[],"confirmationRequired":false,"restartRequired":[],"regenerationRequired":[],"sourcesPreserved":true,"dataPreserved":true,"selectionChanged":false,"standardEditorAvailable":true,"snapshot":{"settingsVersion":null,"declarationFingerprint":"tampered","permission":"unknown"},"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000","authorityLimits":[],"notModelled":[]}}
EOF
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$workdir/tampered.json" > "$raw/03-recheck-digest-refused.json" || true

# 04: 記録した計画が incoming パッケージから作られたのに、その入力を渡さない
#     照合。**事実を作り直せない入力の問題**であり、移動ではない。
"$tei" plugin-package-materialize \
  -build-intent examples/first-plugin/build-intent.json \
  -build-catalog examples/first-plugin/build-catalog.json \
  -out "$workdir/incoming.sb1" > /dev/null
"$tei" plugin-plan -workspace "$ref" -environment development \
  -action install -package "$workdir/incoming.sb1" > "$workdir/plan-install.json"
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$workdir/plan-install.json" > "$raw/04-recheck-install-without-package.json" || true

# 05: 同じ入力を渡した install の照合。**12語すべてが比べられ**、同じなら
#     移動は無い。
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$workdir/plan-install.json" -package "$workdir/incoming.sb1" \
  > "$raw/05-recheck-install-matches.json"

echo "evidence raw outputs written under $raw"
