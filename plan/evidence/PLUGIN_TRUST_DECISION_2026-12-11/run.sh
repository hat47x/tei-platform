#!/usr/bin/env bash
# 信頼の材料を決定の入口（導入判断・導入計画）へ通す証跡の観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンと、使い捨ての
# PostgreSQL（TEI_PLUGIN_SIGN_PG_DSN と TEI_PLUGIN_SIGN_PG_CONFIRM_ISOLATED を
# 設定）が必要。実DB読みの無い環境では 06 だけが失敗し、ほかは観測できる。
# 材料の生成は PLUGIN_SIGNATURE_REAL_PG_2026-12-10 の evidencegen を再利用する
# （同じ生成コードの複製を作らない）。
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

# 署名鍵を載せた失効一覧を作る（sidecar が名乗る鍵をそのまま使う）。
signed_key="$(node -e 'const s=require(process.argv[1]); process.stdout.write(s.publicKey)' "$workdir/signed-1.0.0.sig.json")"
printf '{"schemaVersion":"tei.plugin-revocation-list/v0","formatVersion":1,"entries":[{"publicKey":"%s","publisher":"publisher.trust","revokedAt":"2026-12-11T00:00:00Z"}]}\n' \
  "$signed_key" > "$workdir/revocations-signing-key.json"

# 01: 信頼の材料を渡さない install 計画。計画は作られ、snapshot の
#     trust.signature は "not-asked" になる——問いを省いた計画が署名済みに
#     見えない。
"$tei" plugin-plan -workspace "$ws" -environment development -action install \
  -package "$workdir/signed-1.0.0.sb1" > "$raw/01-plan-install-unasked.json"

# 02: 通る署名＋台帳を渡した install 計画。trust に質問の答え
#     （verified・署名者・鍵指紋・bound）が載る。
"$tei" plugin-plan -workspace "$ws" -environment development -action install \
  -package "$workdir/signed-1.0.0.sb1" -signature "$workdir/signed-1.0.0.sig.json" \
  -trusted-keys "$workdir/trust-directory.json" > "$raw/02-plan-install-verified-bound.json"

# 03: 署名鍵を載せた失効一覧を渡した install 計画。計画は作られず、
#     reasons[] に incoming-signature-refused が載る。**拒否は完了した観測**。
"$tei" plugin-plan -workspace "$ws" -environment development -action install \
  -package "$workdir/signed-1.0.0.sb1" -signature "$workdir/signed-1.0.0.sig.json" \
  -revocations "$workdir/revocations-signing-key.json" > "$raw/03-plan-install-refused.json"

# 04: 導入判断に材料を渡さない。signature 欄は現れない。
"$tei" plugin-package-adoption -workspace "$ws" -environment development \
  -package "$workdir/signed-1.0.0.sb1" > "$raw/04-adoption-unasked.json"

# 05: 導入判断に失効した署名の材料を渡す。verification の半分に
#     signature.status="refused" が載り、**adoption の答えは変わらない**。
"$tei" plugin-package-adoption -workspace "$ws" -environment development \
  -package "$workdir/signed-1.0.0.sb1" -signature "$workdir/signed-1.0.0.sig.json" \
  -revocations "$workdir/revocations-signing-key.json" > "$raw/05-adoption-refused-signature.json"

# 06: 同じ Workspace で実PostgreSQLの行を読む。決定の入口と実DB読みが
#     同じ版・同じバイナリで並んで成立することを示す。
TEI_VIEW_PG_DSN="${TEI_PLUGIN_SIGN_PG_DSN:-}" "$tei" view -workspace "$ws" \
  -application order_entry -pattern order_entry.recent_orders \
  -environment development -input from=2026-01-01T00:00:00Z \
  -format json > "$raw/06-real-db-read.json"

echo "evidence raw outputs written under $raw"
