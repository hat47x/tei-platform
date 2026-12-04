# 採番宣言の試作（read-only）

「宣言に何を書くと何が決まるか」の観点を、TEIの既存契約（`internal/numbering`・`internal/failure`）へ写像できるかを確かめる試作です。研究上の比較と写像の候補は[参照製品マニュアルから読む採番と宣言](../../plan/research/NUMBERING_AND_DECLARATION_READ_FROM_REFERENCE_MANUAL_2026-11.md)にあります。

## この試作がすること

- 採番の宣言に**欠番の方針**・**区切り**・**日付部分**を持たせる。欠番の方針と区切りは業務の意味なので必須とし、方式セット（style set）からは補わない（[設計 §10.2.1](../../plan/design/AI_GENERATOR_AUTHORING_STANDARD_2026-11.md)の設計案）。
- 方式セットはカウンタの実現（`period-row`／`sequence`）だけを選ぶ。業務のトランザクションへ参加できない実現（`sequence`）で `gaps: not-allowed` を宣言すると、解決の時点で未対応として拒否する。
- 桁あふれを業務拒否（`sequence-exhausted`）として`internal/failure`の`Kind`に載せ、表の値を変えない。
- 区切りと日付部分を、操作が持つ**業務日付一つ**から作る（時計を読まない）。
- 発行に必要な取引の区分（自前の取引か、業務の取引か）を宣言から読む。
- 番号の幅を設計時に計算し、保存先の桁数と比較できるようにする。
- 上記を、実装から独立した期待（表の値・期の境の前後・同時発行後の書戻し拒否）で試験する。

## この試作がしないこと

- `internal/numbering`を置き換えない。書式・桁あふれの上限・競合の版検査はそのまま利用します。
- 試作のストアは実DBの取引に参加できないため、`Prepare` は `gaps: not-allowed` の発行を拒否します。方式セットの `period-row` は実現の選択であり、実際の業務取引への参加は別に確かめます。書戻しの限界は明示的な `PrepareCompensationProbe` を使って再現します。
- 製品API・意味DSL・Workspace形式を変更しない。宣言は試作のGo型であり、`*.tei.md`の構文ではありません。
- 生成アプリの実採番をしない。`sequence` の実現は解決時の拒否を示すためだけに置き、そこから番号は出しません。業務日付は操作の文脈から受け取ります（設計 §10.2.1）。実DBで業務と同じトランザクションに参加する採番は [`tools/reference-order-confirm-slice/`](../../tools/reference-order-confirm-slice/README.md) が確かめています。

## 構成

| ファイル | 内容 |
| --- | --- |
| `policy.go` | 宣言（`Declaration`）・方式セット（`StyleSet`）・解決済みの契約（`Contract`）と、解決時の拒否 |
| `issue.go` | 期の鍵（`StoreKey`）・日付部分の文字列・次の番号の決定・枯渇の拒否・発行と書戻し |
| `policy_test.go` | 独立した期待による試験（枯渇・折り返し不可・区切りの境・日付部分・欠番の両方・同時発行・宣言不足・方式セットが意味を補わないこと・参加できない実現の拒否・幅の比較・未対応値の拒否） |

## 実行

```bash
go test ./research/tei-numbering-declaration-probe-2026-11/
```

## 用語

`period`（期）は区切りが作る単位、`style set`（方式セット）は設計が一度だけ決める実現の選択（業務の意味は持たない）、`gap`（欠番）は発行済みで使われなかった番号を指します。
