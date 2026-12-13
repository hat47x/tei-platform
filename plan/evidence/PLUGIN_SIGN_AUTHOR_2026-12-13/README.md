# 署名の作者側の入口を、製品CLIだけで通す（2026-12-13）

- 対象: 設計 [PLUGIN_SIGN_AUTHOR_ENTRY_2026-12-13.md](../../design/PLUGIN_SIGN_AUTHOR_ENTRY_2026-12-13.md)（実装済み）
- 位置づけ: **実CLIの観測**。利用者側の検査・束縛・失効は前の証跡で確立した。この証跡は、**作者が製品CLIだけで sidecar を作り、利用者が同じCLIで同じ答えを得る**ことを通す
- 観測した版: origin/main を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)（鍵は観測用に [keygen](keygen/main.go) で作る。**署名の入口は鍵を生成しない**）

## 何を確かめたか

**作者が自分の ed25519 鍵で sidecar を作れる**こと、その sidecar が**利用者の `-signature` で同じ答えになる**こと、**正規形でないバイト列には署名しない**こと、**秘密鍵が応答に出ない**ことを、実CLIで固定する。

## 観測した結果

| 観測 | 結果 | 生データ |
| --- | --- | --- |
| 01 署名対象の材料化 | `verified:true`（正規のSB-1バイト列） | [`raw/01-materialize.json`](raw/01-materialize.json) |
| 02 作者が署名 | `ok:true`・`written:true`・`publisher:"publisher.author"`・`publicKeyFingerprint:"sha256:f20849c0…"`・`signedAt:"2026-12-13T00:00:00Z"`（`-signed-at` が記録される） | [`raw/02-sign.json`](raw/02-sign.json) |
| 03 作者が自分で読み直す | `verified:true`・`signature.status:"verified"`・`publisher:"publisher.author"`（**渡す前に検査を通る**） | [`raw/03-author-verify.json`](raw/03-author-verify.json) |
| 04 利用者が台帳で束縛を問う | `verified:true`・`signature.status:"verified"`・**`keyBinding.status:"bound"`**（作者の鍵を利用者の台帳に載せた） | [`raw/04-consumer-bound.json`](raw/04-consumer-bound.json) |
| 05 正規形でないバイト列に署名 | **`INVALID_ARGUMENT`**（終了コード2）。`broken.sig.json` は**作られない** | [`raw/05-refused-non-canonical.json`](raw/05-refused-non-canonical.json) |
| 06 長さの違う鍵で署名 | **`INVALID_ARGUMENT`**「a 32-byte seed or a 64-byte private key is expected」 | [`raw/06-refused-short-key.json`](raw/06-refused-short-key.json) |
| 07 既存の sidecar に署名 | **`INPUT_LOAD_FAILED`**「refusing to write … (remove it first to replace it)」 | [`raw/07-refused-existing-out.json`](raw/07-refused-existing-out.json) |

## 観測で見つかったことがら

**作者と利用者の語彙が一つである。** 03 と 04 は同じ `signature.status` と `publisher` を返し、04 では利用者の台帳が `keyBinding` を答えに加える。**作者が作った sidecar を、利用者が同じCLIで読む**——作者側の入口を足しても語彙は増えない。

**拒否の3つが別の答えになる。** 05 は「署名する対象が正規形でない」（`INVALID_ARGUMENT` と検証の拒否コード）、06 は「鍵が想定の長さでない」、07 は「書き先が既にある」（`INPUT_LOAD_FAILED`）。**呼び手はどれを直すかを読める**。

**秘密鍵は応答に出ない。** 02 の応答が持つのは `publicKeyFingerprint` だけであり、sidecar が公開鍵を持つのは公開の事実である。**応答に秘密鍵の hex が現れないことを試験でも固定している**。

## 確立したこと・残すこと

- 確立した: 作者が製品CLIで sidecar を作れること、その sidecar が利用者の `-signature`・`-trusted-keys` で同じ答えになること、正規形でないバイト列・長さの違う鍵・既存ファイルの拒否、秘密鍵を出力しないこと
- 残す: **鍵の生成と保管**（利用者の運用。CLIは渡された鍵を読むだけ）、適用（#2550/#2553）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）
