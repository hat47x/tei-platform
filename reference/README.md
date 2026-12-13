# 参照資料

`reference/`には、TEIの重要な設計上の境界を小さなシナリオで検証するために、作業領域、観測状態、比較の基準となる出力を保存しています。

これらは長期間共有し、異なる環境でも同じ状態を再現するための資料です。

## 節の索引

各節はこの文書の一番上の見出しです。

- [このディレクトリの資料](#このディレクトリの資料)
- [参照用作業領域](#参照用作業領域)
- [`world.json`](#worldjson)
- [拡張機能の固定情報](#拡張機能の固定情報)
- [全体モデルと拡張機能の固定情報をまとめて確認・更新する](#全体モデルと拡張機能の固定情報をまとめて確認更新する)
- [参照資料どうしの関係](#参照資料どうしの関係)
- [観測状態の試験用データ](#観測状態の試験用データ)
- [保存した実行記録の開始状態](#保存した実行記録の開始状態)
- [SUIの段階的移管を試すデータ](#suiの段階的移管を試すデータ)
- [プロダクト契約の型宣言](#プロダクト契約の型宣言)
- [SUI参照のCanonical定義](#sui参照のcanonical定義)
- [技術検証用サンプルの構成](#技術検証用サンプルの構成)
- [標準CRUDの負例](#標準crudの負例)
- [参照資料を追加・更新するとき](#参照資料を追加更新するとき)
- [複合図表の限定不在判定（合成評価）](#複合図表の限定不在判定合成評価)

## このディレクトリの資料

各ディレクトリの入口は、そのディレクトリの `README.md` です。**まず目的に近いものを一つ選び**、そのREADMEで対象・未確認の範囲を確かめてください。すべてが現在も有効とは限らず、対象の版を固定した記録もあります。

| ディレクトリ | 内容 |
| --- | --- |
| [`application-composition/`](application-composition/README.md) | 案件単位のアプリケーション構成 — 検証資料 |
| [`business-spec-templates/`](business-spec-templates/README.md) | Business Specification Template — Reference BS-1/BS-2 |
| [`business-system-design/`](business-system-design/README.md) | Business-system design Reference |
| [`composition-evidence-handoff/`](composition-evidence-handoff/README.md) | 構成案と契約適合証拠の照合（E9・参照実装） |
| [`composition-io-mapping/`](composition-io-mapping/README.md) | 項目の入出力対応を調べる参照実装 |
| [`composition-kernel/`](composition-kernel/README.md) | Composition Kernel vNext — 第一Reference |
| [`derivation-batch/`](derivation-batch/README.md) | D13 一括導出の行別失敗・部分結果・集合演算の完全性 Reference（#1724） |
| [`derivation-context/`](derivation-context/README.md) | D12 評価文脈の明示入力・時計固定・決定的再評価 Reference（#1720） |
| [`derivation-explainability/`](derivation-explainability/README.md) | D7 導出値の説明可能性・評価根拠・診断の開示境界 Reference（#1696） |
| [`derivation-projection/`](derivation-projection/README.md) | D10 仮想項目のモデル表示・一時プレビュー・編集禁止・確定値の接続 Reference（#1707） |
| [`derivation-realization/`](derivation-realization/README.md) | D6 案件固有計算の実現選択：最小Go Reference（Issue #1694） |
| [`derivation-relationsets/`](derivation-relationsets/README.md) | D9 Relation集合・集計範囲・重複計上の意味境界 Reference（#1706） |
| [`derivation-snapshot/`](derivation-snapshot/README.md) | D11 複数入力の読取り整合性・Snapshot保証・競合時の失敗境界 Reference（#1708） |
| [`derivation-temporal/`](derivation-temporal/README.md) | D14 過去時点再計算・規則版・確定保存値の時間意味 Reference（#1727） |
| [`derivation-typed-arithmetic/`](derivation-typed-arithmetic/README.md) | D8: 数値・単位・通貨・丸めの型付き導出Reference（#1705） |
| [`derivation-validation/`](derivation-validation/README.md) | D15 導出値を用いる業務Validationの評価順・失敗境界 Reference（#1729） |
| [`driver-scenarios/`](driver-scenarios/README.md) | Driver Scenario CLI generation — narrow Reference (#1180) |
| [`dsl-language-plugin/`](dsl-language-plugin/README.md) | E1 — Language Pluginを通じたSemantic候補生成の最小Reference |
| [`effect-fence/`](effect-fence/README.md) | 副作用確定時の権限検査 — 最小参照実装 |
| [`external-adoption-authority/`](external-adoption-authority/README.md) | 外部アプリの契約を意味として取り込み、案件で受理するまで(`external-adoption-authority`) |
| [`interface-adapter/`](interface-adapter/README.md) | UI Adapter境界の型付きハーネス（#1158 条件4・5） |
| [`local-cpu-reuse/`](local-cpu-reuse/README.md) | Local CPU Reuse Discovery — deterministic R0/R1 Reference |
| [`message-localization/`](message-localization/README.md) | std.localization：std.messageに依存する翻訳拡張の参照契約 |
| [`model-driven-pattern/`](model-driven-pattern/README.md) | モデル駆動パターンの三経路（`model-driven-pattern`） |
| [`month-end-close-correction/`](month-end-close-correction/README.md) | 月次締めと、締め後に届く訂正の計上(`month-end-close-correction`) |
| [`multilingual-business-data/`](multilingual-business-data/README.md) | 多言語の業務データ――版と翻訳提案の参照実装 |
| [`multilingual-format/`](multilingual-format/README.md) | 多言語の数量表現をGoとWebで照合する（E2a） |
| [`multilingual-integration/`](multilingual-integration/README.md) | 多言語化：表示・メッセージ・業務データの差分影響を比較するPoC |
| [`multilingual-overlays/`](multilingual-overlays/README.md) | 通常プラグインへ後付けする多言語表示オーバーレイ（O1） |
| [`multilingual-resources/`](multilingual-resources/README.md) | 多言語表示資源の参照実装（E1） |
| [`order-assist-provider/`](order-assist-provider/README.md) | 受注入力の補助機能と営業端末(order-assist-provider) |
| [`order-data-realization/`](order-data-realization/README.md) | データ定義から実DBまで(order-data-realization) |
| [`order-migration-dual-db/`](order-migration-dual-db/README.md) | 旧受注システムからの移行と並走、二つのDBをまたぐ引当(`order-migration-dual-db`) |
| [`order-multilingual-operation/`](order-multilingual-operation/README.md) | 受注業務の英語化運用と原文改訂時の訳の失効(`order-multilingual-operation`) |
| [`order-rollout-host-continuity/`](order-rollout-host-continuity/README.md) | 配備命令と監督ホストの交代(order-rollout-host-continuity) |
| [`order-rule-design/`](order-rule-design/README.md) | 受注規則の設計(order-rule-design) |
| [`order-web-delivery/`](order-web-delivery/README.md) | 受注の画面経路と配備単位(order-web-delivery) |
| [`org-headless-workspace/`](org-headless-workspace/README.md) | TEI native authoring reference: organization relations |
| [`org-semantic-views/`](org-semantic-views/README.md) | Organization semantic view: isolated, read-only reference (2026-11-02) |
| [`org-staged-axis/`](org-staged-axis/README.md) | org-staged-axis |
| [`plugin-build-supply/`](plugin-build-supply/README.md) | プラグインの構築意図から自己構築・成果物の固定まで(`plugin-build-supply`) |
| [`plugin-doc-reference/`](plugin-doc-reference/README.md) | Plugin公開文書の候補Fixture監査（Reference限定） |
| [`plugin-self-build/`](plugin-self-build/README.md) | Plugin self-build Reference |
| [`process-environment-profile/`](process-environment-profile/README.md) | Process Plugin: Host管理Environment ProfileのReference（#1521） |
| [`product-contracts/`](product-contracts/README.md) | プロダクト契約のTEIモデル |
| [`provider-routes/`](provider-routes/README.md) | 複数Data Provider／Persistence経路の読取り専用比較Reference |
| [`quote-component-candidate/`](quote-component-candidate/README.md) | 見積もりプレビューの型付き境界候補（WIT・未採用） |
| [`quote-cross-language/`](quote-cross-language/README.md) | 異なる実装言語での受注見積もり（候補Reference） |
| [`recipe-composition-consumer/`](recipe-composition-consumer/README.md) | `tei recipes` の応答を Go の外から読む独立した参照実装（製品パッケージではない） |
| [`runtime-packaging/`](runtime-packaging/README.md) | 配備単位ごとの依存閉包 — 読取り専用の参照実装 |
| [`sei-adoption/`](sei-adoption/README.md) | SEI Reference Adoption fixtures |
| [`semantic-build-bridge/`](semantic-build-bridge/README.md) | E4c: 既存Plugin BuildArtifactLockを利用した意味データ配布の接続実証 |
| [`semantic-composition-preflight/`](semantic-composition-preflight/README.md) | E4d検証：Composition Kernelの選択結果とデータ専用Semantic資産の接続 |
| [`semantic-distribution/`](semantic-distribution/README.md) | 外部意味モデルの配布経路比較（E4の独立参照実装） |
| [`standard-crud/`](standard-crud/README.md) | 標準CRUDの負例（`standard-crud`） |
| [`standard-messages/`](standard-messages/README.md) | std.message：多言語化に依存しないメッセージ定義の参照契約 |
| [`studio-authoring/`](studio-authoring/README.md) | 三視点Studio authoring・最小Reference（Issue #1124） |
| [`sui-adoption/`](sui-adoption/README.md) | SUI Reference Adoption fixtures |
| [`sui-reference/`](sui-reference/README.md) | SUI参照のCanonical定義（M2） |
| [`table-lifecycle/`](table-lifecycle/README.md) | Table lifecycle / consequence 最小Reference（#1129） |
| [`tei-dsl-surface/`](tei-dsl-surface/README.md) | P0-4 DSL Surface reference: lower/read/project a DSL and a read-only DSL shell (candidate, not a product Source) |
| [`tei-md-graph-reader/`](tei-md-graph-reader/README.md) | Graph表のread-only Reader実証 |
| [`tei-rule-shape/`](tei-rule-shape/README.md) | 正値判定の規則定義が満たすべき形（TEI定義） |
| [`tei-studio-command/`](tei-studio-command/README.md) | コマンド・診断表示部品（PoC C / #5） |
| [`tei-studio-editor/`](tei-studio-editor/README.md) | Studio共通テキストエディター部品（PoC C / #1824 / #4） |
| [`tei-studio-evidence-view/`](tei-studio-evidence-view/README.md) | EV-R0 — Studio four-lane synthetic Evidence display |
| [`tei-studio-graph/`](tei-studio-graph/README.md) | TEI Studio向けGraph表示部品 — PoC C試験実装 |
| [`tei-studio-independent-consumer/`](tei-studio-independent-consumer/README.md) | Reading Journal — TEI非依存の第二consumer（PoC C） |
| [`tei-studio-workbench/`](tei-studio-workbench/README.md) | 読み取り専用Studioワークベンチの参照実装 |
| [`tei-three-element-method/`](tei-three-element-method/README.md) | TEA prequalified public-slice Reference (T06/T07) |
| [`tei-topology-coverage/`](tei-topology-coverage/README.md) | 複合図表の限定不在判定：read-only合成Reference |
| [`tei-vscode-lsp-client/`](tei-vscode-lsp-client/README.md) | TEI read-only LSP client for VS Code（参照実装・E1） |
| [`ui-customization/`](ui-customization/README.md) | UI構成キット（UI Composition Kit）と案件別カスタマイズ — Reference方針 |
| [`view-change-intent/`](view-change-intent/README.md) | 表示変更から業務操作候補への逆対応（合成 Reference） |
| [`wasip1-quote-realization/`](wasip1-quote-realization/README.md) | 受注見積もりのWASI実現方式（参照試験・未採用） |
| [`web-api-contract/`](web-api-contract/README.md) | Web APIの読込・書込境界：小さなGo参照検証 |
| [`web-composition/`](web-composition/README.md) | Web要求経路の構成検査（E1候補） |

### 入口のREADMEを持たないディレクトリ

次のディレクトリには `README.md` がありません。中のファイルを直接参照してください。

| ディレクトリ | 含まれるファイル（先頭のみ） |
| --- | --- |
| [`candidates/`](candidates/) | `domain-diagram-to-build/order_entry.tei.md`・`order-quote/README.md`・`order-quote/authorization-rule.json` |
| [`diagram-crossref/`](diagram-crossref/) | `expected-v0.json`・`fixture_contract_test.go`・`modelref_fitgap_test.go` |
| [`legacy-auth/`](legacy-auth/) | `authenticate-function.json`・`authorization.json`・`users.json` |
| [`observed/`](observed/) | `production.canary.deployment-state.json`・`production.deployment-state.json` |
| [`org-staged-basic/`](org-staged-basic/) | `tei.workspace.yaml`・`applications/org-view/application.tei`・`databases/org-store/database.tei` |
| [`plugin-composition-research/`](plugin-composition-research/) | `2026-10-09/validation.json` |
| [`workspace/`](workspace/) | `tei.workspace.yaml`・`.tei/plugin-lock.json`・`.tei/decisions/7a6931fba0dbe2f9dd0db840ba4f1ed4fcc2d4bc8e65d6595d556a828f4f5e66.json` |

### 直下のファイル

| ファイル | 用途 |
| --- | --- |
| [`order_rollout.durable-run.m0.21.start.json`](order_rollout.durable-run.m0.21.start.json) | 直下の参照資料。内容は各ファイルの冒頭を参照 |
| [`world.json`](world.json) | 直下の参照資料。内容は各ファイルの冒頭を参照 |
| [`xead-source-transcription-contract.synthetic.json`](xead-source-transcription-contract.synthetic.json) | 直下の参照資料。内容は各ファイルの冒頭を参照 |

## 参照用作業領域

`reference/workspace/`は、M0.22.1の主要な設計要素を組み合わせた、小さなTEIの作業領域です。意味の定義、アプリケーション、データベース、配布版、環境、拡張機能、配布一式などが含まれます。

次のコマンドで、作業領域の整合性を確認できます。

```bash
go run ./cmd/tei validate -workspace reference/workspace
```

過去の利用契約に関する警告が表示されても、最後に`ok`と表示されれば、作業領域は意図した状態で読み込まれています。

## `world.json`

`reference/world.json`は、参照用の作業領域から生成した、正規化済みの全体モデルを比較するための基準記録です。

```bash
go run ./cmd/tei world \
  -workspace reference/workspace \
  > /tmp/tei-reference-world.json

diff -u reference/world.json /tmp/tei-reference-world.json
```

意味モデルや作業領域を意図的に変更した場合は、`world.json`も更新します。ただし、更新する前に、差分が生じた理由を確認してください。

## 拡張機能の固定情報

`reference/workspace/.tei/plugin-lock.json`は、参照用の作業領域で選択した拡張機能の固定情報を保存する基準ファイルです。拡張機能と配布一式の選択結果、実行方針の前提を複数の実行例でそろえるために使います。

```bash
go run ./cmd/tei plugin-lock \
  -workspace reference/workspace \
  > /tmp/tei-reference-plugin-lock.json

diff -u \
  reference/workspace/.tei/plugin-lock.json \
  /tmp/tei-reference-plugin-lock.json
```

作業領域や拡張機能の定義を変更して差分が生じた場合も、意図した選択結果の変化であることを確認してから基準ファイルを更新します。

## 全体モデルと拡張機能の固定情報をまとめて確認・更新する

`world.json`と拡張機能の固定情報は、同じ作業領域から生成します。両者の整合性を保つため、通常は次のコマンドでまとめて確認します。

```bash
go run ./tools/reference-golden
```

このコマンドは通常、リポジトリを変更しません。現在の`reference/workspace`から全体モデルと拡張機能の固定情報を生成し、保存済みの基準記録とバイト単位で比較します。一致しない場合や成果物がまだ作られていない場合は、対象を示して失敗します。

さらに、保存済みの実行記録`reference/order_rollout.durable-run.m0.21.start.json`を既定の入力として読み込みます。記録された環境について、現在の正本から拡張機能の固定情報の照合値を再計算し、実行記録内の`pluginLockFingerprint`と比較します。一致しない場合も失敗します。

この依存関係の検査では照合値を確認するだけで、値は変更しません。保存済みの実行記録が古い場合は、後述の`tei deployment-start`で再生成します。別の記録を調べるときは`-durable-run <path>`で指定します。依存関係の検査を省く場合は、空文字を指定することもできます。

`-write`は、正本を意図的に変更し、それに合わせて基準記録を更新する場合に限って指定します。

```bash
go run ./tools/reference-golden -write
```

`-write`を指定すると、全体モデルと拡張機能の固定情報が更新されます。保存済みの実行記録は変更されません。更新した固定情報と実行記録が一致しなければ、変更内容を示して失敗し、関連する成果物の更新漏れを検出します。

`-write`は、生成した差分が正しいかを自動判定しません。更新後は必ず次のコマンドで差分を確認してください。意味の定義、アプリケーション、データベース、拡張機能、配布一式などの変更によって説明できる差分だけを受け入れます。

```bash
git diff -- \
  reference/world.json \
  reference/workspace/.tei/plugin-lock.json
```

`tei world`と`tei plugin-lock`も、生成の仕組みを調べるための正式なコマンドです。`reference-golden`は同じ生成用APIを使って、全体モデルと拡張機能の固定情報をまとめて確認し、更新漏れを防ぎます。

## 参照資料どうしの関係

リポジトリに保存した主な成果物は、次のように依存しています。

```text
reference/workspace/                 正本の記述
  ├─> reference/world.json           生成した基準記録
  └─> .tei/plugin-lock.json          生成した基準記録
          │
          └─ 拡張機能の固定情報の照合値

reference/observed/production.deployment-state.json   固定した試験用データ
reference/workspace/ + 拡張機能の固定情報 + 試験用データ
  └─> reference/order_rollout.durable-run.m0.21.start.json
                                                  生成した基準記録
       └─> tools/reference-deployment-attempt の既定入力
```

`reference/observed/`は正本の作業領域から自動生成するものではありません。外部の状態を模した固定の試験用データであり、正本の記述を変更しても自動的には更新されません。

入力元索引そのものは、現時点では参照用の記録として保存していません。必要なときに正本から生成します。将来保存する場合は、ほかの成果物との依存関係と再生成手順を明らかにしてから追加します。

## 観測状態の試験用データ

`reference/observed/`のJSONは、実際の本番環境から取得した最新のデータではありません。配備・検証・実行記録の再現に使うため、特定の時点に固定した試験用データです。

### `production.deployment-state.json`

通常の展開を始める前の基準状態を表します。

- `order_entry` 3.7.0が稼働中
- `sales_core`はデータベースの配布版4.0.0
- `master_data.customer` 2.4は観測状態として利用可能

`observedAt`はシナリオの時点を表す日時です。現在の時刻や、実環境の情報が新しいことを示す値ではありません。

### `production.canary.deployment-state.json`

段階的な切替の途中を表します。

- `order_entry` 3.7.0と3.8.0が並行稼働
- 通信量は70% / 30%
- `sales_core`はデータベースの配布版4.1.0

この試験用データでは、アプリケーションの異なる配布版が並行稼働する状態や通信量の配分など、配備時に確認すべき事項を検証します。

## 保存した実行記録の開始状態

`reference/order_rollout.durable-run.m0.21.start.json`は、`order_rollout@2026.8.27`を本番環境へ配備し始める時点を表す保存済みの実行記録です。

ファイル名に`m0.21`が残っているのは、M0.21で導入した実行環境による利用権の監督を、この例で引き続き再現しているためです。リポジトリ全体がM0.21へ戻ったという意味ではありません。M0.22.1では、さらに実行状態への再接続まで設計検証を進めています。

この実行記録は、参照用の作業領域、基準となる観測状態、拡張機能の固定情報から再生成できます。

```bash
go run ./cmd/tei deployment-start \
  -workspace reference/workspace \
  -solution order_rollout \
  -version 2026.8.27 \
  -deployment reference/observed/production.deployment-state.json \
  -run-id order-rollout-prod-m0.21 \
  -plugin-lock reference/workspace/.tei/plugin-lock.json \
  > /tmp/tei-reference-deployment-run.json

diff -u \
  reference/order_rollout.durable-run.m0.21.start.json \
  /tmp/tei-reference-deployment-run.json
```

拡張機能の固定情報を更新して差分が出ても、`pluginLockFingerprint`だけを手作業で書き換えてはいけません。`deployment-start`の出力全体を確認し、計画、実行方針、操作の構成などに生じた差分を現在の入力から説明できることを確かめます。そのうえで保存済みの実行記録を更新し、`go run ./tools/reference-golden`を再実行して成果物の依存関係を確認します。

このファイルは、`tools/reference-deployment-attempt`の既定の入力にも使われます。

```bash
go run ./tools/reference-deployment-attempt
```

この実行例の出力には、実行時刻に由来する値が含まれます。そのため、出力全体を基準記録として固定せず、処理が正常に完了したかを自動的に確認します。

## SUIの段階的移管を試すデータ

`reference/sui-adoption/`は、SUI SensemakingをTEIへ段階的に移せるか検証するために用意した、初期段階の試験用データです。

現時点で固定しているのは、SUIの既存の`IslandHierarchyContractV1`に対応するM1～M4だけです。TEIの意味や製品要求の正本ではありません。段階ごとに判断しながら、読み取り専用の対応付けと検証を試すために、手作業で用意したデータです。

設計は `../plan/design/SUI_REFERENCE_ADOPTION_DESIGN_2026-09.md`、作業単位は `../plan/issue/000052-sui-reference-adoption-and-plugin-surface-evaluation.md` を参照してください。

## プロダクト契約の型宣言

`reference/product-contracts/`は、TAI配下5製品の主要な契約をTEIの型として並べた参照workspaceです。型の宣言だけを持ち、各製品の実装・権限・検証・受理を置き換えません。位置づけと含める型は[README](product-contracts/README.md)にあります。

`validate`が通ることは、宣言が読めて型名が実在することを示すだけです。能力の出力型と次の入力型の接続は検査しません。`cmd/tei`のGo試験`TestProductContractsReferenceWorkspaceValidates`が、`go test ./cmd/tei`で`validate`の成否を確認します。`worldFingerprint`の固定値は試験に埋め込みません。全PRへの必須検査は増やしません([#2409](https://github.com/hat47x/tei-platform/issues/2409))。

## SUI参照のCanonical定義

`reference/sui-reference/`は、SUIのread-only参照が運ぶ構造を`.tei`の型として宣言した参照workspaceです。containmentとaffiliationを別Relationにし、Tree階層と本文・題名を宣言しないことを、試験で観測できる形にしています。instanceの取込・保存・Canonical昇格は扱いません。

```bash
go run ./cmd/tei validate -workspace reference/sui-reference/workspace
go test ./reference/sui-reference/... -count=1
```

位置づけと未決は[README](sui-reference/README.md)にあります。移行タスクの分解は[SUI→TEI移行 実装パケット](../plan/design/SUI_TEI_MIGRATION_IMPLEMENTATION_PACKET_2026-11.md)のM2です。

## 技術検証用サンプルの構成

検証用資産を、業務系システムで頻出するが素朴な設計では破綻しやすい要件(ピーキーな要件)を一つの作業の流れで同時に起こし、基盤に技術的な設計圧力をかける題材として、十一の技術検証用サンプルへ再編する案があります。要件の目録、資産の割当て、各サンプルの失敗注入と通しの完了条件は、[技術検証用サンプルの統合設計](../plan/design/TECH_VALIDATION_SAMPLES_2026-10.md)にまとめています。この設計は採用前の提案で、資産の移動や削除はしておらず、この文書の以降の記述は現在の配置のままです。一方、通しの検証は、`order-workflow`を除く十のサンプルについて、入口の`reference/<サンプルの識別子>/README.md`と実装の`tools/reference-*`が`main`に統合されています。いずれも合成データ、同種のDB、模擬の提供元での確認で、実環境での確認ではありません。サンプルごとの範囲と未成立の事項は、設計文書の[7.3節](../plan/design/TECH_VALIDATION_SAMPLES_2026-10.md#73-段階2-通しの検証の追加)と各入口のREADMEを参照してください。

新しい資産を追加するときは、独立した入口を作る前に、統合設計の要件目録と対応表を見て、既存のサンプルの工程や失敗注入として扱えるかを確かめてください。

## 標準CRUDの負例

`reference/standard-crud/`は、操作面の導出が返す未解決を、実際の宣言で固定する負例の作業領域です。主キーも候補キーも無いデータ、同時更新の検出方法が無いデータ、更新の意図はあるがライフサイクルの宣言が無いデータ、書込み専用の別名を一つの作業領域に置き、`validate`は通るが操作としては導出できない状態を再現します。位置づけと期待する未解決は[README](standard-crud/README.md)にあります。製品機能ではなく、参照用作業領域(`reference/workspace`)の代替でもありません。

## 参照資料を追加・更新するとき

成果物を保存するかどうかは、生成できるかどうかでは決めません。設計上の境界を再現する共有の基準として必要かどうかで判断します。

生成可能な基準記録をリポジトリに保存する場合は、できる限り自動検査で再生成し、保存した内容と一致することを確認します。一方、外部状態を模した試験用データは、どのシナリオを表すか説明できる固定値として扱います。

新しい成果物を追加するときは、少なくとも次の点を説明できるようにします。

- 何を再現するためのものか
- 手書きの試験用データか、他の入力から生成できる基準記録か
- 生成できる場合、そのコマンドは何か
- どのテストまたは実行例がその成果物に依存しているか
- 値を更新したとき、設計上どの意味が変わるのか

この考え方の背景は、[ADR-0003](../plan/adr/0003-reference-fixtures.md) に記録しています。

## 複合図表の限定不在判定（合成評価）

[tei-topology-coverage](tei-topology-coverage/README.md) は、同一SnapshotのGraph／関係表におけるscope、関係role、表示省略、版、Reader/Composition/Disclosureの資格を区別する**read-only・合成の評価用Reference**です。「図に無い」を外部実行や本番Sourceの不存在証明へ拡張しません。実CLI/Studio/Source Readerの縦断接続は未実施です。
