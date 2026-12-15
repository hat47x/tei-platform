# 信頼材料を製品CLIで正準文書として作る（2026-12-14）

- 対象: 設計 [PLUGIN_TRUST_MATERIAL_AUTHORING_2026-12-14.md](../../design/PLUGIN_TRUST_MATERIAL_AUTHORING_2026-12-14.md)（実装済み）
- 位置づけ: **実CLIの観測**。作者側の署名（[PLUGIN_SIGN_AUTHOR_2026-12-13](../PLUGIN_SIGN_AUTHOR_2026-12-13/README.md)）で輪の片側を閉じた。この証跡は、**利用者が自分の信頼材料を正準文書として作れる**ことを通す
- 観測した版: origin/main を親に、この証跡を加えた作業tree
- 観測手順: [run.sh](run.sh)（署名対象と sidecar は観測用の [keygen](keygen/main.go) がライブラリの関数で作る）

## 何を確かめたか

**人が書いた整形式JSONは拒否され、道具が作った同じ主張の文書は受理される**こと、**作った文書が下流でそのまま効く**こと（束縛は `bound`、失効は `refused`）、**重複と既存ファイルを拒否する**ことを実CLIで固定する。

## 観測した結果

| 観測 | 結果 | 生データ |
| --- | --- | --- |
| 01 人が書いた整形式JSONを `-trusted-keys` に渡す | **`INVALID_ARGUMENT`／`TRUST_DIRECTORY_NOT_CANONICAL`**「trust directory is not the canonical serialization of itself」。**中身は正しく、形だけが違う** | [`raw/01-hand-written-directory-refused.json`](raw/01-hand-written-directory-refused.json) |
| 02 道具が同じ主張から台帳を作る | `ok:true`・`written:true`・`entryCount:1`。出力は**コンパクトJSON＋末尾1改行**（正準形） | [`raw/02-trust-directory-report.json`](raw/02-trust-directory-report.json) と [`raw/02-trust-directory.json`](raw/02-trust-directory.json) |
| 03 その台帳を束縛の問いへ渡す | `verified:true`・`signature.status:"verified"`・**`keyBinding.status:"bound"`** | [`raw/03-verify-bound.json`](raw/03-verify-bound.json) |
| 04 既存の正準台帳に二つ目の鍵を足す | `ok:true`・`entryCount:2`。既存の項目は記録ごと引き継がれる | [`raw/04-trust-directory-grown-report.json`](raw/04-trust-directory-grown-report.json) と [`raw/04-trust-directory-grown.json`](raw/04-trust-directory-grown.json) |
| 05 既にある組を足す | **`INVALID_ARGUMENT`**「the pair … is already in the trust directory; adding it again would make the caller's intent two ways」 | [`raw/05-duplicate-pair-refused.json`](raw/05-duplicate-pair-refused.json) |
| 06 道具が失効一覧を作る（`publisher=hex` 記法） | `ok:true`・`written:true`・`entryCount:1` | [`raw/06-revocation-list-report.json`](raw/06-revocation-list-report.json) と [`raw/06-revocation-list.json`](raw/06-revocation-list.json) |
| 07 その一覧を署名検査へ渡す | `verified:true`・**`signature.status:"refused"`**（`SIGNATURE_KEY_REVOKED`）。**作った一覧がそのまま効く** | [`raw/07-signature-refused-by-written-list.json`](raw/07-signature-refused-by-written-list.json) |
| 08 既に載っている鍵を足す | **`INVALID_ARGUMENT`**「the key … is already in the revocation list」 | [`raw/08-duplicate-key-refused.json`](raw/08-duplicate-key-refused.json) |
| 09 既存の台帳に上書き | **`INPUT_LOAD_FAILED`**「refusing to write …」 | [`raw/09-existing-out-refused.json`](raw/09-existing-out-refused.json) |

## 観測で見つかったことがら

**同じ中身でも、形が違うと使えない。** 01 と 03 は**同じ主張**（同じ Publisher と同じ鍵）である。01 は人間がエディタで書いた形なので拒否され、03 は道具が正準形で書いたので受理され、束縛まで答えた。**正準性は「同じ意図は同じバイト列」を保証する規約**であり、緩めるべきではない——だから道具が書く。

**書いた文書が下流で効くことが、この入口の意味である。** 03 の `bound` と 07 の `refused` は、道具の出力をそのまま利用者の検査へ渡した結果である。**読めるだけでなく、答えを動かす**。

**拒否の3つが別の答えになる。** 05 は「その組は既にある」、08 は「その鍵は既に載っている」、09 は「書き先が既にある」。**どれも呼び手の意図が二通りに読める状態を作らないための拒否**であり、文言がそれぞれ何が問題かを名指す。

## 確立したこと・残すこと

- 確立した: 利用者が製品CLIで正準の台帳・失効一覧を作れること、手書きの整形式JSONが拒否されることの実測、書く前の自己検証、既存ファイルの非置換、既にある組・鍵の拒否、作った文書が下流で効くこと
- 残す: **鍵の生成と保管・失効の伝播**（運用）、適用（#2550/#2553）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）
