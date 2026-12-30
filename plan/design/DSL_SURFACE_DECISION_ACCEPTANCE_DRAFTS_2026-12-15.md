# DSL Surface 判断後の受入条件・下書き（2026-12-15）

- **位置づけ**: 提案。Owner判断が入る前に作る**下書き**であり、実装・受入の約束ではない。
- 正本: [判断材料](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)（D1〜D7）と
  [Owner判断サマリ](DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md)。
- 原則: 判断後に**独立Expected（実装出力の写しでない）**を先に書き、落としてから実装する。
  意味受理・実DB・対外公開は[ADR-0035](../../plan/adr/0035-autonomy-levels-and-verification-packets.md)に従う。

## D1（catalogue掲載）— 下書き

- 追加する試験名: `TestDslJSONEnvelopeMatchesThePublishedContract`（cmd/tei）
- 期待（骨子）: `-decide -json` が`{"schema":"tei.cli.dsl/v0","command":"decide","ok":true,"exit":0,"data":{…}}`を返し、
  失敗時は`ok:false`＋`exit`が実exitと一致する。`tei commands`のJSONに`dsl`レコードが現れる。
- 変更対象: `cmd/tei/cli_dsl.go`（envelope）、`cmd/tei/cli_contract.go`（catalogue）、
  既存の`TestDslDecideJSONStaysBareUntilD1`を**判断に合わせて置換**する（裸JSON固定の解除）。
- 置換対象: `TestDslDecideJSONStaysBareUntilD1`（裸JSON固定の解除）、
  `TestDslIsAdvertisedButOutsideTheDiscoveryCatalogue`（不掲載固定）。
- 維持: `TestDslUsageListsJSONFlag`・cmd契約テスト群（flag名・dispatch）。

## D2（`.dsl` の製品Source化）— 下書き

- 追加する試験名: `TestDslSourceLoadsAsAProductWorkspace`（cmd/tei）
- 期待（骨子）: `.dsl`ファイルだけを含むWorkspaceを`workspace.Load`が読み、
  `tei validate`がok。同Sourceの射影（native＋authoring）と**同じ判定**になる。
- 変更対象: 製品Source選択（Language Plugin経路）と`workspace.Load`の入力種別。参照側は
  `TestLoweredRulesMatchTheProductWorkspaceLoader`の同値性を維持する。
- 置換対象: `TestProductLoaderDoesNotReadDSLFiles`・`TestDSLHeadsAreNotProductTopLevelDeclarations`
  （`.dsl`非読取の固定）。
- 維持: `TestLoweredRulesMatchTheProductWorkspaceLoader`ほか同値性テスト（1つの意味を保つ）。

## D3（`per`運搬）— 下書き

- 追加する試験名: `TestRowScopedRuleCarriesItsScopeRelation`（cmd/tei）
- 期待（骨子）: 射影後の製品Workspaceで行スコープ規則の`ScopeRelation`が空でなく、
  同じ行集合で参照と同じ三値判定になる。`E_RULE_SCOPE`は出ない。
- 変更対象: `internal/semantic`の`Validation`へscope関係を追加（評価・生成・画面へ波及）、
  参照の`TestProjectExamplesAllRowsForARowScopedRule`を期待反転で更新。
- 置換対象: `TestProjectExamplesAllRowsForARowScopedRule`（`ScopeRelation==""`の固定）、
  全fixture横断のscope境界行。
- 維持: 行スコープ判定の参照テスト群（三値の合成とcoverage）。

## D4（Data表の拡張）— 下書き

- 追加する試験名: `TestDataTableCarriesModifiersAndRelationOnBothSides`（reference＋cmd）
- 期待（骨子）: 表の行からvalue/max-length/immutable/role/Relationが宣言でき、
  製品`ParseDataTable`と製品Loaderが**同じData**へloweringする。
- 変更対象: 製品`internal/syntax/data_table_authoring.go`の列追加と参照`dataTableForms`の対称拡張。
  片側だけの拡張はしない。
- 置換対象: `TestAttributeUnknownModifierIsRefused`（未知修飾の範囲）、
  `TestDataTableWithoutRequiredColumn`（必須列）。
