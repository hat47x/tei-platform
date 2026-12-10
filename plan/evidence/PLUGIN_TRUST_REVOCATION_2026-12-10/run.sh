#!/usr/bin/env bash
# 鍵台帳（trust-directory）と失効一覧（revocation list）を、実バイト列で通す
# 証跡の観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンが必要。
# この実行は読み取り専用観測で、Workspace もリポジトリも変更しない
# （作業用のディレクトリを一時的に作るだけである）。
set -euo pipefail

evdir="$(cd "$(dirname "$0")" && pwd)"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
go build -o "$tei" ./cmd/tei
go run ./"$evdir"/evidencegen "$workdir/trust-1.0.0.sb1" "$workdir/trust-1.0.0.sig.json" \
  "$workdir/trust-directory.json" "$workdir/revocations.json"

raw="$evdir/raw"
mkdir -p "$raw"

# 01: 台帳を供給した束縛。-signature -trusted-keys で、台帳が保証する鍵の
#     署名は keyBinding.status=bound になり、boundTo に台帳の項目が返る。
"$tei" plugin-package-verify -package "$workdir/trust-1.0.0.sb1" \
  -signature "$workdir/trust-1.0.0.sig.json" \
  -trusted-keys "$workdir/trust-directory.json" \
  > "$raw/01-verify-directory-bound.json"

# 02: 失効一覧に載っていない鍵は通常どおり検証される。**失効一覧は
#     過剰に拒否しない**。evidencegen は載せる鍵として署名鍵と別の鍵を
#     生成するので、この観測の正直さは作り込みではなく実測である。
"$tei" plugin-package-verify -package "$workdir/trust-1.0.0.sb1" \
  -signature "$workdir/trust-1.0.0.sig.json" \
  -revocations "$workdir/revocations.json" \
  > "$raw/02-verify-unlisted-key-verifies.json"

# 03: 署名鍵を載せた失効一覧を供給すると、signature.status=refused と
#     SIGNATURE_KEY_REVOKED が返る。拒否は完了した観測（exit 0）。
signed_key="$(node -e 'const s=require(process.argv[1]); process.stdout.write(s.publicKey)' "$workdir/trust-1.0.0.sig.json")"
cat > "$workdir/revocations-with-signing-key.json" <<EOF
{"schemaVersion":"tei.plugin-revocation-list/v0","formatVersion":1,"entries":[{"publicKey":"$signed_key","publisher":"publisher.trust","revokedAt":"2026-12-10T00:00:00Z"}]}
EOF
"$tei" plugin-package-verify -package "$workdir/trust-1.0.0.sb1" \
  -signature "$workdir/trust-1.0.0.sig.json" \
  -revocations "$workdir/revocations-with-signing-key.json" \
  > "$raw/03-verify-revoked-refused.json"

# 04: 同じ組が台帳と反復フラグの両方に現れると入力失敗（exit 2）になる。
#     呼び手の意図は一通りでなければならない。
"$tei" plugin-package-verify -package "$workdir/trust-1.0.0.sb1" \
  -signature "$workdir/trust-1.0.0.sig.json" \
  -trusted-keys "$workdir/trust-directory.json" \
  -trusted-key "publisher.trust=$signed_key" \
  > "$raw/04-both-sources-refused.json"

echo "evidence raw outputs written under $raw"
