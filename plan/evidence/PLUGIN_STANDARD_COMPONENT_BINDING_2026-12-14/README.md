# 標準業務部品の意味的バインディング 実装・検証記録（2026-12-14）

状態: 参照実装、DSL/loader、製品CLIの読み取り入口まで。実Plugin選択・実DB・実Host・実行権限・意味受理は未確認。

## 変更したもの

| 場所 | 内容 |
| --- | --- |
| `internal/standardcomponent/` | 部品・項目群・Context・標準機能・Bindingの型、読み込み、解決、診断、Plugin定義/Environment選択の読み取り |
| `internal/syntax/standard_component.go` | `component` と `bind standard-component` のParser |
| `internal/workspace/` | `standard-components`/`standard-bindings` source rootのloaderと `Result` の2欄 |
| `cmd/tei/cli_standard_bindings.go` | `tei standard-bindings`。Workspace宣言を既定で読み、JSON指定も受理 |
| `tools/reference-standard-component-binding/` | JSON入力の参照CLI、4部品のfixture、独立Expected |
| `examples/standard-components/` | 一つのlogin部品を `portal` と `back_office` が別Bindingで使う例。`resolved`と`partial`、Database alias・時計・optional項目の差を示す |
| `plan/design/PLUGIN_SEMANTIC_BINDING_AND_STANDARD_COMPONENTS_2026-12.md` | 契約・状態・診断・境界・製品化の順序 |
| `docs/status.md`、`docs/plugins.md`、`docs/getting-started.md`、索引 | 位置づけと入口 |

## 実行した確認

```sh
go test ./internal/standardcomponent
go test ./internal/syntax -run 'TestParseStandard'
go test ./internal/workspace -run 'TestLoadStandard'
go test ./cmd/tei -run 'TestStandardBindings'
go test ./tools/reference-standard-component-binding
go vet ./internal/standardcomponent ./internal/syntax ./internal/workspace ./cmd/tei ./tools/reference-standard-component-binding
go build ./...
go test ./tools/repository-architecture-check
go test ./tools/repository-plan-check
```

結果:

- 上記の対象試験はすべて `ok`。
- `go build ./...` は出力なしで成功。
- `repository-architecture-check` は `ok`。
- `repository-plan-check` は最終実行で `ok`（診断コード被覆、schema/constant被覆、tools索引、設計索引を含む）。
- `go test ./cmd/tei` の全体実行は600秒のテストタイムアウトで終了した。`TestSelfBuildEstablishesL2BFromARealGoBuild` が実Goビルドを子プロセスで待つ試験であり、この環境の制約による。追加した `TestStandardBindings*` は単独実行で `ok`。全体の失敗を追加変更の成功とは読まない。
- `reference-workspace-layout -strict` はワークスペース直下の既存 `state.db*` と originの無いscratchを理由に失敗した。今回の変更はリポジトリ内の `tools/`・`internal/`・`testdata/` に置いており、この失敗の原因ではない。

## 観測したCLI応答

参照fixture（4部品、8標準機能）:

- `tei standard-bindings -workspace tools/reference-standard-component-binding/testdata/workspace -components … -bindings … -pretty=false`
- 終了コード0。4 ApplicationBinding がすべて `resolved`、診断0件、`pluginAssociation.state=declared`、`development` で `selected=true`。
- 各機能は `injected` で、login の `auth.login` は credential の2項目と session の3項目、`database-alias=main`、`clock=clock.utc` を返す。

Workspace宣言のみ（`internal/workspace/testdata/standard-binding-workspace`）:

- `tei standard-bindings -workspace … -pretty=false`
- 終了コード0。1 ApplicationBinding が `resolved`、`auth.current_subject` と `auth.login` が `injected`。

個別化の例（`examples/standard-components`）:

- `tei standard-bindings -workspace examples/standard-components -pretty=false`
- 終了コード0。`portal` は `resolved`、`back_office` は `partial`。同じ `tei.std.login` を共有し、Database alias は `portal` と `back_office`、時計は `clock.utc` と `clock.local`、optional の `displayName` は portal だけが結ぶ。両方とも2機能が `injected`。Plugin定義は無いため `pluginAssociation.state=absent`。

## 2026-12-15 追補：意味構造との結合を深化させた

同じ記録に、標準部品と案件固有の意味構造を結ぶ手段を追加した。