- 維持: `TestDataTableSourceLowersToTheSameNamespaceAsTheProductLoader`（拡張後も同値性を維持）。

## D5（refute/confirmの適用範囲）— 下書き

- 追加する試験名: `TestRowFlagsRequireAnEachRowInput`（reference）
- 期待（骨子）: `of each row`入力を持たないoperatorの`refutes/confirms on some rows`は
  loweringで拒否（新診断）。既存`sales.partial.dsl`／`product.rules.dsl`は移行し、
  部分読みpolicyは`TestRowScopedRefutationSettlesOnPartialRead`が引き続き固定する。
- 変更対象: 参照loweringのoperator検査、対象fixture 2件、`E_PRODUCT_RULE_ROW_FLAG`の扱い。
- 置換対象: `TestPartialReadPolicies`（per-record fixture）、`TestProjectabilityBoundariesAreReported`のflag部、
  横断の`sales.partial`/`product.rules`拒否行、診断case`E_PRODUCT_RULE_ROW_FLAG`。
- 維持: `TestRowScopedRefutationSettlesOnPartialRead`（policyの実証）。

## D6（`tei.*`宣言）— 下書き

- 追加する試験名: `TestDeclarationsStayInTheSourceNamespace`（reference）
- 期待（骨子）: operator宣言idがsource namespace外なら拒否。標準名は宣言ではなく
  `implement`選択で指す。aggregates系fixtureはlocal symbol宣言＋選択へ移行。
- 変更対象: 参照loweringの宣言検査（dataのみ検査している非対称の解消）、
  fixture 3件、`E_PRODUCT_NAMESPACE`の扱い。
- 置換対象: `TestMusubiAggregatesAreReferenceOnlyNames`（宣言形の移行。Reference固有の主張は維持）、
  `TestProjectabilityBoundariesAreReported`のnamespace部、横断のaggregates系拒否行。
- 維持: `TestReferenceImplementationNamesMatchProductBuiltins`（選択名の語彙一致）。

## D7（例示表・契約例）— 下書き

- 追加する試験名: `TestOperatorContractExampleMismatch`（reference）
- 期待（骨子）: 宣言に契約例（1レコードの例と答え）を持たせ、選択実装が食い違えば
  `E_OPERATOR_CONTRACT_MISMATCH`を返す。例示表の`CheckExamples`は従来どおり別枠。
- 変更対象: 参照のoperator宣言構文（契約例）、選択実装との照合、診断コード網羅ガードへの追加。
  A/Bを選ぶ場合は診断の置き場所だけを変える（突合の意味は変えない）。
- 置換対象: なし（例示表の照合はそのまま）。
- 維持: `TestExamplesReportAMismatch`（例示表は契約例と別枠として残す）。

## 実行順序（判断が入ったとき）

判断は独立に受けられるが、**同じファイルを触る**ものは順に実行する。並列に書くと衝突する。

| 段 | 判断 | 理由・依存 | 主に触るファイル |
| --- | --- | --- | --- |
| 1（独立・低リスク） | D1, D5, D6, D4 | それぞれ閉じた範囲（CLI envelope／lowering検査2種／表の列） | `cmd/tei/cli_dsl.go`＋`cli_contract.go`（D1）、`lower.go`（D5・D6）、`data_table*.go`（D4） |
| 2（連鎖） | D2 → D3 | 製品Source選択（D2）の後でないと、scope運搬（D3）の受入を製品入口で測れない | `internal/workspace`（D2）、`internal/semantic`＋生成・画面（D3） |
| 3（構文追加） | D7 | operator宣言構文を変えるため、lowering（D5/D6）の後が安全 | `lower.go`・`ops.go`・診断カタログ |

- 同一ファイルを持つ段は**並列実行しない**（`lower.go`はD5・D6・D7で共有、`cmd/tei`はD1・D2・D3で共有）。
- 各段の完了条件は、そのDの下書きの独立Expectedが通り、置換対象の更新が済み、`go run ./cmd/tei ael check`がcleanであること。
- どの段も、実装前に**独立Expectedを落としてから**実装する（先に期待を書く）。