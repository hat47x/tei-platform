#!/usr/bin/env bash
# 信頼材料（鍵台帳・失効一覧）の利用者側の入口の証跡観測手順。
#
# 前提: リポジトリのルートで実行する。go のツールチェーンが必要。
# 署名対象と sidecar は観測用の補助（keygen）がライブラリの関数で作る。
set -euo pipefail

evdir="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$evdir/../../.." && pwd)"
workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tei="$workdir/tei"
go build -o "$tei" ./cmd/tei
raw="$evdir/raw"
mkdir -p "$raw"
go build -o "$workdir/keygen" ./"$evdir"/keygen

# 観測用の材料: 正規のSB-1パッケージ、その sidecar、署名鍵。
pub="$("$workdir/keygen" "$workdir/pkg.sb1" "$workdir/pkg.sig.json" "$workdir/sign.txt")"

# 01: 人がエディタで書いた整形式JSON。中身は正しいが、正準形ではないので拒否される。
node -e '
const fs = require("fs");
const [out, pub] = [process.argv[1], process.argv[2]];
const doc = {
  schemaVersion: "tei.plugin-trust-directory/v0",
  formatVersion: 1,
  entries: [{ publisher: "publisher.trustmat", publicKey: pub, addedAt: "2026-12-14T00:00:00Z" }],
};
fs.writeFileSync(out, JSON.stringify(doc, null, 2) + "\n");
' "$workdir/hand-written.json" "$pub"
"$tei" plugin-package-verify -package "$workdir/pkg.sb1" -signature "$workdir/pkg.sig.json" \
  -trusted-keys "$workdir/hand-written.json" > "$raw/01-hand-written-directory-refused.json" || true

# 02: 道具が同じ主張から正準台帳を作る。
"$tei" plugin-trust-directory -entry "publisher.trustmat=$pub" \
  -out "$raw/02-trust-directory.json" -added-at 2026-12-14T00:00:00Z \
  > "$raw/02-trust-directory-report.json"

# 03: その台帳をそのまま利用者の束縛の問いへ渡すと、bound が返る。
"$tei" plugin-package-verify -package "$workdir/pkg.sb1" -signature "$workdir/pkg.sig.json" \
  -trusted-keys "$raw/02-trust-directory.json" > "$raw/03-verify-bound.json"

# 04: 既存の正準台帳に、二つ目の鍵を足して育てる。
other="$(node -e 'process.stdout.write(require("crypto").randomBytes(32).toString("hex"))')"
"$tei" plugin-trust-directory -from "$raw/02-trust-directory.json" \
  -entry "publisher.second=$other" -out "$raw/04-trust-directory-grown.json" \
  > "$raw/04-trust-directory-grown-report.json"

# 05: 既にある組を足そうとすると拒否される（黙って重複を解消しない）。
"$tei" plugin-trust-directory -from "$raw/02-trust-directory.json" \
  -entry "publisher.trustmat=$pub" -out "$workdir/duplicate.json" \
  > "$raw/05-duplicate-pair-refused.json" || true

# 06: 道具が失効一覧を正準形で作る（鍵は publisher=hex 記法でもよい）。
"$tei" plugin-revocation-list -revoked-key "publisher.trustmat=$pub" \
  -out "$raw/06-revocation-list.json" -revoked-at 2026-12-14T00:00:00Z \
  > "$raw/06-revocation-list-report.json"

# 07: その一覧をそのまま署名検査へ渡すと、載った鍵の署名が refused になる。
"$tei" plugin-package-verify -package "$workdir/pkg.sb1" -signature "$workdir/pkg.sig.json" \
  -revocations "$raw/06-revocation-list.json" > "$raw/07-signature-refused-by-written-list.json"

# 08: 既に載っている鍵を足そうとすると拒否される。
"$tei" plugin-revocation-list -from "$raw/06-revocation-list.json" \
  -revoked-key "$pub" -out "$workdir/duplicate-list.json" \
  > "$raw/08-duplicate-key-refused.json" || true

# 09: 既存の文書は置き換えない（利用者が他の入口へ渡している写しを黙って替えない）。
"$tei" plugin-trust-directory -entry "publisher.third=$other" \
  -out "$raw/02-trust-directory.json" > "$raw/09-existing-out-refused.json" || true

echo "evidence raw outputs written under $raw"
