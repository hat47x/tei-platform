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
- 変更対象: `cmd/tei/cli_dsl.go`（envelope）、`cmd/tei/cli_contract.go`（catalogue）、既存の
  `TestDslDecideJSONStaysBareUntilD1`を**判断に合わせて置換**する（裸JSON固定の解除）。

## D2（`.dsl` の製品Source化）— 下書き

- 追加する試験名: `TestDslSourceLoadsAsAProductWorkspace`（cmd/tei）
- 期待（骨子）: `.dsl`ファイルだけを含むWorkspaceを`workspace.Load`が読み、
  `tei validate`がok。同Sourceの射影（native＋authoring）と**同じ判定**になる。
- 変更対象: 製品Source選択（Language Plugin経路）と`workspace.Load`の入力種別。参照側は
  `TestLoweredRulesMatchTheProductWorkspaceLoader`の同値性を維持する。

## D3（`per`運搬）— 下書き

- 追加する試験名: `TestRowScopedRuleCarriesItsScopeRelation`（cmd/tei）
- 期待（骨子）: 射影後の製品Workspaceで行スコープ規則の`ScopeRelation`が空でなく、
  同じ行集合で参照と同じ三値判定になる。`E_RULE_SCOPE`は出ない。
- 変更対象: `internal/semantic`の`Validation`へscope関係を追加（評価・生成・画面へ波及）、
  参照の`TestProjectExamplesAllRowsForARowScopedRule`を**期待反転**で更新。

## D4（Data表の拡張）— 下書き

- 追加する試験名: `TestDataTableCarriesModifiersAndRelationOnBothSides`（reference＋cmd）
- 期待（骨子）: 表の行からvalue/max-length/immutable/role/Relationが宣言でき、
  製品`ParseDataTable`と製品Loaderが**同じData**へloweringする。
- 変更対象: 製品`internal/syntax/data_table_authoring.go`の列追加と参照`dataTableForms`の対称拡張。
  片側だけの拡張はしない。

## D5（refute/confirmの適用範囲）— 下書き

- 追加する試験名: `TestRowFlagsRequireAnEachRowInput`（reference）
- 期待（骨子）: `of each row`入力を持たないoperatorの`refutes/confirms on some rows`は
  loweringで拒否（新診断）。既存`sales.partial.dsl`／`product.rules.dsl`は**移行**し、
  部分読みpolicyは`TestRowScopedRefutationSettlesOnPartialRead`が引き続き固定する。
- 変更対象: 参照loweringのoperator検査、対象fixture 2件、`E_PRODUCT_RULE_ROW_FLAG`の扱い。

## D6（`tei.*`宣言）— 下書き

- 追加する試験名: `TestDeclarationsStayInTheSourceNamespace`（reference）
- 期待（骨子）: operator宣言idがsource namespace外なら拒否。標準名は宣言ではなく
  `implement`選択で指す。aggregates系fixtureはlocal symbol宣言＋選択へ移行。
- 変更対象: 参照loweringの宣言検査（dataのみ検査している非対称の解消）、
  fixture 3件、`E_PRODUCT_NAMESPACE`の扱い、`TestMusubiAggregatesAreReferenceOnlyNames`の維持。

## D7（例示表・契約例）— 下書き

- 追加する試験名: `TestOperatorContractExampleMismatch`（reference）
- 期待（骨子）: 宣言に契約例（1レコードの例と答え）を持たせ、選択実装が食い違えば
  `E_OPERATOR_CONTRACT_MISMATCH`を返す。例示表の`CheckExamples`は従来どおり別枠。
- 変更対象: 参照のoperator宣言構文（契約例）、選択実装との照合、診断コード網羅ガードへの追加。
  A/Bを選ぶ場合は診断の置き場所だけを変える（突合の意味は変えない）。
