# 生成した保守画面と実行経路の接続 — 設計起草（2026-12-09）

## 位置づけ

保証境界文書 §7 項6（U8）の残り——「生成した保守画面のフォーム送信先を実行経路へ接続する」——の設計起草である。この文書は**設計**を確定し、実装は別の受入として名指す。実装PRはこの文書を正本として参照する。

**実装の進捗（2026-12-09）**: 送信先の書き換え（`-command-base`）・描画関数の共有化（`internal/screenhtml.Render`・`operations.WithCommandBase`）・参照ホストの受入試験（`TestGeneratedScreenFormReachesTheReceiptRoute`）まで実装し、**受入条件5件を実測**した。条件5は「配信されたHTMLをページとして読み、表示される確定結果・規則をCLIの`operation-form`の答えと比較する」形で測った。

**この受入で測っていないもの**:

- **出荷済み `tools/reference-first-web-target` への画面経路**: 受入は検収側の参照ホストで測った（上記「実装の置き場所」の理由）。同じ経路をその Target へ足すのは別の受入
- **実ブラウザのDOM観測**: 既存の `reference-browse-read-dom` と同じく、ブラウザと playwright を要するため別の受入
- **複数操作の接続・画面外遷移**: 本受入は1操作の投稿まで

## 現在地（実装済みの要素）

| 要素 | 所在 | 状態 |
| --- | --- | --- |
| 生成された保守画面 | `tei application-screen -format html`（`internal/operations/screen_markup.go` + `cmd/tei/cli_application_screen_html.go`） | 配置・遷移・フォーム控件・確定結果・規則を操作契約から生成。フォームの送信先は操作の識別子（`#<operationID>`）。authority limit が「a-form-target-does-not-imply-a-running-endpoint」を表明 |
| 実行経路（HTTP） | `tools/reference-first-web-target` の `/scenario/submit-bound`（POST） | `handleCommandScenario` → Runner → `effectcommit`。OperationID・確定記録・replay を運ぶ。診断用 binding 一致の保護つき |
| 実行経路（検収） | `reference/model-driven-pattern/verification/case6/case13` | receipt required の Capability を receipt を持つ経路で実行。素の経路は BeginTx 前に拒否（U9 採択済み方針）。古い明細ダイジェストは所有者ルーチンが conflict で拒む（U11 採択済み方針） |

**隙間**: 生成された画面のフォーム送信先が実行経路に接続されていない。Workspace 宣言の save_collection を HTTP で実行する経路は検収スイートにしかなく、配備されたバイナリがそれを仕えていない。

## 接続の設計

### 1. 送信先は契約ではなく配備が名指す

契約が経路・動詞・認証を導出することは U13 のとおり not-derived のままとする（意味の正本は宣言、経路は配備の判断）。したがって:

- 生成テンプレートは**配備が供給する任意の `commandBase`** を受ける。供給されたとき、フォームの action は `#<operationID>` から `<commandBase>/<operationID>` へ置き換わる（CLI: `-command-base`。実装済み）
- **画面は操作のIDだけを名指し、配備がそのIDを capability へ解決する。** 画面に binding を写さない理由は二つ: 画面は「自分が置いた操作」を名指すのであり、どの capability がその操作を仕えるかは World と配備の判断であること（U13 の not-derived と同じ分割）。これにより markup モデル（`tei.operations.screen-markup/v0`）は変わらない
- `commandBase` が無いとき、action は識別子のまま（現行どおり）。画面は実行権限を持たないという authority limit は変わらない
- 配備側は、仕える Capability ごとに endpoint を1つ宣言する。宣言は Environment の既存 binding 分割（論理IDは宣言、実体はホスト）に倣う

### 2. 実行経路はRunnerを一つに寄せる

endpoint は `/scenario/submit-bound` と**同じ Runner** を呼ぶ（`runner.Execute` → effectcommit）。画面専用の判定・別の実行答えを作らない:

- 同じ OperationID 語彙（同一内容の再送は `replayed`、異内容は `conflict`）
- 同じ確定記録（receipt）
- 同じ処分語彙（`committed`/`replayed`/`conflict`/実行エラー）

### 3. U9・U11 の強制は経路の側で効く

- `receipt required` を持つ Capability を receipt を持たない経路が仕える場合、**BeginTx 前に拒否**する（実行エラー、業務の conflict とは別の答え）。HTTP への写像は「未確定・無作用」の実行エラーとして 4xx/5xx の区別を既存の envelope 規則に従わせる
- 明細ダイジェストは payload で運び、DB 所有者のルーチンが差し替え前に比較する。古いダイジェストは `conflict`（対象版CAS不一致と同系）で、ヘッダ・明細・receipt は不変

### 4. 受入条件（別の受入として名指す）

実装PRは次をすべて実測で満たすこと:

1. 生成したフォームの POST が Capability の receipt を持つ経路へ届き、CLI が返すのと同じ業務答えを返す（同じ OperationID 語彙）
2. 同じ OperationID の再送は `replayed` で、receipt 件数は増えない
3. `receipt required` を素の経路が仕える構成は BeginTx 前に拒否され、HTTP でも未確定・無作用として現れる
4. 古い明細ダイジェストは `conflict` で拒まれ、ヘッダ・明細・receipt が不変である（独立接続で確認）
5. Browser が見る答えと CLI が見る答えが一致する（paired-host-semantic-parity と同じ形の比較）

## 非目標

- 契約からの経路・動詞・認証の導出（U13 の not-derived を維持）
- 認証・権限の新設（既存の Authorizer と grant を使う）
- CSS・コンポーネントの新設（U8 の残る限界のまま）

## 実装の置き場所（別の受入）

- 生成テンプレートへの `commandBase` 受け渡し: `internal/operations/screen_markup.go` は触らず、`cmd/tei/cli_application_screen_html.go` のテンプレート層で受ける（契約モデルを変えない）— **実装済み**（`applyCommandBase`・`TestCommandBaseRewritesFormTargetsAndKeepsTheAuthorityLimit`・`TestCommandBaseAbsentKeepsTheOperationAnchors`・`TestApplicationScreenCLICommandBaseReachesTheGeneratedDocument`）
- endpoint の実装: **受入は検収側の参照ホストで測った**（`reference/model-driven-pattern/verification/case18_screen_execution_connection_test.go` の httptest ホストが `/command/<operationID>` を受け、CLI検収と同じ Runner へ渡す）。**出荷済みの `tools/reference-first-web-target` に同じ経路を足すのは別の受入**として残す——その Target は自前の Runner・binding・起動設定を持ち、画面経路を足すと起動時 binding と配備の受入が別に要るため。受入条件が「契約の形」を測ることを優先し、1プロセスの配線に依存させない
- 検収: `reference/model-driven-pattern/verification` に HTTP 経路の受入試験（実PostgreSQL + 実ブラウザ）を足す

## 参照

- 保証境界: `plan/design/MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md` §4 U8・§7 項6
- 検収記録: `plan/evidence/MODEL_DRIVEN_PATTERN_THREE_ROUTE_2026-11-29.md` §7.25（画面生成）・§7.26（U9/U11 観測）
- 関連: #8027（U19 以下の採否判断。U9/U11 の方針はこの文書の前提）
