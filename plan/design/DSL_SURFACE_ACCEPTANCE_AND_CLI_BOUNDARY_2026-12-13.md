# DSL Surfaceの受入境界とCLI掲載の判断材料（2026-12-13）

- 位置づけ: **判断材料（提案）**。本Surface・`tei dsl`の採用、受理、catalogue掲載、
  `.dsl` Sourceの製品入力化を決めるものではない。Owner判断（#1251 / #6105 / #4359 / #988）へ渡す。
- 根拠: `reference/tei-dsl-surface/README.md` と
  `plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md`（305 PASS、clean baseでの
  `cmd/tei`環境依存FAILの切り分けを含む。
- 現状の確認（PASSとして記録済み）:
  - `semantic.Namespace`候補へのlowering、製品Parser/製品Loaderとの同値（3 fixture）。
  - 2文法への射影（native `.tei`＋authoring Markdown）と例示表射影の製品Loader往復。
  - 製品`workspace.Load`のNamespace/実装選択/例示表を読む読み取り専用ビューと`:check-examples`。
  - `implement`と製品`BuiltinImplementations`／`ResolveImplementations`語彙の照合。
  - 製品CLI `tei dsl` のread-only観測路（受理・Grant・Provider選択へ未接続）。

## 現在地（2026-12-14、Round 162）

- reference testは**305 PASS**（base `47d3586c26`）。`go test ./reference/... -timeout 20m`はexit 0。
- 上流#8748が`HeaderDetailCoverage.Coverage`とcomplete/partial/unestablished分類を復元し、
  `cmd/tei`のbuild failureは解消した。`go build ./cmd/tei`・`TestDsl*`・契約試験はPASS。
- `tei dsl`の観測路は、`-decide -json`（判定JSON）、`-script`（`:show`群・`:decide`・`:digest`）、
  `-workspace`（`workspace.Load`）と、投影済みWorkspace fixtureで実測済み。
- `cmd/tei`全件は既存suiteの負荷依存timeoutで**NOT COMPLETED**（build不能ではない）。
- D1のBを選ぶ場合も、`:show`群・`:project`のJSON契約は未固定のままである。`-decide -json`だけが
  固定済みのJSON形である。
- D2・D3・D4の状態は下記から変わらない（製品側のSource選択・scope運搬・Data表拡張は未実施）。\n- Role投影は同じではない: file loweringはdata/type/attribute/operator/rule/exampleを、`LoadWorkspace`は\n  製品意味から名指せるrule/rule-subject/exampleの最小形だけを作る。`roles` digestを両者で同一と\n  みなさない（Sourceとkeysが異なる。`TestLoadWorkspaceRolesAreMinimalByDesign`）。

## D1. `tei dsl` を `tei commands` のdiscovery catalogueへ載せるか

現状: **載せていない**（`TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`で固定）。
usage lineには載るが、catalogueは`tei.cli.discovery/v0`のJSON契約（enveloped/plain）を
約束する台帳であり、`tei dsl`の出力はテキストである。

| 選択肢 | 影響 | 受入条件 |
| --- | --- | --- |
| A. 現状維持（推奨） | 発見可能性はusage lineと`tei dsl -h`のみ。catalogueのJSON契約を汚さない | 現行テストのPASS維持 |
| B. catalogueへ追加 | 呼び出し側が機械可読に発見できる | `-json`の応答契約（`tei.cli.dsl/v0`）、成功/失敗のenvelope、exit codeの定義、Requiredの機械可読flag名、`tei commands`の説明文更新。別PRで受入試験が必要 |

Bを選ぶ場合、`decide`のJSON形・`examples`のJSON形・`project`の出力形式を先に固定する。
テキスト出力をそのままenvelopeへ包むだけでは、catalogueの「JSON契約」を満たさない。

### D1のJSON契約案（未実装。Owner判断用）

現状の`-decide -json`は裸の判定オブジェクトを1行出すだけで、envelopeを持たない。
catalogueへ載せる場合の最小案を次に置く。**この案はまだ実装していない。**

