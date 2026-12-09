# ビルド、配布、実行

生成物のビルド・配布・実行と、その再現性を確かめる参照ツール。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

この一覧は [`../README.md`](../../README.md) の索引から辿ります。

| 場所 | 役割 |
| --- | --- |
| [`reference-build-artifact-store/`](../reference-build-artifact-store/) | ビルド成果物の保管と識別 |
| [`reference-build-attempt-evidence/`](../reference-build-attempt-evidence/) | ビルド失敗を含む実行記録の保管 |
| [`reference-build-authoring-intent/`](../reference-build-authoring-intent/) | 人・生成AIが書くビルド宣言から、確定したビルド計画を導出する境界の確認 |
| [`reference-build-execution-binding/`](../reference-build-execution-binding/) | ビルド実行と主体・対象の結び付け |
| [`reference-go-module-closure-preflight/`](../reference-go-module-closure-preflight/) | Go対象の選択Module閉包をオフラインで分類する事前観測。`supported`/`external-unresolved`/`missing-module`/`unknown`を区別し、Build・Artifact・権限は行わない（#2831 SB-0a） |
| [`reference-external-role-dispatcher/`](../reference-external-role-dispatcher/) | `AGENTS.md`の「モデル → ロール → 作業」分離をGitHub Issue/PR上の最小Dispatcherとして動かす。ロール別の作業取得・モデル選択・排他lease・エスカレーション・レビュー依頼を一つのCLIで確認でき、DSH/`gh` adapterは`dry-run`既定（#4218） |
| [`reference-build-plan-authoring/`](../reference-build-plan-authoring/) | あるpackageとmodule内の閉包を名指す`BuildPlan`を書く。`go list -deps`から閉包を取り、**digestはresolverで実ファイルから計算**する（宣言はできない）。§4.46の「ビルドが読むsourceだけを名指す」を満たす計画を、73件でも手で並べずに作れる（#2831 SB-C0 §4.49） |
| [`reference-go-build-from-plan/`](../reference-go-build-from-plan/) | `BuildPlan`を読み、**計画が名指すsourceを同じrootから解釈し直して突き合わせ**、一致したときだけGoのcommandをビルドする。計画fingerprint・宣言byteのdigest・成果物digest・stateを申告し、lockを自分で作って検証する（#2831 SB-C0 §4.39 段1） |
| [`reference-go-build-with-supply/`](../reference-go-build-with-supply/) | 供給だけを使う隔離環境で実Buildし、成果物digestとSource閉包の資格を別々に記録する。両者が食い違うX1を明示する（#2831 SB-B事前確認） |
| [`reference-go-build-stage-driver/`](../reference-go-build-stage-driver/) | Buildを別プロセスの起動として駆動し、invoker/invoked の実行ファイルdigest・argv・exit と、子の主張とディスク実物のartifact digestを別々に記録する。L3は主張しない（#2831 SB-C0/C1） |
| [`reference-go-module-supply-verify/`](../reference-go-module-supply-verify/) | オフラインGo Module供給を、対象の実選択Moduleと`go.sum`の`h1`へ束縛して再解決する検証。供給元・署名・Build権限は扱わない（#2831 SB-0b） |
| [`reference-go-build-reproducibility/`](../reference-go-build-reproducibility/) | 同じ対象を隔離した二つの状態で実Buildし、成果物digestの一致と試行の同一性を別々に記録する。Builder信頼・受入・権限は扱わない（#2831 SB-N8） |
| [`reference-go-module-supply-verify/`](../reference-go-module-supply-verify/) | オフラインGo Module供給を、対象の実選択Moduleと`go.sum`の`h1`へ束縛して再解決する検証。供給元・署名・Build権限は扱わない（#2831 SB-0b） |
| [`reference-go-build-reproducibility/`](../reference-go-build-reproducibility/) | 同じ対象を隔離した二つの状態で実Buildし、成果物digestの一致と試行の同一性を別々に記録する。Builder信頼・受入・権限は扱わない（#2831 SB-N8） |
| [`reference-builder-contract-resolution/`](../reference-builder-contract-resolution/) | Builder契約の解決と適用 |
| [`reference-studio-composition-evidence-7/`](../reference-studio-composition-evidence-7/) | TEI Studioの静的合成を実装外から検査する限定的な黒箱検査器（#1824 / #7） |
| [`reference-host-acceptance/`](../reference-host-acceptance/) | 暫定のHost Acceptance Storeへ、issuerが署名したDecisionを鍵生成・署名・取込み・失効する参照ツール。効果許可は与えない（#267 / #1121） |
| [`reference-host-draft-recovery/`](../reference-host-draft-recovery/) | Hostの外部編集競合・Draft復旧・副作用再送しない境界を合成入力で判定する読取り専用の参照（#1529） |
| [`reference-deployment-attempt/`](../reference-deployment-attempt/) | 配備試行の参照用起動点 |
| [`reference-durable-run-golden/`](../reference-durable-run-golden/) | 永続実行記録の期待出力の再現 |
| [`reference-native-plugin-builder/`](../reference-native-plugin-builder/) | ネイティブPluginの構築例 |
| [`reference-plugin-capability-contract/`](../reference-plugin-capability-contract/) | Pluginが提供する機能の契約確認 |
| [`reference-plugin-package-builder/`](../reference-plugin-package-builder/) | Plugin配布物の組立て例 |
| [`reference-plugin-package-build-child/`](../reference-plugin-package-build-child/) | 計画を消費してPlugin配布物を作り、消費した計画の照合値を申告するchild（SB-C0 §4.10 P-1 / #2831） |
| [`reference-plugin-self-build/`](../reference-plugin-self-build/) | Plugin自身が構築手順を提供する場合の確認 |
| [`reference-plugin-registry/`](../reference-plugin-registry/) | 分散Plugin RegistryのP0-A限定Reference。独立Go/NodeでPublisherとVerifierのテスト用Ed25519署名、Releaseと必須Artifactのexact byte束縛、Profile/Targetの一致・負例を検査。現在Trust・実配布・Conformance/Runtime受入は未証明（#2589） |
| [`reference-tei-eki-contract/`](../reference-tei-eki-contract/) | EKI P0の実OpenAPI(版固定のsnapshot)に対し、TEI Job側の必須意味(通知時刻・完了期限・実行者digest・書込効果)を黙って落とす写像を拒否する、Nodeのみのtest-only互換性確認。TEI Job生産者・EKI APIクライアント・実Provider接続の証拠ではない |
| [`reference-plugin-build-supply/`](../reference-plugin-build-supply/) | 技術検証用サンプル`plugin-build-supply`の工程1〜4の通しの検証。構築意図と実ファイル・観測したGoから`tei.process.reference`の計画を確定し、その照合値を、ホストが発行する発生識別子つきの二回の実構築と内容アドレスの保管庫、既存の自己構築の実行器の検証根拠(二回構築、段階の収束、ホスト登録)、保管庫から再取得したバイト列のプロセス通信の版1での呼出しまで引き継ぐ。提供元の曖昧さ・追加・信頼の失効、部分出力を残す失敗・二回構築の不一致・一回の実行の二重計上・同時の試行の強制終了、汚れた作業ツリー・外部モジュール・ソースとツールチェーンの食い違い・ホストのGo設定、工程間の識別の差替えと工程の欠落を注入する(同じ機械の上の実際のGoの構築。提供元のカタログと信頼の失効は合成) |
| [`reference-order-multilingual-operation/`](../reference-order-multilingual-operation/) | 技術検証用サンプル`order-multilingual-operation`の工程1〜6の通しの検証。複製した作業領域に受注の所有プラグイン、`std.message`、言語プラグインを加え、所有者・環境・原文言語・項目名を一組にして既存の多言語資産を変更せずに呼ぶ。日本語原文を一回改訂した前後の同じ対象一覧の突合表で、従属訳だけの失効と配布候補の再生成を確かめる。許可・受理・固定情報の失効と言語プラグインの撤去、配布候補の訳文の書換えと固定情報の差替え、改訂直後の旧配布候補、翻訳器の失敗・取消し・結果不明と機密の外部送信、翻訳中の同時編集、PostgreSQLとSQLiteの並びの差を注入する(合成のホスト、模擬の翻訳器、PostgreSQLの一つのインスタンス、SQLiteはPythonの標準モジュールでのファイル、Node) |
| [`reference-external-adoption-authority/`](../reference-external-adoption-authority/) | 技術検証用サンプル`external-adoption-authority`の工程1〜4の通しの検証。SUIの島階層の契約を固定版のまま写した影の検査の報告から、拡張の後付けと名前空間所有者の判定、意味の固定記録、署名つきのデータのみの配布物、合成ホストでの受理まで、固定版・写像報告・損失の記録の照合値と`lossless=false`を一つの記録で引き継ぐ。依存blobの変更、同じ名前空間の二つの提供元、所有者と署名者の信頼付与の失効・鍵交換・期限、損失なしへの読替え、提供元の意味の変更とファイルの移動、工程間の差替えを注入する(既存資産を変更せずに固定入力の複製で呼ぶ。外部側は固定表の複製による模擬、信頼付与・鍵・ホストは合成、時刻は論理時刻)
| [`reference-order-rule-design/`](../reference-order-rule-design/) | 技術検証用サンプル`order-rule-design`の工程1〜6の通しの検証。合成の旧資料と共有の合成契約の読取りと出所状態(結び付いた・表だけ・対象なし)、受理済み作業領域の複製との突合、変更候補の作成、通常のGitによる受渡しと再構築、影響範囲と過去の検証根拠の再利用可否、審査と署名つき決定までを一つの記録でつなぐ。候補・出所・署名つきの決定は共通受理へpreviewとreviewだけで提出して止め、受理しない(`order-workflow`への提出は未接続)。既存資産は変更せずに呼び、サンプル固有の処理は`internal/`へ入れない |
| [`reference-process-plugin/`](../reference-process-plugin/) | 別プロセスで動くPluginの参照用起動点 |
| [`reference-composition-process-bridge/`](../reference-composition-process-bridge/) | 合成基盤と従来・独立プロセスプラグインの接続試験 |
| [`reference-runtime-capability-identity/`](../reference-runtime-capability-identity/) | 実行時Capabilityの識別方法の確認 |
| [`reference-runtime-decisions/`](../reference-runtime-decisions/) | 期間・効果・権限・実行計画の**実行時の判断**を、一時PostgreSQLを相手に観測する試験（#2483）。期間が閉じている／効果を観測できない／付与が無い／実行が完了済みのとき、判断が`blocked`・`refuse`になり**行が変わらない**ことを確かめる。DSNが無ければスキップし、CIはスキップをPASSに数えない |
| [`reference-runtime-snapshot/`](../reference-runtime-snapshot/) | 生成時と実行時の投影境界の確認 |
| [`reference-access-survey/`](../reference-access-survey/) | `internal/access`を通さずに外部へ触る箇所を**構文木で**数える計器。ファイル・ネットワーク・環境変数の別と、呼び出しの多いディレクトリを出す。数え直せること自体が目的で、**強制の証拠ではない**（`guarded`は「その層を経由する」以上の意味を持たない） |
| [`reference-plugin-bundle/`](../reference-plugin-bundle/) | 二つの独立プラグインを一つの成果物へ結合し、論理識別子と物理成果物を同一視しないことを確かめる参照試験（#1251） |
| [`reference-plugin-wasi-smoke/`](../reference-plugin-wasi-smoke/) | 独立プラグインを同一ソースからLinux/amd64とWASIへ構築し、両方の実行結果を比較する試験（#1251） |
| [`reference-infrastructure-composition/`](../reference-infrastructure-composition/) | 非機能要件シートから決定的な構成案と構成図を作り、AWS・GCP・オンプレミスの対象別にCloudFormation・Terraform・CDK・配備計画の骨格を生成し、既存のCloudFormation・Terraform・オンプレ台帳を`unresolved`と権威限界つきで読み戻す参照スライス。生成器・取り込み器は明示選択で、暗黙の代替をせず、生成物の検証・配備・実測は未実施。TEIの実行時経路とは未接続（[設計](../../plan/design/INFRASTRUCTURE_COMPOSITION_AND_OPTIONAL_GENERATION_PLUGINS_2026-12.md)） |
