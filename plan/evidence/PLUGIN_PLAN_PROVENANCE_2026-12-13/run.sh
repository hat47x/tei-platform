#!/usr/bin/env bash
# 計画の事実集合に「出所」を記録し、照合が代用ではなく拒否で答える証跡の観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンが必要。
# この観測は読み取り専用で、Workspaceもリポジトリも変更しない。
set -euo pipefail

evdir="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$evdir/../../.." && pwd)"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
go build -o "$tei" ./cmd/tei
ref="$repo/reference/workspace"
index="$repo/plan/NOW.md"
raw="$evdir/raw"
mkdir -p "$raw"

# 01: manifest から作った計画。sourceFingerprintProvenance は "manifest"。
"$tei" plugin-plan -workspace "$ref" -environment development \
  -action disable -plugin tei.database.oracle > "$raw/01-plan-manifest-provenance.json"

# 02: Source Index から作った計画。同じ欄に index の digest が入り、
#     provenance は "source-index"。
"$tei" plugin-plan -workspace "$ref" -environment development \
  -action disable -plugin tei.database.oracle -source-index "$index" \
  > "$raw/02-plan-index-provenance.json"

# 03: 二つの lock から作った update 計画。pluginLockFingerprint と
#     targetLockFingerprint の両方が記録される。
"$tei" plugin-lock -workspace "$ref" -environment development > "$workdir/lock.json"
"$tei" plugin-plan -workspace "$ref" -environment development \
  -action update -plugin tei.database.postgres \
  -plugin-lock "$workdir/lock.json" -target-lock "$workdir/lock.json" \
  > "$raw/03-plan-update-two-locks.json"

# 04: manifest の記録に index を渡した照合。**別の事実**を比べることになるので
#     入力エラーで拒否する（移動ではない）。
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$raw/01-plan-manifest-provenance.json" -source-index "$index" \
  > "$raw/04-recheck-substituted-provenance.json" || true

# 05: index の記録に index を渡さなかった照合。**再構築できない**ので入力
#     エラーで拒否する。
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$raw/02-plan-index-provenance.json" \
  > "$raw/05-recheck-missing-index.json" || true

# 06: 記録が名指す出所をそのまま渡した照合。事実が同じなので matches。
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$raw/02-plan-index-provenance.json" -source-index "$index" \
  > "$raw/06-recheck-index-matches.json"

# 07: 二つの lock の記録に -target-lock を渡さなかった照合。diff を支える事実が
#     欠けるので入力エラーで拒否する。
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$raw/03-plan-update-two-locks.json" -plugin-lock "$workdir/lock.json" \
  > "$raw/07-recheck-missing-target-lock.json" || true

# 08: 記録した二つの lock をそのまま渡した照合。matches。
"$tei" plugin-plan-recheck -workspace "$ref" \
  -plan "$raw/03-plan-update-two-locks.json" \
  -plugin-lock "$workdir/lock.json" -target-lock "$workdir/lock.json" \
  > "$raw/08-recheck-two-locks-matches.json"

echo "evidence raw outputs written under $raw"
