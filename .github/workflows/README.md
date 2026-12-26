# GitHub Actions のワークフロー

このリポジトリの CI は、ここに置いた 126 本のワークフローで構成しています。**この表は各ファイルの `name:` と `on:` から生成しています。**各ワークフローが何を検査するかは、ファイル本体とその検査対象の文書を正とします。

**この表は手で編集しません。** `go run ./tools/repository-workflow-inventory -write` で作り直し、`TestWorkflowReadmeMatchesTheWorkflowFiles` が生成物との一致を検査します。

## 一覧

| ファイル | 名前 | 実行契機 | パスで絞る |
| --- | --- | --- | --- |
| [`action-surface-real-cli.yml`](action-surface-real-cli.yml) | Action Surface actual Go CLI witness | `pull_request`, `workflow_dispatch` | はい |
| [`construction-context-reference.yml`](construction-context-reference.yml) | Construction Context synthetic reference | `pull_request`, `workflow_dispatch` | はい |
| [`developer-context-coverage-characterization.yml`](developer-context-coverage-characterization.yml) | TEI developer context bounded discovery characterization | `pull_request`, `push` | はい |
| [`everything-data-cli-handoff.yml`](everything-data-cli-handoff.yml) | Everything Data operation-artifact CLI witness | `pull_request`, `workflow_dispatch` | はい |
| [`headless-cli-join-reference.yml`](headless-cli-join-reference.yml) | Headless CLI operation-artifact join reference | `pull_request`, `workflow_dispatch` | はい |
| [`knowledge-portability-reference-evidence.yml`](knowledge-portability-reference-evidence.yml) | Knowledge portability reference evidence | `workflow_dispatch` | いいえ |
| [`macro-command-boundary-characterization.yml`](macro-command-boundary-characterization.yml) | (no name field) | `pull_request`, `workflow_dispatch` | はい |
| [`macro-m0-reference.yml`](macro-m0-reference.yml) | Macro M0 actual TEI CLI reference | `pull_request`, `workflow_dispatch` | はい |
| [`plugin-registry-e1-local-handoff.yml`](plugin-registry-e1-local-handoff.yml) | Plugin Registry E1 P/C local CAS reference | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`plugin-registry-p0-binding.yml`](plugin-registry-p0-binding.yml) | Plugin Registry P0-A binding reference | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`rea-external-candidate-contract.yml`](rea-external-candidate-contract.yml) | REA external candidate contract (pinned Go) | `push`, `pull_request` | はい |
| [`rea-external-evidence-intake.yml`](rea-external-evidence-intake.yml) | REA external evidence intake (real CLI and saved fixtures) | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`rea-t005-jsonl-version-boundary.yml`](rea-t005-jsonl-version-boundary.yml) | REA T0-05 JSONL protocol version boundary (synthetic only) | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`studio-pin-state-contract.yml`](studio-pin-state-contract.yml) | Studio Pin intent state contract | `pull_request`, `push` | はい |
| [`tei-action-boundary-ci.yml`](tei-action-boundary-ci.yml) | TEI Action 共通連携の検証 | `pull_request`, `push` | はい |
| [`tei-ai-tuning-reference-ci.yml`](tei-ai-tuning-reference-ci.yml) | TEI AI tuning observation reference | `pull_request`, `push` | はい |
| [`tei-annotation-ui-node-ci.yml`](tei-annotation-ui-node-ci.yml) | TEI annotation read-only UI Node qualification | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-api-only-isolation-ci.yml`](tei-api-only-isolation-ci.yml) | TEI API専用Go成果物の画面依存除外 | `workflow_dispatch`, `pull_request`, `push` | はい |
| [`tei-auth-security-postgres-ci.yml`](tei-auth-security-postgres-ci.yml) | TEI 認証・認可の実PostgreSQLスイート | `schedule`, `pull_request` | はい |
| [`tei-binding-execution-reference-ci.yml`](tei-binding-execution-reference-ci.yml) | TEI C-1/C-2 bounded invocation evidence | `pull_request`, `push` | はい |
| [`tei-browse-read-postgres-ci.yml`](tei-browse-read-postgres-ci.yml) | TEI 一覧（browse）の実PostgreSQL受入 | `pull_request` | はい |
| [`tei-browser-json-api-e1-ci.yml`](tei-browser-json-api-e1-ci.yml) | TEI BrowserからJSON API専用バイナリへの実経路検証 | `workflow_dispatch`, `pull_request`, `push` | はい |
| [`tei-browser-real-e1-ci.yml`](tei-browser-real-e1-ci.yml) | TEI 第一Web Targetの実Chrome操作と画面証跡（E1） | `workflow_dispatch`, `pull_request`, `push` | はい |
| [`tei-cache-full-vs-incremental-verification.yml`](tei-cache-full-vs-incremental-verification.yml) | TEI Cache Full vs Incremental Verification | `pull_request`, `push` | はい |
| [`tei-composition-go-node-integration.yml`](tei-composition-go-node-integration.yml) | TEI アプリケーション構成 Go・Node 結合確認 | `pull_request` | はい |
| [`tei-core-isolation-ci.yml`](tei-core-isolation-ci.yml) | TEI コア隔離・外部利用者検証 | `pull_request`, `push` | はい |
| [`tei-critical-path-e1-ci.yml`](tei-critical-path-e1-ci.yml) | TEI 受理Sourceから実Webへの一往復（E1-A） | `pull_request`, `push` | はい |
| [`tei-critical-path-e1-e2-join-ci.yml`](tei-critical-path-e1-e2-join-ci.yml) | TEI G2 E1/E2証拠の誤結合防止 | `pull_request`, `push` | はい |
| [`tei-critical-path-offline-ci.yml`](tei-critical-path-offline-ci.yml) | TEI 横断検証のオフライン固定版契約 | `pull_request`, `push` | はい |
| [`tei-critical-path-offline-real-ci.yml`](tei-critical-path-offline-real-ci.yml) | TEI 固定コミットの実Go・Nodeオフライン横断Smoke | `workflow_dispatch`, `pull_request`, `push` | はい |
| [`tei-dependency-vuln-scan-ci.yml`](tei-dependency-vuln-scan-ci.yml) | TEI 依存の既知脆弱性確認 | `pull_request`, `push`, `schedule`, `workflow_dispatch` | いいえ |
| [`tei-docs-plan-ci.yml`](tei-docs-plan-ci.yml) | TEI 文書・計画の検査 | `pull_request`, `push` | はい |
| [`tei-e1-archive-ci.yml`](tei-e1-archive-ci.yml) | TEI E1合成証拠の原本保全検証 | `pull_request`, `push` | はい |
| [`tei-e2a1-archive-ci.yml`](tei-e2a1-archive-ci.yml) | TEI E2a-1実PostgreSQL先行証拠の原本保全 | `pull_request`, `push` | はい |
| [`tei-e2a1-temporary-postgres-ci.yml`](tei-e2a1-temporary-postgres-ci.yml) | TEI E2a-1実PostgreSQL先行契約（検証専用） | `pull_request` | はい |
| [`tei-effect-fence-postgres-ci.yml`](tei-effect-fence-postgres-ci.yml) | TEI 認可副作用・実PostgreSQL検証 | `pull_request`, `push` | はい |
| [`tei-effect-fence-sqlite-ci.yml`](tei-effect-fence-sqlite-ci.yml) | TEI 副作用確定・実SQLite検証 | `pull_request`, `push` | はい |
| [`tei-eki-wire-compat-node.yml`](tei-eki-wire-compat-node.yml) | TEI-EKI external OpenAPI pinned compatibility pressure (Node) | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-etl-quality-postgres-ci.yml`](tei-etl-quality-postgres-ci.yml) | TEI ETLスライスの実PostgreSQL品質ゲート読取 | `pull_request` | はい |
| [`tei-first-web-e1-ci.yml`](tei-first-web-e1-ci.yml) | TEI 第一Web配備入口の実バイナリ検証 | `workflow_dispatch`, `pull_request`, `push` | はい |
| [`tei-first-web-two-unit-e1-ci.yml`](tei-first-web-two-unit-e1-ci.yml) | TEI Browser・API二成果物の局所E1検証 | `workflow_dispatch`, `pull_request`, `push` | はい |
| [`tei-frozen-world-api-e1-ci.yml`](tei-frozen-world-api-e1-ci.yml) | TEI 固定Worldを使うBrowser/APIの設計時依存除外 | `workflow_dispatch`, `pull_request`, `push` | はい |
| [`tei-go-builder-windows-qualification.yml`](tei-go-builder-windows-qualification.yml) | TEI Go builder Windows 実機検証 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-graph-declarations-postgres-ci.yml`](tei-graph-declarations-postgres-ci.yml) | TEI 図の宣言を実 PostgreSQL の行から読む | `pull_request`, `push` | はい |
| [`tei-graphview-renderer-bridge-ci.yml`](tei-graphview-renderer-bridge-ci.yml) | TEI 図法・配置の実レンダラ受入 | `pull_request` | はい |
| [`tei-http-decision-characterization.yml`](tei-http-decision-characterization.yml) | HTTP Decision Graph 限定Node/Go Characterization | `pull_request`, `push` | はい |
| [`tei-identity-link-postgres-ci.yml`](tei-identity-link-postgres-ci.yml) | TEI Identity Link 実PostgreSQL検証 | `pull_request`, `push` | はい |
| [`tei-issue-design-dogfood.yml`](tei-issue-design-dogfood.yml) | TEI Issue-to-Design read-only dogfood | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-local-cpu-reuse-real-inspect-e2e.yml`](tei-local-cpu-reuse-real-inspect-e2e.yml) | TEI local CPU reuse real inspect E2E | `pull_request` | はい |
| [`tei-main-red-coordination.yml`](tei-main-red-coordination.yml) | TEI main 赤の調整窓口 | `workflow_run` | いいえ |
| [`tei-md-parser-unbound-ci.yml`](tei-md-parser-unbound-ci.yml) | TEI Markdown parser-boundary fail-closed probe | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`tei-multilingual-business-data-ci.yml`](tei-multilingual-business-data-ci.yml) | TEI 多言語業務データの参照契約 | `pull_request`, `push` | はい |
| [`tei-multilingual-format-ci.yml`](tei-multilingual-format-ci.yml) | TEI 多言語の数量表現（Go・Web照合） | `pull_request`, `push` | はい |
| [`tei-multilingual-overlays-ci.yml`](tei-multilingual-overlays-ci.yml) | TEI 多言語表示オーバーレイ参照検証 | `pull_request`, `push` | はい |
| [`tei-okf-k1-reference-ci.yml`](tei-okf-k1-reference-ci.yml) | TEI OKF K1 upstream-reference witness (test only) | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-one-revision-capability.yml`](tei-one-revision-capability.yml) | TEI one-revision CLI and artifact real-reader witness | `pull_request`, `workflow_dispatch` | はい |
| [`tei-operations-manual-postgres-ci.yml`](tei-operations-manual-postgres-ci.yml) | TEI 運用手順書の期待と実PostgreSQL挙動の照合 | `pull_request` | はい |
| [`tei-order-confirm-slice-postgres-ci.yml`](tei-order-confirm-slice-postgres-ci.yml) | TEI 受注確定の縦の検証（実PostgreSQL・検証専用） | `pull_request` | はい |
| [`tei-order-data-realization-postgres-ci.yml`](tei-order-data-realization-postgres-ci.yml) | TEI 受注データ実現の通しを実PostgreSQLで検証 | `pull_request`, `push`, `schedule`, `workflow_dispatch` | はい |
| [`tei-order-entry-postgres-ci.yml`](tei-order-entry-postgres-ci.yml) | TEI order_entry実PostgreSQL保存と別process読取（検証専用） | `pull_request` | はい |
| [`tei-order-rollout-host-continuity.yml`](tei-order-rollout-host-continuity.yml) | TEI ホスト引き継ぎとリース失効の実PostgreSQL検証 | `pull_request`, `workflow_dispatch` | はい |
| [`tei-org-case-mapping-bridge-ci.yml`](tei-org-case-mapping-bridge-ci.yml) | TEI native organization CaseRecord persistence bridge | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`tei-org-case-runplan-boundary.yml`](tei-org-case-runplan-boundary.yml) | TEI org-case RunPlan boundary | `pull_request` | はい |
| [`tei-org-headless-native-ci.yml`](tei-org-headless-native-ci.yml) | TEI organization native authoring / operations reference | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-org-semantic-reference-node.yml`](tei-org-semantic-reference-node.yml) | TEI organization semantic synthetic Reference (Node) | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-person-link-postgres-ci.yml`](tei-person-link-postgres-ci.yml) | TEI Person Link 実PostgreSQL検証 | `pull_request`, `push` | はい |
| [`tei-planning-cpm-ci.yml`](tei-planning-cpm-ci.yml) | TEI Planning CPM Reference CI | `pull_request`, `push` | はい |
| [`tei-plugin-signature-real-pg-ci.yml`](tei-plugin-signature-real-pg-ci.yml) | TEI プラグイン署名・導入経路の実PostgreSQL往復 | `pull_request` | はい |
| [`tei-postgres-unrun-suites-ci.yml`](tei-postgres-unrun-suites-ci.yml) | TEI 実PostgreSQL未実行スイートの検証 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-product-skill-qualification.yml`](tei-product-skill-qualification.yml) | TEI Product Skill bounded qualification | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-project-advice-authority-ci.yml`](tei-project-advice-authority-ci.yml) | TEI 案件補助・Runtime Authority境界参照検証 | `pull_request` | はい |
| [`tei-query-nullability-postgres-ci.yml`](tei-query-nullability-postgres-ci.yml) | TEI Query入力NULLの実PostgreSQL証拠 | `pull_request` | はい |
| [`tei-quote-component-hosts.yml`](tei-quote-component-hosts.yml) | TEI quote Component experimental host parity (Native included) | `pull_request`, `workflow_dispatch` | はい |
| [`tei-ra1-browse-preexecutor-tests.yml`](tei-ra1-browse-preexecutor-tests.yml) | TEI RA-1 Browse Query pre-executor tests | `pull_request` | はい |
| [`tei-ra2-browse-disposable-postgres.yml`](tei-ra2-browse-disposable-postgres.yml) | TEI RA-2 disposable PostgreSQL Browse reference | `pull_request` | はい |
| [`tei-recipes-real-cli-node-ci.yml`](tei-recipes-real-cli-node-ci.yml) | TEI recipes real CLI to independent Node consumer | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-reference-domain-toolkits-ci.yml`](tei-reference-domain-toolkits-ci.yml) | TEI 専門分野の参照実装の手計算 Expected を名指しで検収する | `pull_request` | はい |
| [`tei-reference-dsl-surface-ci.yml`](tei-reference-dsl-surface-ci.yml) | TEI参照DSL面の検証 | `pull_request`, `workflow_dispatch` | はい |
| [`tei-reference-project-advice-lit-browser-ci.yml`](tei-reference-project-advice-lit-browser-ci.yml) | TEI 案件Lit実Chrome参照検証 | `pull_request` | はい |
| [`tei-reference-project-advice-lit-ci.yml`](tei-reference-project-advice-lit-ci.yml) | TEI 案件Go・Lit補助参照テスト | `pull_request` | はい |
| [`tei-reference-regulation-governance-ci.yml`](tei-reference-regulation-governance-ci.yml) | TEI regulation governance reference | `pull_request`, `push` | はい |
| [`tei-reference-tools-postgres-ci.yml`](tei-reference-tools-postgres-ci.yml) | TEI 参照ツールの未実行だった実PostgreSQL試験 | `pull_request`, `push`, `schedule`, `workflow_dispatch` | はい |
| [`tei-reference-xtea-model-cli-ci.yml`](tei-reference-xtea-model-cli-ci.yml) | X-TEAモデルCLIの検査 | `pull_request`, `push` | はい |
| [`tei-regulation-governance-postgres-ci.yml`](tei-regulation-governance-postgres-ci.yml) | TEI 規程ガバナンスの実PostgreSQL受入 | `pull_request` | はい |
| [`tei-remote-supply-buyer-postgres-ci.yml`](tei-remote-supply-buyer-postgres-ci.yml) | TEI remote-supply buyer handoff against disposable PostgreSQL | `pull_request`, `push` | はい |
| [`tei-repository-health-ci.yml`](tei-repository-health-ci.yml) | TEI PR・main 健全性確認 | `pull_request`, `push` | いいえ |
| [`tei-repository-health-manual.yml`](tei-repository-health-manual.yml) | TEI 全体健全性の確認（手動） | `workflow_dispatch` | いいえ |
| [`tei-rule-shape-stage-reentry.yml`](tei-rule-shape-stage-reentry.yml) | TEI rule-shape Stage1 to Stage2 generation | `pull_request`, `workflow_dispatch` | はい |
| [`tei-ruleset-contract-ci.yml`](tei-ruleset-contract-ci.yml) | TEI main保護定義の検査 | `pull_request`, `push` | はい |
| [`tei-run-plan-output-postgres-ci.yml`](tei-run-plan-output-postgres-ci.yml) | TEI 実行計画の出力件数の実PostgreSQL受入 | `pull_request` | はい |
| [`tei-runner-order-submit-postgres-ci.yml`](tei-runner-order-submit-postgres-ci.yml) | TEI order_entry submitのeffectcommit Runner経由・実PostgreSQL試験（検証専用） | `pull_request` | はい |
| [`tei-runner-smoke-manual.yml`](tei-runner-smoke-manual.yml) | TEI 実行環境の最小診断（手動） | `workflow_dispatch` | いいえ |
| [`tei-runtime-decisions-postgres-ci.yml`](tei-runtime-decisions-postgres-ci.yml) | TEI 実行時の判断の実PostgreSQL証拠 | `pull_request`, `push` | はい |
| [`tei-runtime-engine-evidence-replay.yml`](tei-runtime-engine-evidence-replay.yml) | TEI Runtime Engine実EvidenceからのLock再生検証 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-scenario-selection-pin-qualification.yml`](tei-scenario-selection-pin-qualification.yml) | TEI Scenario Operator Selection Pin Qualification | `pull_request`, `push` | はい |
| [`tei-self-build-qualification.yml`](tei-self-build-qualification.yml) | TEI セルフビルド実証 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-shop-catalog-postgres-ci.yml`](tei-shop-catalog-postgres-ci.yml) | TEI 公開ショップのカタログの実PostgreSQL受入 | `pull_request` | はい |
| [`tei-sqlgen-ci.yml`](tei-sqlgen-ci.yml) | TEI SQL Dialect Plugin CI | `pull_request`, `push` | はい |
| [`tei-standard-messages-ci.yml`](tei-standard-messages-ci.yml) | TEI 標準メッセージと多言語拡張参照 | `pull_request`, `push` | はい |
| [`tei-stock-ledger-postgres-ci.yml`](tei-stock-ledger-postgres-ci.yml) | TEI 在庫台帳の実PostgreSQL受入 | `pull_request` | はい |
| [`tei-stock-movement-postgres-ci.yml`](tei-stock-movement-postgres-ci.yml) | TEI 在庫台帳の入出庫書込み（実PostgreSQL） | `pull_request` | はい |
| [`tei-studio-async-lanes-ci.yml`](tei-studio-async-lanes-ci.yml) | TEI Studio async response lanes | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-authoring-ci.yml`](tei-studio-authoring-ci.yml) | TEI Studio 参照編集の検証 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-studio-composition-evidence-7-ci.yml`](tei-studio-composition-evidence-7-ci.yml) | TEI Studio #7 - Wails multi-service isolated evidence | `push`, `workflow_dispatch` | はい |
| [`tei-studio-desktop-native-fixed-smoke.yml`](tei-studio-desktop-native-fixed-smoke.yml) | TEI Studio Desktop native fixed smoke | `push` | いいえ |
| [`tei-studio-evidence-view-r0-ci.yml`](tei-studio-evidence-view-r0-ci.yml) | TEI Studio EV-R0 synthetic display Node | `pull_request`, `push` | はい |
| [`tei-studio-host-asset-negative-ci.yml`](tei-studio-host-asset-negative-ci.yml) | TEI Studio #10 fixed Host HTTP negative | `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-independent-consumer-main-source-ci.yml`](tei-studio-independent-consumer-main-source-ci.yml) | "TEI Studio #8 - independent consumer against exact source snapshots" | `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-journal-evidence-8-ci.yml`](tei-studio-journal-evidence-8-ci.yml) | "TEI Studio #8 - independent Reading Journal fixed-component evidence" | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-snapshot-ci.yml`](tei-studio-snapshot-ci.yml) | Studio snapshot regression | `push`, `pull_request` | はい |
| [`tei-studio-stage-reader-bundle-ci.yml`](tei-studio-stage-reader-bundle-ci.yml) | TEI Studio Reader Bundle stage reentry | `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-wails-desktop-webview-smoke.yml`](tei-studio-wails-desktop-webview-smoke.yml) | TEI Studio Wails Desktop WebView smoke | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-wails-poc-a-ci.yml`](tei-studio-wails-poc-a-ci.yml) | TEI Studio PoC A Wails Host | `push`, `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-workbench-embed-ci.yml`](tei-studio-workbench-embed-ci.yml) | TEI Studio Workbench embedded bundle | `pull_request`, `workflow_dispatch` | はい |
| [`tei-studio-workbench-native-fixed.yml`](tei-studio-workbench-native-fixed.yml) | TEI Studio Workbench native fixed smoke | `push` | いいえ |
| [`tei-tea-real-cli-node-ci.yml`](tei-tea-real-cli-node-ci.yml) | TEI three-view real CLI to independent Node Catalog reference | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-tea-three-view-reference-node.yml`](tei-tea-three-view-reference-node.yml) | TEI three-view public-slice and Trait binding Reference (Node) | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-topology-coverage-ci.yml`](tei-topology-coverage-ci.yml) | TEI topology coverage synthetic P1 Node | `pull_request`, `push` | はい |
| [`tei-transform-evidence-mutation.yml`](tei-transform-evidence-mutation.yml) | TEI 変換Engine変更の実Evidence差分検証 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-transform-historical-head-qualification.yml`](tei-transform-historical-head-qualification.yml) | TEI 旧変換コミットの不具合と修正の再現検査 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-transform-wasm-approved-invoke.yml`](tei-transform-wasm-approved-invoke.yml) | TEI 署名Host受理後の実Wasm Engine起動照合 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-transform-wasm-conformance.yml`](tei-transform-wasm-conformance.yml) | TEI Runtime Engine ネイティブ・WebAssembly実行照合 | `pull_request`, `push`, `workflow_dispatch` | はい |
| [`tei-windows-go-test-measurement.yml`](tei-windows-go-test-measurement.yml) | TEI Windows go test 実測（手動・自身の変更時のみ） | `pull_request`, `workflow_dispatch` | はい |
| [`tei-windows-go-test-survey.yml`](tei-windows-go-test-survey.yml) | TEI Windows go test 範囲確認 | `pull_request`, `workflow_dispatch` | はい |
| [`tei-workspace-source-root-platform.yml`](tei-workspace-source-root-platform.yml) | TEI Workspace Source Root 対象別検証 | `pull_request`, `workflow_dispatch` | はい |
| [`tei-writer-pair-postgres-ci.yml`](tei-writer-pair-postgres-ci.yml) | TEI 生成画面の保存と結果照会（二つの実PostgreSQL・実Chrome） | `workflow_dispatch`, `schedule`, `pull_request`, `push` | はい |
| [`tei-xtea-driver-control-python-ci.yml`](tei-xtea-driver-control-python-ci.yml) | TEI X-TEA Driver control Python checks | `pull_request`, `push`, `workflow_dispatch` | はい |

## 絞り込みの意味

「パスで絞る」がはいのワークフローは、`paths:` を持つため**変更されたファイルに応じてだけ起動**します。**そのワークフローが読む fixture や設定を変えたときは、`paths:` に入っているかを確かめてください。**入っていないと、変更したのに起動せず、検査が静かに古いまま通ります。

