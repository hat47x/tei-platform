#!/usr/bin/env bash
# Publisher署名・導入経路を実使い捨てPostgreSQLの読みと並べて通す証跡の
# 観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンと、使い捨ての
# PostgreSQL インスタンス（DSN を TEI_PLUGIN_SIGN_PG_DSN に、データベース名を
# TEI_PLUGIN_SIGN_PG_CONFIRM_ISOLATED に設定）が必要。CIでは
# tei-plugin-signature-real-pg-ci.yml がサービスコンテナで同じ手順を実行する。
set -euo pipefail

evdir="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$evdir/../../.." && pwd)"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
go build -o "$tei" ./cmd/tei
go run ./"$evdir"/evidencegen "$workdir/signed-1.0.0.sb1" "$workdir/signed-1.0.0.sig.json" \
  "$workdir/trust-directory.json" "$workdir/revocations.json"

dsn="$TEI_PLUGIN_SIGN_PG_DSN"
test -n "$dsn" || { echo "TEI_PLUGIN_SIGN_PG_DSN is empty" >&2; exit 1; }
test "$TEI_PLUGIN_SIGN_PG_CONFIRM_ISOLATED" = "tei_plugin_signature_e2e" || {
  echo "TEI_PLUGIN_SIGN_PG_CONFIRM_ISOLATED must name the disposable database" >&2; exit 1;
}

raw="$evdir/raw"
mkdir -p "$raw"
ws="$repo/reference/workspace"

# 01: 実DB読みのためのDDL。宣言から生成する（browse実PostgreSQL試験と同じ）。
"$tei" desired-schema -workspace "$ws" -database sales_core -provider postgres \
  -format sql > "$raw/01-desired-schema.sql"

# DDLとSeedを適用する小さなランナ（パッケージ内のhelperと同じ手順）。
go run ./"$evdir"/applyddl "$dsn" "$raw/01-desired-schema.sql" \
  "$repo/testdata/destination-order-change/seed-orders.sql" \
  "$repo/testdata/destination-order-change/seed.sql"

# 03: 実PostgreSQLから行を読む（JSON行）。宣言したQueryを通す。
TEI_VIEW_PG_DSN="$dsn" "$tei" view -workspace "$ws" \
  -application order_entry -pattern order_entry.recent_orders \
  -environment development -input from=2026-01-01T00:00:00Z \
  -format json > "$raw/03-real-db-read.json"

# 04: 署名なしの検査。signature 欄は現れず、notEstablished に
#     publisher-signature が残る（正直な観測）。
"$tei" plugin-package-verify -package "$workdir/signed-1.0.0.sb1" \
  > "$raw/04-verify-no-signature.json"

# 05: 台帳を供給した束縛。keyBinding.status=bound、boundTo に台帳の項目。
"$tei" plugin-package-verify -package "$workdir/signed-1.0.0.sb1" \
  -signature "$workdir/signed-1.0.0.sig.json" \
  -trusted-keys "$workdir/trust-directory.json" \
  > "$raw/05-verify-directory-bound.json"

# 06: 失効一覧に載っていない鍵は通常どおり検証される。evidencegen は
#     署名鍵と別の鍵を載せるので、過剰拒否でないことの観測は作り込みではない。
"$tei" plugin-package-verify -package "$workdir/signed-1.0.0.sb1" \
  -signature "$workdir/signed-1.0.0.sig.json" \
  -revocations "$workdir/revocations.json" \
  > "$raw/06-verify-unlisted-key-verifies.json"

# 07: install 計画。実Workspaceの宣言をCatalogに足したとき、Resolverが
#     何を解決に加えるかを返す。confirmationRequired は常に true。
"$tei" plugin-plan -workspace "$ws" -environment development \
  -action install -package "$workdir/signed-1.0.0.sb1" \
  > "$raw/07-plan-install.json"

echo "evidence raw outputs written under $raw"
