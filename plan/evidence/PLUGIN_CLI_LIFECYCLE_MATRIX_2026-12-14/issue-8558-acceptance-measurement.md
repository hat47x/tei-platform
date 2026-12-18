# #8558（#1251 P-1251-1）の受入測定 — `cmd/tei` の依存から Provider 実装を外す

- 記録者: lead（P0-3 プラグイン基盤・構成管理側、#8784 担当）
- HEAD: `3b5a37b358`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: #1251 の close 条件（「#8558 が入り、`go list -deps` の受入（Provider の
  実装が出ない）を確かめたら閉じる」）に対し、**現在地を測る**。
- **状態**: #8558 は OPEN・PR 未作成。**したがって受入は未達。**

## 1. 実測（`go list -deps ./cmd/tei`）

```text
total deps: 448
tei/internal/plugin/implementation   ← 載っている
tei/internal/plugin/transform        ← 載っている
tei/internal/plugin/runtime          ← 載っている
```

**受入条件は「Provider の実装が出ない」なので、現状は満たしていない。**

## 2. 直接 import の形（作業の全体像）

`cmd/tei` の**直接** import:

```text
tei/internal/plugin
tei/internal/plugin/management
tei/internal/plugin/runtime
```

**`cmd/tei` 自身は `internal/plugin/implementation` を直接 import していない。**
`plugin/implementation` は **`internal/plugin/runtime` を経由して間接的に入る**。

したがって #8558 の作業は「`cmd/tei` が持つ直接 import を外す」ではなく、
**`internal/plugin/runtime` から Provider 実装（`implementation`・`transform`）への
依存を切り、CLI は実行計画の構築までに留める**形になる。`plugin-runtime-plan` は
計画を返すコマンドなので、この分離は六動詞の「実行」の境界（実呼出しを持たない）と
整合する。

## 3. #1251 の現在地との整合

- #1251 は `state:blocked`（#8558 待ち）。最新コメントは 12-12 の判断のまま。
- #951 の 12-16 判断でも、#1251 の実呼出し(S2)は「配布の形が決まってから進行」
  （P1 の停止線）とされた。
- **P0-3（#8784）は #1251 を待たなくても成立する**。`plugin-runtime-plan` が
  計画を返し、実呼出しを持たないことは六動詞の「実行」の**到達した所**として
  文書化済み。

## 4. 次の担当へ

1. #8558 の担当は、§2 の間接依存（`plugin/runtime` → `implementation`・
   `transform`）を切り、`go list -deps ./cmd/tei` に
   `internal/plugin/implementation`・`internal/plugin/transform` が出なくなること
   を受入とする。
2. 切り方は **`internal/plugin/runtime` の実行計画構築から実装呼出しを分離する**
   形が自然（`plugin-runtime-plan` は計画のみを返すため）。
3. 開けたら #1251 は close、P0-3 の「実行」の行を「計画」から先へ進めるかを
   別途判断する（#951 の P1 停止線と #1251 判断3に従う）。

## 5. この測定が確認していないこと

- `internal/plugin/runtime` の内部構造（どの関数が `implementation` を呼ぶか）の
  詳細な追跡
- 依存を切ったあとの性能・機能への影響
- 他パッケージ（studiohost・driver 等）も同様に Provider 実装を持っているか