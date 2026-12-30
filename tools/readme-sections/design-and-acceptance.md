# 設計、業務知識、受入れ

設計・業務手順・受入れ根拠を読む/照合する参照ツール。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

この一覧は [`../README.md`](../../README.md) の索引から辿ります。

| 場所 | 役割 |
| --- | --- |
| [`reference-concern-chain/`](../reference-concern-chain/) | 認証・認可・検査・監査・通知・計測・取引を、既存のCommand境界（`command.Invoker`）を変更せず適用したときの記録と失敗の扱いを一回の実行で示す参照ツール。実DB・実通知・外部計測は未接続 |
| [`first-value-ux-audit/`](../first-value-ux-audit/) | 初回利用時の操作上のつまずきの確認 |
| [`reference-authoring-auxiliary/`](../reference-authoring-auxiliary/) | 設計の補助情報（用語・改訂履歴・注記・区分）の置き場所と意味の版の境界の確認 |
| [`reference-authoring-witness-openssh/`](../reference-authoring-witness-openssh/) | OpenSSHを使った記述作業の参照確認 |
| [`reference-authority-evidence-trust/`](../reference-authority-evidence-trust/) | 情報源の権威と検証根拠の信頼境界の確認 |
| [`reference-b2c-change-inspector/`](../reference-b2c-change-inspector/) | B2C独自Frontendの**明示された依存関係のみ**を読み取り、変更の影響候補・未観測範囲・判断の限界を返す合成read-only Reference（#3509）。公開許可や実Commerce/Experimentの証明ではない |
| [`reference-batch-completeness/`](../reference-batch-completeness/) | 一括導出の行別失敗と集合演算の結果完全性を、NULL・未取得・評価失敗を区別して判定する読取り専用の参照（#1724） |
| [`reference-business-dfd/`](../reference-business-dfd/) | 業務データフロー図の読取り専用参照 |
| [`reference-business-procedure-check/`](../reference-business-procedure-check/) | 業務手順と担当・機能・データの整合確認 |
| [`reference-capability-invocation-context/`](../reference-capability-invocation-context/) | Capability実行時の文脈境界の確認 |
| [`reference-capability-mutation-protocol/`](../reference-capability-mutation-protocol/) | 変更を伴うCapabilityの手順確認 |
| [`reference-capability-transport/`](../reference-capability-transport/) | Capabilityの伝送形式と境界の確認 |
| [`reference-capability-degradation/`](../reference-capability-degradation/) | 既存DB・Providerが観測された能力と業務操作が要求する保証を照合し、不足時に操作を生成しないか明示の弱い保証を宣言するかを記録する参照。縮退を同等と認証しない（#2096） |
| [`reference-chat-cli-host/`](../reference-chat-cli-host/) | 信頼された開発用Hostの事前診断 |
| [`reference-cognition-port/`](../reference-cognition-port/) | 軽量認知を提案ポートとして扱い、文脈・出所・能力限界・失敗状態を記録する参照。受理・権限・実行を決めない（#2021） |
| [`reference-cognition-handoff/`](../reference-cognition-handoff/) | 軽量認知のpositive validation提案をShared Acceptanceの変更candidateへ変換する参照（#2021） |
| [`reference-cognition-compare/`](../reference-cognition-compare/) | 同一ケース集合を決定的基線と実ローカルモデルに通し、適合率・誤判断率・棄権率・形式違反率を別々に測る比較ハーネス（#5807, #5809） |
| [`reference-critical-lowering/`](../reference-critical-lowering/) | 意味定義から実行形式への変換条件の確認 |
| [`reference-derivation-cache/`](../reference-derivation-cache/) | 導出値の鮮度・キャッシュ再利用条件・業務上の確定値の境界を合成入力で判定する読取り専用の参照（#1641） |
| [`reference-derivation-evidence/`](../reference-derivation-evidence/) | 導出値の設計由来・評価根拠・診断と、要求者ごとの開示境界を合成入力で判定する読取り専用の参照（#1696） |
| [`reference-derivation-plan/`](../reference-derivation-plan/) | 導出値を含む問い合わせ計画の依存順・整列・ページ分割の成立条件を合成fixtureで判定する読取り専用の参照（#1640） |
| [`reference-derivation-projection/`](../reference-derivation-projection/) | 導出項目の表示・一時プレビュー・編集不可・確定保存の意味境界を合成入力で判定する読取り専用の参照（#1707） |
| [`reference-derived-validation/`](../reference-derived-validation/) | 導出値を用いる業務Validationの評価順と、未取得・実行失敗・正常な不成立の境界を合成入力で判定する読取り専用の参照（#1729） |
| [`reference-epistemic-knowledge/`](../reference-epistemic-knowledge/) | 文脈ごとの知識状態と根拠の確認 |
| [`reference-evaluation-context/`](../reference-evaluation-context/) | 評価文脈の明示入力・時計固定・決定的再評価を合成Fixtureで検査する読取り専用の参照（#1720） |
| [`reference-expected-state-update/`](../reference-expected-state-update/) | 期待状態の比較で同時更新を検出し、競合を業務結果として拒否する参照。冪等キー、権限・検証の区別、digest比較、観測件数を含む（#2483） |
| [`reference-operation-result-display/`](../reference-operation-result-display/) | 既存の操作結果型から、既知の競合・結果不明・確定＋再読失敗を表示・次操作・再送可否へ写す表示側の参照。操作IDと認可済み照会入口が揃う場合だけ照会を案内し、同一キーの逆順完了応答で古い表示を上書きしない（#9280） |
| [`reference-exploratory-prototyping/`](../reference-exploratory-prototyping/) | 探索的試作の反復記録と部分採用を、仮説の昇格なしに確認する参照 |
| [`reference-external-coordination/`](../reference-external-coordination/) | 外部担当との引継ぎ・協調境界の確認 |
| [`reference-format-version-migration/`](../reference-format-version-migration/) | 定義形式の版と変換規則を一か所に置き、読取り手ごとの旧形式対応をなくす参照 |
| [`reference-generated-code-connection/`](../reference-generated-code-connection/) | 生成コードをTEIの契約境界へ接続できるかの判定と、部分的なモデル化と保持の参照 |
| [`reference-generation-graph/`](../reference-generation-graph/) | phase付き変換グラフのEffect漏れ・型契約・循環・未確定伝播を合成入力で判定する読取り専用の参照（#1063） |
| [`reference-shared-acceptance/`](../reference-shared-acceptance/) | 人・画面・AIに共通する変更受入れ処理の参照実装 |
| [`sharedacceptance/`](../sharedacceptance/) | 共通受理（Shared Acceptance）の実装本体。`reference-shared-acceptance`のCLIと製品Studioの一セル保存（#4583）が同じ実装を呼ぶためのpackage。受理の規則はここだけに置く |
| [`reference-standard-function-candidates/`](../reference-standard-function-candidates/) | データ定義から実行前の標準機能候補と不足する契約を提示 |
| [`reference-spec-review/`](../reference-spec-review/) | 仕様書の不足・曖昧さ・矛盾の検討支援 |
| [`reference-procedure-expansion/`](../reference-procedure-expansion/) | 受理済み手順を非画面・画面・外部・AIの実現先へ展開し、実行可能範囲を分ける参照 |
| [`reference-procedure-formalization/`](../reference-procedure-formalization/) | 業務手順の文章から、形式化を妨げる不足と矛盾を根拠付きの質問として示す読取り専用の参照 |
| [`reference-purpose-preflight/`](../reference-purpose-preflight/) | 開発目的に対する業務規則の未確定・実行時値待ちを合成データで区別 |
| [`reference-provider-override-update/`](../reference-provider-override-update/) | 提供元定義の更新で案件側の上書き・追加を失わないよう、旧版・新版・案件を正本識別子ごとに比較し、`unchanged`/`applicable`/`conflict`/`unresolved`に分類する参照。名前の衝突と更新前への復帰を確認する（#2091） |
| [`reference-query-input-nullability/`](../reference-query-input-nullability/) | Query入力のmissingと明示nullを区別し、NULL可否を契約で明示してSQL実行前に拒否する参照。一時PostgreSQLで許可NULL・省略・空文字・拒否を観測する（#2056） |
| [`reference-quantity-arith/`](../reference-quantity-arith/) | 数量・単価・金額の単位・通貨・丸めの意味注釈を合成入力で検査する読取り専用の参照（#1705） |
| [`reference-read-consistency/`](../reference-read-consistency/) | 一回の導出評価の入力読取り整合・Snapshot保証・競合時の失敗境界を合成入力で判定する読取り専用の参照（#1708） |
| [`reference-realization-compliance/`](../reference-realization-compliance/) | 規則が宣言する業務意味と実現の型・NULL方針・丸め・等価性の適合を合成fixtureで検査する読取り専用の参照（#1694） |
| [`reference-regulation-governance/`](../reference-regulation-governance/) | 組織規程・業務方針・内部統制・適用範囲・期限付き例外・承認をTEIのData・Rule・決定表で書き、適用範囲と例外被覆の判断をモデルの決定表へ渡すread-onlyの参照。規程変更の影響分析、製品Validatorを使う事前検証、承認と失効の状態管理を同じパケットで実行する。合成パケットのみで、実DB・実承認権限・実署名は未接続 |
| [`reference-org-access/`](../reference-org-access/) | 検証済みIdPトークン→Identity Link→Person Link→組織Person→所属・役割→動的承認候補→承認適格性を一往復し、代理のScope・上限・本人不可・職務分掌・版固定を実CLIで確かめる参照。実DBの三段はPASS、実IdP・実組織Dataset・実ケース表は未接続 |
| [`reference-relation-aggregate/`](../reference-relation-aggregate/) | Relation集合の重複計上・空集合・NULL要素・不完全取得の意味境界を合成入力で判定する読取り専用の参照（#1706） |
| [`reference-rule-binding/`](../reference-rule-binding/) | 導出規則の適用先解決・競合・案件上書きを合成入力で判定する読取り専用の参照（#1692） |
| [`reference-rule-candidate-discovery/`](../reference-rule-candidate-discovery/) | 入出力例から複数の規則仮説を提示し、境界例で割れる点を示す読取り専用の参照 |
| [`reference-runtime-change-instruction/`](../reference-runtime-change-instruction/) | 動作中の画面からの変更指示を設計対象へ結び付け、見た目・業務規則・認可の変更を分ける参照 |
| [`reference-scenario-state-diff/`](../reference-scenario-state-diff/) | 型付きDataset/Snapshotの検証と、Scenario期待値・観測の差の読取り専用参照 |
| [`reference-standard-component-binding/`](../reference-standard-component-binding/) | プラグインの標準業務部品（ログイン・組織・ワークフロー・ジョブ）を案件のSemantic属性へ結ぶ項目群・Context・標準機能注入の参照。解決・診断・Plugin定義/Environment選択の読取りを確認し、実Plugin・実行権限・意味受理は扱わない |
| [`reference-scoped-query-preflight/`](../reference-scoped-query-preflight/) | 認可済み行スコープを物理SQLへ適用できるかを実行前に判定する参照 |
| [`reference-tool-neutral-development/`](../reference-tool-neutral-development/) | 特定の開発道具
| [`reference-unit-conversion/`](../reference-unit-conversion/) | 数量族の操作の参照実装。宣言された換算係数で2つの単位の間を換算し、係数の未宣言と単位種の不一致を計算せずに拒否する（#4660 TA-05 の還元） |に依存しない作業経路の確認 |
| [`reference-tei-eki-contract/`](../reference-tei-eki-contract/) | TEIのJob/Flow設計がEKI（外部）へ渡す契約を、実OpenAPIの形に照らして検査する参照。射影で落ちる情報（`notBefore`のように独立した時刻）を失わないことを確かめる。test-onlyの圧力試験で、EKIクライアントや実行アダプタではなく、実Provider連携の証拠でもない |
| [`reference-performance-forecast/`](../reference-performance-forecast/) | 作業量の宣言と実測レシートから処理時間・CPU・ピークメモリ・論理I/Oを予測する参照。prior＋ridge校正、conformal区間、構成別残差・負荷補正、予測/実測分離、実concern出力のJoinを独立Expectedで固定し、製品受入・SLO・実Provider性能の証拠ではない（#8009） |
