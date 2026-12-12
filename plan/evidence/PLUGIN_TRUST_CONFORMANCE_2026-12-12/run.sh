#!/usr/bin/env bash
# 適合性レポートと切替に信頼の材料を通す証跡の観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンが必要。
# 材料の生成は PLUGIN_SIGNATURE_REAL_PG_2026-12-10 の evidencegen を再利用する
# （同じ生成コードの複製を作らない）。この観測は読み取り専用で、Workspaceも
# リポジトリも変更しない。
set -euo pipefail

evdir="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$evdir/../../.." && pwd)"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
go build -o "$tei" ./cmd/tei
go run ./plan/evidence/PLUGIN_SIGNATURE_REAL_PG_2026-12-10/evidencegen \
  "$workdir/signed-1.0.0.sb1" "$workdir/signed-1.0.0.sig.json" \
  "$workdir/trust-directory.json" "$workdir/revocations-other.json"

raw="$evdir/raw"
mkdir -p "$raw"
ws="$repo/reference/workspace"
pkg="$workdir/signed-1.0.0.sb1"
sig="$workdir/signed-1.0.0.sig.json"

# 署名鍵を載せた失効一覧を作る（sidecar が名乗る鍵をそのまま使う）。
signed_key="$(node -e 'const s=require(process.argv[1]); process.stdout.write(s.publicKey)' "$sig")"
printf '{"schemaVersion":"tei.plugin-revocation-list/v0","formatVersion":1,"entries":[{"publicKey":"%s","publisher":"publisher.realpg","revokedAt":"2026-12-12T00:00:00Z"}]}\n' \
  "$signed_key" > "$workdir/revocations-signing-key.json"

# 01: 材料を渡さない適合性レポート。signature 段は not-attempted、checked[] に
#     入らず notChecked[] に入る。天井は署名の語を含む（問いの有無で動かない）。
"$tei" plugin-package-conformance -package "$pkg" -workspace "$ws" \
  -environment development > "$raw/01-conformance-unasked.json"

# 02: 通る署名＋台帳を渡した適合性レポート。signature 段は passed で、
#     要約が署名者と束縛（bound）を名指す。
"$tei" plugin-package-conformance -package "$pkg" -workspace "$ws" \
  -environment development -signature "$sig" \
  -trusted-keys "$workdir/trust-directory.json" \
  > "$raw/02-conformance-verified-bound.json"

# 03: 署名鍵を失効させた一覧を渡した適合性レポート。signature 段は failed、
#     コードは署名の SIGNATURE_KEY_REVOKED、firstFailure は signature。
"$tei" plugin-package-conformance -package "$pkg" -workspace "$ws" \
  -environment development -signature "$sig" \
  -revocations "$workdir/revocations-signing-key.json" \
  > "$raw/03-conformance-refused.json"

# 04: 材料を渡さない切替。targetTrust 欄は現れない（問いが無い）。
"$tei" plugin-package-switch -current "$pkg" -target "$pkg" -workspace "$ws" \
  -environment development > "$raw/04-switch-unasked.json"

# 05: target に失効した署名の材料を渡した切替。targetTrust.signature は
#     "refused"、switchable は 04 と変わらない（信頼は切替の答えを動かさない）。
"$tei" plugin-package-switch -current "$pkg" -target "$pkg" -workspace "$ws" \
  -environment development -signature "$sig" \
  -revocations "$workdir/revocations-signing-key.json" \
  > "$raw/05-switch-target-trust-refused.json"

echo "evidence raw outputs written under $raw"
