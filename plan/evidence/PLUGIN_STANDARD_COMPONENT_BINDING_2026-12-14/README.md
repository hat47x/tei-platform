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
