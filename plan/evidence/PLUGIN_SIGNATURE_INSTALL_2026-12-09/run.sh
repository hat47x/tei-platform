#!/usr/bin/env bash
# Publisher署名検証と install・enable 計画を、実バイト列で通す証跡の観測手順。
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
go run ./"$evdir"/evidencegen "$workdir/signed-1.0.0.sb1" "$workdir/signed-1.0.0.sig.json" "$workdir/publisher-key.txt"

raw="$evdir/raw"
mkdir -p "$raw"

# 01: 署名なしの検査。-signature が無いので signature 欄は現れず、
#     notEstablished に publisher-signature が残る（正直な観測）。
"$tei" plugin-package-verify -package "$workdir/signed-1.0.0.sb1" \
  > "$raw/01-verify-no-signature.json"

# 02: 署名付きの検査。signature.status=verified、publisher が返り、
#     信頼の天井（publisher-key-binding は未束縛）は下がらない。
"$tei" plugin-package-verify -package "$workdir/signed-1.0.0.sb1" \
  -signature "$workdir/signed-1.0.0.sig.json" \
  > "$raw/02-verify-with-signature.json"

# 03: バイト列を1ビット改竄すると、拒否は完了した観測として返る
#     （exit 0、signature.status=refused、SIGNATURE_PACKAGE_DIGEST_MISMATCH）。
cp "$workdir/signed-1.0.0.sb1" "$workdir/tampered-1.0.0.sb1"
printf '\x01' | dd of="$workdir/tampered-1.0.0.sb1" bs=1 seek=$(($(stat -c%s "$workdir/tampered-1.0.0.sb1") - 2)) conv=notrunc
"$tei" plugin-package-verify -package "$workdir/tampered-1.0.0.sb1" \
  -signature "$workdir/signed-1.0.0.sig.json" \
  > "$raw/03-verify-tampered-refused.json"

# enable・install の観測用に、選択が1つのWorkspaceを書く。
ws="$workdir/workspace"
mkdir -p "$ws/plugins/tei-evidence-root" "$ws/plugins/tei-evidence-disabled" \
  "$ws/environments/development"
printf 'workspace: evidence_ws\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n' > "$ws/tei.workspace.yaml"
printf 'plugin tei.evidence.root v1.0.0 {\n    runtime builtin\n    provides deployment-executor runtime.evidence.root {\n        action application-start\n    }\n}\n' > "$ws/plugins/tei-evidence-root/plugin.tei"
printf 'plugin tei.evidence.disabled v1.0.0 {\n    runtime builtin\n    provides observation-provider observation.evidence.enable {\n    }\n}\n' > "$ws/plugins/tei-evidence-disabled/plugin.tei"
printf 'environment development {\n    plugin tei.evidence.root ^1\n}\n' > "$ws/environments/development/environment.tei"

# 04: enable の計画。additional[] に戻るプラグイン、optionalFeaturesGained[]
#     に得る能力、confirmationRequired=true（計画は自分を適用しない）。
"$tei" plugin-plan -workspace "$ws" -environment development \
  -action enable -plugin tei.evidence.disabled \
  > "$raw/04-plan-enable.json"

# 05: install の計画。コマンドが読んだバイト列を検証し、Additional に
#     何が加わるか、optionalFeaturesGained[] に何が得られるかを返す。
"$tei" plugin-plan -workspace "$ws" -environment development \
  -action install -package "$workdir/signed-1.0.0.sb1" \
  > "$raw/05-plan-install.json"

# 06: 同じIDがWorkspaceに既に宣言されているとき、installは拒否する。
#     計画は重複宣言のどちらかを選ばない（plan-tampered 理由）。
mkdir -p "$ws/plugins/tei-evidence-signed"
printf 'plugin tei.evidence.signed v1.0.0 {\n    runtime builtin\n    provides observation-provider observation.evidence.signed {\n    }\n}\n' > "$ws/plugins/tei-evidence-signed/plugin.tei"
"$tei" plugin-plan -workspace "$ws" -environment development \
  -action install -package "$workdir/signed-1.0.0.sb1" \
  > "$raw/06-plan-install-repeat-refused.json"

echo "evidence raw outputs written under $raw"
