#!/usr/bin/env bash
# 署名の作者側の入口（plugin-package-sign）の証跡観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンが必要。
# 鍵は観測用にこの手順の中で作る（署名の入口は鍵を生成しない——鍵の生成と
# 保管は利用者の運用である）。
set -euo pipefail

evdir="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$evdir/../../.." && pwd)"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
go build -o "$tei" ./cmd/tei
raw="$evdir/raw"
mkdir -p "$raw"
example="$repo/examples/first-plugin"

# 01: 署名する対象。正規のSB-1バイト列を、出荷する例から作る。
"$tei" plugin-package-materialize \
  -build-intent "$example/build-intent.json" \
  -build-catalog "$example/build-catalog.json" \
  -out "$workdir/package.sb1" > "$raw/01-materialize.json"

# 観測用の鍵対。秘密鍵はファイルへ、公開鍵は標準出力へ。
pub="$("$workdir/keygen" "$workdir/signing-key.txt" 2>/dev/null || true)"
if [ -z "${pub:-}" ]; then
  go build -o "$workdir/keygen" ./"$evdir"/keygen
  pub="$("$workdir/keygen" "$workdir/signing-key.txt")"
fi

# 02: 作者が自分の鍵で sidecar を作る。記録する時刻は呼び手が決められる。
"$tei" plugin-package-sign \
  -package "$workdir/package.sb1" -publisher publisher.author \
  -key "$workdir/signing-key.txt" -out "$workdir/package.sig.json" \
  -signed-at 2026-12-13T00:00:00Z > "$raw/02-sign.json"

# 03: 作者が自分の側で読み直す。渡す前に、署名が検査を通ることを確かめる。
"$tei" plugin-package-verify \
  -package "$workdir/package.sb1" -signature "$workdir/package.sig.json" \
  > "$raw/03-author-verify.json"

# 04: 利用者が自分の台帳に作者の鍵を載せ、同じ sidecar を束縛で問う。
printf '{"schemaVersion":"tei.plugin-trust-directory/v0","formatVersion":1,"entries":[{"publisher":"publisher.author","publicKey":"%s","addedAt":"2026-12-13T00:00:00Z"}]}\n' \
  "$pub" > "$workdir/trust-directory.json"
"$tei" plugin-package-verify \
  -package "$workdir/package.sb1" -signature "$workdir/package.sig.json" \
  -trusted-keys "$workdir/trust-directory.json" > "$raw/04-consumer-bound.json"

# 05: 正規形でないバイト列には署名しない。sidecar は作られない。
printf 'not a package' > "$workdir/broken.sb1"
"$tei" plugin-package-sign \
  -package "$workdir/broken.sb1" -publisher publisher.author \
  -key "$workdir/signing-key.txt" -out "$workdir/broken.sig.json" \
  > "$raw/05-refused-non-canonical.json" || true

# 06: 長さの違う鍵は拒否する（読み違えた鍵で署名しない）。
printf '00\n' > "$workdir/short-key.txt"
"$tei" plugin-package-sign \
  -package "$workdir/package.sb1" -publisher publisher.author \
  -key "$workdir/short-key.txt" -out "$workdir/short.sig.json" \
  > "$raw/06-refused-short-key.json" || true

# 07: 既存の sidecar は置き換えない。
"$tei" plugin-package-sign \
  -package "$workdir/package.sb1" -publisher publisher.author \
  -key "$workdir/signing-key.txt" -out "$workdir/package.sig.json" \
  > "$raw/07-refused-existing-out.json" || true

echo "evidence raw outputs written under $raw"