```json
{
  "schema": "tei.cli.dsl/v0",
  "command": "decide",
  "target": "sales.order_line.quantity_positive",
  "ok": true,
  "exit": 0,
  "data": {
    "rule": "sales.order_line.quantity_positive",
    "state": "not-satisfied",
    "reason": "counterexample-at-row-3",
    "coverage": "complete"
  }
}
```

- `show`の`data`は、`rules`/`roles`/`operators`/`implementations`/`data`/`types`/`mappings`/
  `namespace`/`examples`ごとに現在のテキスト行を構造化した配列とする。行の意味はShellの表示と
  同じで、別の正本を作らない。
- `rows`／`digest`／`check-examples`は、`data`に現在の構造をそのまま入れる（`digest`は
  `sha256:<hex>`と`target`）。
- 失敗は`ok:false`、`exit`はShellの終了コード、`data`は`null`、`error`に
  `{"code": "...", "message": "..."}`を置く。既存のテキスト出力は変更しない。
- `project`／`script`は複数行・副作用なしの出力であり、envelopeの`data`へ入れる形を別に決める
  必要がある。ここでは案を出さない。

この案を採用するかはD1の判断であり、`tei commands`への掲載・JSON Schemaの正本化・
既存`-json`の破壊的変更を本Surface側で先取りしない。

## D2. `.dsl` Sourceを製品Workspaceの正式入力にするか

現状: **Reference内の候補生成**。製品`workspace.Load`は`.dsl`を読まない。
CLIは`-file`／`-workspace`のどちらかで明示的に選ぶ。

| 選択肢 | 影響 | 受入条件 |
| --- | --- | --- |
| A. 現状維持（推奨） | 製品のSource選択・Language Plugin選択は既存境界のまま | なし（観測路のみ） |
| B. `internal/dsl`へ移管しLanguage Pluginとして選択 | `.dsl`が製品Sourceになる。第二Parserの禁止とOwner合意が必要 | 既存`authoring_language`のmanifest選択、exact pin、Parser Provider、Source Index、意味受理、独立Expected、実Workspaceでの`.dsl`読取の受入試験 |

Bは「Referenceをruntimeにする」変更であり、#6105/#1251の合意なしに行わない。

## D3. row-scope規則の`per <relation>`運搬

現状: 製品`semantic.Validation`は`per` scopeを運ばない（観測）。`LoadWorkspace`は
scopeを推測せず、row-scope規則に`E_RULE_SCOPE`を返す。

- 選択肢A: 製品側の運搬（Validationへrelation scopeを追加）を待ち、本Surfaceは
  `RuleDecl.ScopeRelation`を空のまま扱う。**推測より安全**。
- 選択肢B: 属性接頭辞に一致するrelationが1つだけのときscopeを推論する。**不採用**。
  別のrelation（同一target）でも一致し、意味が変わり得るため。
- 受入条件（A）: 製品側でscopeが運搬され、`LoadWorkspace`の再構成試験が同じ
  `semantic.Validation`からscopeを読めること。未運搬の間はNOT RUNを維持。

## D4. Data item tableの列とRelation

現状: attribute/type/requiredのみ受理。description/display/value/max-length/
immutable/roleは拒否、Relationはnative `data`宣言のみ。

- 拡張する場合は、`data`形式側に属性のdescription/display/value/max-length/
  immutable/roleを追加し、**製品`ParseDataTable`と製品Loaderの双方**で同じDataへ
  loweringされることを独立Expectedで確認する。片側だけの拡張はしない。
- Relation tableの製品Parserは観測できていないため、追加しない。

## 何を主張しないか

- 意味受理・Owner判断・現在Grant・実Provider Read・`targetgen`生成・Stage1→Stage2・
  セルフビルドの合格ではない。
- `tei dsl`の存在を、`.dsl` Sourceの製品採用やcatalogue掲載の同意と解釈しない。
- clean baseでも`cmd/tei`の全件は環境依存でFAILする（今回の変更に起因しない）。