| 追加 | 内容 |
| --- | --- |
| 項目群のData scope | `item-group ... data <Data>`。群の属性はそのDataのものだけ。別Dataは `STANDARD_BINDING_GROUP_DATA_MISMATCH` |
| alias | `item x of <group>.<item>` / `item x of <component>/<group>.<item>`。一つの属性を複数項目が共有し、`aliasOf` で参照元を示す。属性の複製・第二Dataを作らない |
| aliasの診断 | 循環・未宣言部品への参照・別部品Bindingの未解決・`attribute`との同時指定を拒否 |
| 部品間接続 | `requires <component> [v<version>] [optional]`。必須は同じApplicationのBindingを要求し、`optional-absent` は解決を止めない |
| 機能の合成 | `capability`・`pattern`・`validation` を既存宣言へ名前で接続し、存在と適合（Pattern種別と`intent`、Validation属性の結合）だけを読む |
| 補完候補 | 未結合項目へ、同じData・型・roleの既存属性を`proposals`として返す。結合ではなく状態を変えない |
| Context kind | `static`/`semantic`/`request`/`selection`/`operation`/`time`/`range`/`granularity`。値の位置づけの分類で解決規則は変えない |

合成参照は既存のCapability・Pattern・Validation・Query・Operatorを使い、領域ごとの専用Binderを追加していない。

DSLから解決までの確認:

- `internal/workspace/testdata/standard-composition-workspace` は、`requires`・同一部品alias・部品間alias・`data` scope・Capability/Validation合成をDSLで宣言する。
- `examples/standard-component-composition` は同じ内容を例として出荷し、READMEに期待応答を書く。
- `go run ./cmd/tei standard-bindings -workspace examples/standard-component-composition -pretty=false` は終了コード0、診断0件、`tei.std.login: resolved`、`tei.std.organization: partial`（optionalの`validTo`のみ未結合）、`requires` は `case_workbench->tei.std.login@1.0.0` で `resolved`、各機能は `injected` で `composition` が `declared`。
- 未結合の`validTo`には`org.assignment`の`std.date`属性が`proposals`として並び、結合状態は`partial`のまま。
- `validation` の合成は既存`semantic.ProjectRuleDirectReads`を再利用し、対象属性・比較属性・GroupBy・Operator入力の属性を求めて、機能の入出力群での結合を確かめる。リテラル入力は属性として数えない。Operator規則の参照が解決できない場合は`dependency-unresolved`として注入しない。Relationを名指すValidationの実際の読み取り・被覆はqualifyせず、`detail`に残す。

試験:

```sh
go test ./internal/standardcomponent ./internal/syntax ./internal/workspace ./cmd/tei
go vet ./internal/standardcomponent ./internal/syntax ./internal/workspace ./cmd/tei ./tools/reference-standard-component-binding
go run ./cmd/tei ael check -root . -format text
```

対象試験は `ok`、AELは `clean`。実Plugin選択・実DB・Effect・呼出し・意味受理は引き続き未確認。

## 委任の試行

目標は独立作業を `provider=crowllm, model=gpt-oss-120b-uncensored, reasoning_effort=high` へ並列委任することを求めた。

1. 設計文書と参照CLIの2件を `subagent` で並列起動し、接続確認を3回行ったが、子はすべて開始直後に終了し最終報告を返さなかった。CrowLLMガードの観測では `crowllm` のウォレットが0、`crowllm-2` が124.99で、Sessionの許可policyは `crowllm` だけを指す。このため直接の `crowllm` 経路は使えなかった。
2. 同じモデル・同じ推論強度のホスト設定済みOSSワーカー `subagent_oss`（`provider=crowllm-2`、`model=gpt-oss-120b-uncensored`、`reasoningEffort=high`、`maxDepth=1`）へ、独立したコードレビューと文書主張レビューの2件を並列委任した。両子は再委任せず、変更ファイルなし・実行コマンドと結果・未検証事項を報告して完了した。コードレビューは `go vet` と対象テスト、CLI実行がPASSでBlocker/Major/Minor/Nitなしと報告し、文書レビューは「実装済み」記述とCLI/テストの一致を確認し、境界の未実装記述を妥当と報告した。
3. レビュー指摘を反映し、同じ部品IDの複数版からBindingの版で選ぶこと、版省略が複数版では曖昧として拒否されることを追加実装した（子は編集していない）。

子の変更ファイルは無く、実テスト結果は各レビュー報告に記録し、未達事項（実行時Plugin選択・権限・機密Context・異常系の追加負荷）も報告された。

## 未達・未確認

- 実Pluginの選択・導入・起動、Plugin Lockと部品版の関係。
- 実DBの行、実Provider、実Effect、実行権限、独立Observation。
- `login` の `injected` はログイン成功ではない。認証・Session・IdPは既存境界のまま。
- Context値の秘密管理。現在は宣言された参照を応答に載せる。
- Relationを跨ぐ項目群（親子明細）の表現。
