---
title: "数理・統計・計画・科学向けツールキットの設計と検証計画"
date: "2026-11-14"
status: "横断設計は評価待ち／SQLite方言の限定回帰テストは検証済み"
issue: "https://github.com/hat47x/tei-platform/issues/4660"
---

# 数理・統計・計画・科学向けツールキットの設計・検証計画

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. 目的と結論](#1-目的と結論)
- [2. 既存設計との接合](#2-既存設計との接合)
- [3. 標準機能への採用を判断する手順](#3-標準機能への採用を判断する手順)
- [4. 主な能力と役割の分担](#4-主な能力と役割の分担)
- [5. 設計文書をStudioから業務・研究アプリへ自然に展開する](#5-設計文書をstudioから業務研究アプリへ自然に展開する)
- [6. 設計文書を生成アプリケーションへつなぐ契約](#6-設計文書を生成アプリケーションへつなぐ契約)
- [7. 計算の意味と実装を分ける契約](#7-計算の意味と実装を分ける契約)
- [8. 数値計算の品質と製品化の判断基準](#8-数値計算の品質と製品化の判断基準)
- [9. 専門ツールキットの構成と製品化](#9-専門ツールキットの構成と製品化)
- [10. 異分野での検証事例と独立した期待結果](#10-異分野での検証事例と独立した期待結果)
- [11. 実装時に照合する独立した期待結果](#11-実装時に照合する独立した期待結果)
- [12. 実装の順序と完了条件](#12-実装の順序と完了条件)
- [13. 計算の共通性を判断する基準](#13-計算の共通性を判断する基準)
- [14. 設計・計算・実行・受理を分ける](#14-設計計算実行受理を分ける)
- [15. Studioと生成アプリケーションが共有する編集の仕組み](#15-studioと生成アプリケーションが共有する編集の仕組み)
- [16. 最初の三つの薄い縦断実証](#16-最初の三つの薄い縦断実証)
- [17. 専門ツールキットを製品として判断する条件](#17-専門ツールキットを製品として判断する条件)
- [18. 既存計画への具体的な引渡し](#18-既存計画への具体的な引渡し)
- [19. RDB・NoSQL・ログから計算するときに保持する意味](#19-rdbnosqlログから計算するときに保持する意味)
- [20. 計算Providerの能力と結果の同等性を分けて検証する](#20-計算providerの能力と結果の同等性を分けて検証する)
- [21. 工程計画・イベント・科学計算の時間を区別する](#21-工程計画イベント科学計算の時間を区別する)
- [22. 最小のFit/Gapと検証票を既存担当へ渡す](#22-最小のfitgapと検証票を既存担当へ渡す)
- [23. 外部資料（仕様調査の入口）](#23-外部資料仕様調査の入口)
- [24. 確認できたことと未実証のこと](#24-確認できたことと未実証のこと)
- [25. KaTeXの表示とTEIの式意味を分ける受入契約（2026-11-19）](#25-katexの表示とteiの式意味を分ける受入契約2026-11-19)
- [26. 実行可能な数学的記述：数式からアルゴリズムへ（2026-12-09）](#26-実行可能な数学的記述数式からアルゴリズムへ2026-12-09)

## 1. 目的と結論

本計画は、業務アプリケーションの設計・生成を効率化することと、TEI Studio自身を設計・編集・分析のために活用することを、共通の設計基盤の二つの用途として扱う。Studioの設計文書を、業務システムや研究支援アプリケーションの開発にも自然に展開できるかを検証する。

Mathematica（Wolfram Language）やRが扱う数理・統計の体系、ウィンドウ集計、Solver・実験計画法（DOE）、WBS・PERT・CPM、物理システムの時間発展、生命科学の反応ネットワークや可視化を、具体的な検証対象とする。ただし、各製品の言語や独自形式をTEIの標準DSLへ移植することを目的にはしない。表現・数学的意味・実現手段・UIを分け、既存のTEI標準契約を先に使う。

**提案の核**：汎用基盤の拡張基準と、専門ツールキットの製品価値の基準を区別する。Coreには意味の共通性・長期安定性を求める。一方、専門ツールキットは汎用性を無理に要求せず、特定領域の実務を一巡できる完成度で評価する。独立した専門市場の需要検証も許容し、Studioセルフビルドの全体P0を損なわない並行レーンとして扱う。

本書は構想を受入可能な設計課題へ分解したもので、Core/DSLの新仕様、プラグインABI、数理エンジン、新しい承認機構、外部ターゲットの採用を確定しない。実装・性能・市場適合は未実証。

## 2. 既存設計との接合

| 既存の正本・Owner | 今回接合する内容 | 今回は行わないこと |
| --- | --- | --- |
| [#2619](https://github.com/hat47x/tei-platform/issues/2619)、[#988](https://github.com/hat47x/tei-platform/issues/988)、[#4359](https://github.com/hat47x/tei-platform/issues/4359) | Everything is Data、DSL／Operatorの意味契約と必要最小限の構文 | 分野別の専用DSL、別のParserや意味定義の正本 |
| [#2495](https://github.com/hat47x/tei-platform/issues/2495)、[#2544](https://github.com/hat47x/tei-platform/issues/2544)、[#2501](https://github.com/hat47x/tei-platform/issues/2501) | 数学的Carrier、演算・法則、量・単位、配列／表／グラフ／時系列のFacetと圧力事例 | 排他的な型階層や一律のCore enum追加 |
| [#2497](https://github.com/hat47x/tei-platform/issues/2497)、[#3827](https://github.com/hat47x/tei-platform/issues/3827)、[#4350](https://github.com/hat47x/tei-platform/issues/4350) | 表現型／Mapping／Projection、科学図と帳票の編集・逆写像 | 可視化配置から業務意味を推定 |
| [#951](https://github.com/hat47x/tei-platform/issues/951)、[#1016](https://github.com/hat47x/tei-platform/issues/1016)、[#1121](https://github.com/hat47x/tei-platform/issues/1121) | Operator Contract、Provider、Target Generator、Toolkit構成の接続 | 第二Plugin Manager／汎用Runtime／共通ABIの先行確定 |
| [#2387](https://github.com/hat47x/tei-platform/issues/2387)、[#2586](https://github.com/hat47x/tei-platform/issues/2586) | SQL／LINQ風Query、ウィンドウ・集計、実Data Context、Consumerへの受渡し | SQLの外部実行結果を自動的に同じ意味と認める |
| [#1824](https://github.com/hat47x/tei-platform/issues/1824)、[#2831](https://github.com/hat47x/tei-platform/issues/2831)、[#4583](https://github.com/hat47x/tei-platform/issues/4583) | Studio共通Workbenchと、設計からの実Stage2セルフビルド | 専門ツールキットをStage2達成の先行条件にする |
| [#1180](https://github.com/hat47x/tei-platform/issues/1180)、[#2514](https://github.com/hat47x/tei-platform/issues/2514)、[#2600](https://github.com/hat47x/tei-platform/issues/2600) | 独立Expected、数値比較、実性能計測、ビルド再利用資格 | 生成物同士の一致を独立検証扱いする |
| [#3791](https://github.com/hat47x/tei-platform/issues/3791)、[#3796](https://github.com/hat47x/tei-platform/issues/3796) | 異分野のPressure Corpusと製品一巡の実証 | 本書を全領域の新たな要求正本にする |

Go単一バイナリをTEI本体の標準とし、StudioではWails Native/Server＋共通Go Serviceの現行候補を維持する。R/Python、数式処理、Solver、Modelica/FMIなどは、必要な場合に既存Provider／Targetの接続先とする。生成する一般アプリケーションへWailsや特定の言語・フレームワークを強制しない。

## 3. 標準機能への採用を判断する手順

適用対象ごとに、次の順序で検討する。順序は「すべてを通過しなければ次へ進めない」という意味ではなく、各段階で表現可能性と意味喪失の有無を記録する検証手順である。

1. **既存の汎用DSLとSource**：既存のData/Function/Relation/Rule、関数チェーン、Query、Markdown・表・Graphviz・Native SQLなどで記述可能か。原文を保持する。
2. **既存の意味概念の汎化**：変数、条件、制約、評価、目的、時刻、値域などが、業務と研究で同一の意味で使えるか。名称だけの類似は採用根拠としない。
3. **標準データ構造・表現型**：数式・単位・多次元配列・グラフ・時系列等を既存Facet/Mappingで表せるか。表現できても意味、丸め、順序、多重度、境界条件を失っていないか。
4. **Operator／契約**：データを受けて結果を返す共通の計算・変換・検証契約が必要か。Evaluate、Solve、Sample、Windowなどは能力分類の候補であり、新しい予約語として確定しない。
5. **Provider／Target／専門Plugin**：R、Python、SQL、OR-Tools等の外部実行、独自描画、分野別メタデータで実現する。Contractは共通化できても、アルゴリズムの完全同義性を仮定しない。
6. **Core採用の再判断**：既存Contractでは無理な最小のギャップ、複数異分野の実例、意味保存の証拠、後方互換性をもってOwnerが判断する。

専門ツールキットはこの手順を使って構築するが、分野固有の専門操作が業務システム一般にも役立つことを採用条件にはしない。

## 4. 主な能力と役割の分担

| 題材 | 標準データ／意味の候補 | Operator／Providerの候補 | 固有性と注意点 |
| --- | --- | --- | --- |
| Wolfram Language型の数式処理 | 式木、Symbol、定義域、論理式、仮定、量・単位 | 簡約、微分、解法、数値評価 | 同値変形の前提条件、複数解、数値解と証明の区別 |
| Rの統計計算 | 表、群、分布、観測値、欠測、標本設計 | 推定、検定、回帰、再標本化、DOE | 検定の適用前提、欠測処理、自由度・精度、乱数と多重比較 |
| Window／分析帳票 | 型付き行集合、順序、時刻、Partition、Frame | SQL Window、移動計算、分位点、ランキング | ROWS/RANGE/GROUPS、NULL、ties、時間帯、隠れた取得範囲の差 |
| WBS／PERT／CPM | 階層WBS、依存有向グラフ、Calendar、Resource、Baseline/Actual | トポロジカルソート、CPM、確率的見積、資源制約最適化 | WBS親子≠先行関係、循環不可、稼働日・期間・遅延の定義 |
| Solver・最適化 | 変数、値域、制約、目的、単位、初期条件 | LP/MIP/CP/非線形/多目的Provider | feasible/optimal/infeasible/unbounded/unknown、証明境界、許容差 |
| 物理系・熱力学 | 系、境界、状態量、流量、接続、方程式、保存則 | DAE/ODE解法、イベント処理、FMI連携 | 温度と温度差、単位・次元、連続／離散の整合、収束 |
| 生命科学 | Species、Compartment、Reaction、Stoichiometry、時系列、Graph | SBML系モデル連携、数値Solver、Pathway表示 | 化学量論、量と濃度、反応速度、SBGN図の意味差 |
| 科学可視化 | 連続値、軸・単位・座標、解像度、Tile、Version、Mapping | 専門Renderer、LOD、統計図／反応図生成 | 色を原値の正本にしない、再描画と編集逆写像の適格性 |

数学・統計・科学の「意味」はProviderによる実装ではなく、既存モデルの定義と必要な分野別契約に帰属する。数学的な公理・定理・アルゴリズムの導入を新たなKnowledge Storeの正本とせず、Source・Contract・Provider版と根拠を既存の仕組みで追跡する。

## 5. 設計文書をStudioから業務・研究アプリへ自然に展開する

編集するMarkdown、表、図、ネイティブ資産は、原形式を保持できるSourceである。説明文から無条件に実行意味を推定せず、機械が検証できる設計要素を既存Semantic/Function/Scenarioへ対応付け、Source ID・位置・Revisionを追跡する。見た目の構成や自動整形は、意味の変更として扱わない。

同じ設計要素を、Studioと一般のアプリケーションで使えるようにする。Studio用の第二DSLや第二Generator正本は作らない。

| 同じ設計上の意味 | StudioでのConsumer | 一般アプリでのConsumer |
| --- | --- | --- |
| 変数・条件・制約・目標 | Inspector、制約入力、診断、試行比較 | 業務ルール編集、配車・人員配置、最適化フォーム |
| 集合・Window・統計式 | DB Workbench、性能計測結果 | BI、会計帳票、観測系列分析 |
| 階層・依存グラフ・期間 | Studio自身の実装WBS、開発進捗 | 案件計画、生産・研究スケジュール |
| 数式・系・反応ネットワーク | 専門ツールキットを載せたモデル編集 | 工学・生命科学の生成アプリ |

**受入に必要な一往復**：Authoring Source → accepted Semantic → Operator Contract／Provider選択 → 生成された実Artifact → 実Call／結果 → Studioと一般アプリケーションそれぞれの実際の利用先 → 独立Expected。Studioの表示が通っただけでは、対象アプリの実行や生成完了を主張しない。

## 6. 設計文書を生成アプリケーションへつなぐ契約

研究・業務・Studio自身の設計を別々の専用言語に分割しない。Markdown、表、数式、Graphviz、ネイティブSQLなどは元の形式を保ち、機械が解釈できる部分を既存の意味モデルとOperatorの契約に結び付ける。

設計文書の役割は次の三つに分ける。

| 設計文書にあるもの | TEI側の扱い | 生成先での扱い |
| --- | --- | --- |
| 利用目的、判断理由、説明、注記 | 原文を保持し出典の位置に戻れる | 説明文・操作ガイド・仕様資料に利用 |
| 型付きデータ、条件、演算、依存、操作 | 確定した意味モデルとSourceを関連付ける | DB/API/Batch/UI/計算Targetを生成 |
| 例、テストパターン、期待値、TODO、外部部品契約 | Scenario、独立Expected、Mockと実Providerを区別する | Mock段階の全体シミュレーションから実結合テストへ移行 |

外部Solverや科学計算部品の実装が未完成でも、設計上の入力・出力・計算前提・エラー・状態を契約として定義し、**TODOとMockを明示した全体シミュレーション**を可能にする。Mockの成功は実Solverの成功には昇格しない。業務プロセスの文章は、意味を保持した図表・DSLから規則的に生成できる密度を目指し、単純な集計手順まで無理に図形化しない。

Studioでは、Schemaを読み取って得た構造や意味の候補を、ツリー、図、Inspector、入力支援などへ投影する構成も検証する。JSON Schemaなどの既存形式とTEIの設計文書を、専用の図面モデルへコピーして二重管理しない。まず原文の参照・読み取り専用表示から始め、固定した対象と版を確認できるようにする。続いて、診断と一項目の編集案を既存の差分・影響確認へ渡し、保存後に原文を再読取して整合性を確かめる。構文解析・意味解釈・表示・逆編集・実行は、それぞれ独立して検証する。これを新たなGrammarエンジンや第二のEditor Runtimeの実装義務とはしない。

業務プロセスや研究の実験手順は、起動条件、処理、状態変化、結果の応答を共通の操作・イベント構造として記述できるか検討する。WBSの作業依存、タイマーによる起動、DOEの実験順序は、似た図面になっても同じ時間・実行意味とは限らない。共通化するのは構造や参照であり、スケジューラや実行Hostまで統一するわけではない。

UI生成では、Studioの編集・比較操作と、生成アプリの運用・承認操作で異なる配置・権限・Targetを認める。共通なのはSource/Meaning/Function/Operator/Expectedであり、固定のUI実装ライブラリではない。Studioの選択・Pin・改訂確認と生成アプリの入力・更新許可も混同しない。

## 7. 計算の意味と実装を分ける契約

計算の要求を意味上のProblem/Planとして記述し、実行するProvider/Target、実行結果の解釈・受理と区別する。必須の共通フィールドを増やしすぎないため、次は契約の**確認項目**であって、新しいCore構造の確定案ではない。

| 確認項目 | 記録すべき情報 |
| --- | --- |
| Problem/Plan | 入力、値域、制約、評価基準、アルゴリズムの選択条件 |
| Implementation | Provider/Toolchain/Algorithm・ライブラリ版、Lock、数学的前提 |
| Run | 実験計画版、データの版、乱数種、計算環境、Attempt、実消費入力 |
| Result | 結果の定義、単位・精度・誤差、計算状態、時間・資源費用、収束とGap |
| Evidence | 参照期待値・実結果、失敗原因、実Artifact、観測範囲、利用したConsumer |
| Acceptance | 独立Expectedへの一致、分野専門家/Ownerによる結果の用途別受理 |

World Fingerprint／Model Revision／Artifact Revisionと、Experiment Plan／Run／Result identityは互いに代用しない。Byte一致で数学的正しさを保証しない。乱数・浮動小数点・並列計算の再現性は、同一入力再実行、許容差内一致、独立検証を別の主張に分ける。

### Solverの結果を扱う際の区別

- 実行失敗と数学的な不可能（infeasible）を分ける。
- 解の存在（feasible）と最適性の証明（optimal）、許容差内の近似（gap）、未解決（unknown/timeout）を分ける。
- 単目的、優先順位付き、多目的/Paretoを勝手に一つの加重合計へ変換しない。
- 物理単位や定義域の違反は、求解へ渡す前に分かる範囲で検査する。
- 解を業務上の確定や外部効果の許可へ自動昇格させない。

### 実験計画法で保持する情報

- 水準の全組合せ列挙と、実験単位、ランダム化、ブロック化、反復、交互作用を区別する。
- 結果を見てから選んだ仮説と、事前に固定した仮説を区別する。
- 設計上の条件が一致しても、観測欠落、順序効果、交絡、母集団の違いは別途評価する。

## 8. 数値計算の品質と製品化の判断基準

### 8.1 数値・科学処理に共通する確認事項

- **QuantityとDimension**：物理量の値、単位、次元、絶対温度と温度差、換算時の精度・オフセットを区別する。
- **ExpressionとEquality**：プログラム代入、数学的等式、制約、常微分・代数方程式、論理命題を表示記号だけで同一視しない。
- **DataとObservation**：観測時刻、取得時刻、改訂、欠測、外れ値、標本集団、取得範囲・権限を区別する。
- **ExperimentとProduction**：実験計画、Run Attempt、評価、業務確定、外部効果の責務と承認を分離する。
- **UncertaintyとGuarantee**：計算誤差、統計的信頼区間、予測不確実性、SolverのGap、実行結果の資格は異なる意味である。
- **Domain Predicate**：分析上の相関・予測と因果的主張、数値的近似と論理的証明など、分野ごとの強い主張をOperatorの成功で自動受理しない。


数式・単位・評価規則については、別途検討中の`*.tei.md`記法の試作でも、型とOperatorが意味を決める必要性が明らかになっている。ただし、試作で式を読めたことをTEI本体のLanguage／Operator受理と混同しない。数値の基礎的な反例は次のように固定する。

| 題材 | 期待する意味と確認事項 | 誤って受理しないもの |
| --- | --- | --- |
| `0.1 + 0.2` | Decimalと二進浮動小数点では結果の表現・比較条件が違う。宣言された数値型で照合する | 表示が`0.3`なら、すべての型で厳密に一致すると判断すること |
| `9007199254740993` | 整数としての正確な値を保持する必要があるなら、IEEE 754 binary64への暗黙変換を許さない | 丸めた値を元の整数と同一視すること |
| `10 mm + 20 ms` | 長さと時間は次元が違うため、加算できないと診断する | 同じ数値型というだけで加算すること |
| `-1 degC` | 絶対温度・温度差・単位変換と述語の前提を区別する | 摂氏の符号をそのまま熱力学温度の正負とみなすこと |
| `sqrt(x²) = abs(x)` | 実数`x`の条件を付けて判断する | 定義域を指定せず、記号の変形を普遍的な証明とすること |

これらは**意味・型の受入を判別するための独立した期待条件**であり、現時点でTEIの数式Reader／実Operator／科学計算Providerに合格したテストではない。組み込みOperatorの増設より前に、既存の型・Facet・Source・Operator契約で表せるかを確認する。

### 8.2 ツールキットを独立した製品候補として比較する

ツールキットの技術構成は既存[#951](https://github.com/hat47x/tei-platform/issues/951)/[#1016](https://github.com/hat47x/tei-platform/issues/1016)などのPackage・Contract・Contribution・Version・Scopeに従う。新たなPlugin階層やRegistryを必須としない。**ツールキットは実用上の構成・配布・学習の単位**であり、技術的な単一Pluginとは限らない。

| 比較する軸 | 測定・確認するもの |
| --- | --- |
| 使い始められるか | 代表データから最初の正しい成果を得るまでの操作、習得負荷 |
| 時間を減らせるか | 既存R/Python/Mathematica/PMツールでの同一作業との比較 |
| 意味と品質 | 計算契約の同義性、専門標準、Independent Expected、専門家による検証 |
| 構成と運用 | Provider調達、ライセンス、更新、インストール、異常時の扱い |
| 生成資産の再利用 | Studioから非Studioアプリへ戻せるSource/Meaningの比率と欠落 |
| 市場適合性 | 現利用者への課題調査、代替ツール、継続利用・支払意思等の検証 |

特定専門市場に深く入る判断は、上表の証拠で行い、「汎用性が低いからCoreに入れない」という判断を専門ツールキットの不採用理由に転用しない。外部の数理・生命科学コードやデータを移植・再配布する場合は、公開手法の独立実装と第三者成果物の利用条件を区別して判断する。

### 8.3 作業順序と受入の引渡し

- **P0を変更しない**：Studio Desktop実セルフビルド（[#2831](https://github.com/hat47x/tei-platform/issues/2831)/[#4583](https://github.com/hat47x/tei-platform/issues/4583)）。数理Pluginを依存に追加しない。
- **並行P0設計**：TA-01a/02aのFixture、Fit/Gap、標準表現型とSourceの結合の検討。Owner #2495/#2497/#2387/#3791へ戻す。
- **P1実際の利用先**：TA-01/02をHeadless・Studio・非Studioの別Consumerで実証。独立Expectedと現行資格を別Claimに保持。
- **P2専門計算**：TA-03a/04aを小さな外部Provider・Mock→実Providerへ段階接続。初期から巨大な汎用科学実行機構を設けない。
- **P3専門製品化**：数式・物理系・生物系の専門ツールキットは、具体的な利用者とワークフロー・専門規格・実計算の受入を得て個別に判定する。

**未受理事項**：新たな汎用数式型・文法、Solver/DOE Provider、数値品質、Windows実際の利用先、専門業務システムの生成、市場適合。資料・Issue・Mockの整備と、実装済み・製品受理を混同しない。

## 9. 専門ツールキットの構成と製品化

**Plugin**は技術契約に基づく拡張単位、**Toolkit**は利用者が一連の課題を解くための構成物である。ツールキットはモデル雛形、Operator、Provider、Studio編集面、生成用UI、検証Case、レポート、説明を束ねる。ただし全要素を必須とはしない。

| ツールキット候補 | 最初の製品的な一巡 | 共通機構に還元する部分 | 専門部分 |
| --- | --- | --- | --- |
| Analytics & Reporting | SQL/時系列の集計→表／図→レポート | Query、Window、Snapshot、Mapping | 分野別指標・表示規則 |
| Project Planning | WBS＋依存DAG→CPM→ガント／変更比較 | Graph、Calendar、制約、評価 | 工程・資源・計画手法 |
| Statistics & DOE | 因子設計→試行→分析→検証報告 | Sample、Evaluate、Result/Evidence | 推定・検定・実験方法 |
| Solver & Optimization | 制約入力→実Solver→結果比較→承認 | Problem、Constraint、Provider Contract | 求解方式、目的の意味 |
| Mathematical Modeling | 式→変形／求解→検証・表示 | 式・論理・単位・誤差 | 数式処理の専門実装 |
| Physical Systems | 系／保存則→外部計算→時系列図 | Graph、Quantity、状態・時間 | 熱・流体・動力学の専門意味 |
| Systems Biology | SBMLモデル→反応計算→SBGN等の図 | Graph、MultiDim、Mapping | Species/Reaction等の専門意味 |

市場優先順位は「Coreへ貢献するか」だけで決めない。専門家の作業時間削減、現行ツールの不足、共有・配布・ライセンス、専門標準適合、保守可能性、得られる製品価値を別票で評価し、仮説・実測・利用者評価を混同しない。

第三者製品の仕様・公開された手法を参照することと、著作権で保護されたコードや素材を移植・再配布することは別判断とする。Rパッケージ・数式処理エンジン・生物学用データには実装単位のライセンスと配布条件を確認する。

## 10. 異分野での検証事例と独立した期待結果

| ID | 入力と実行対象 | 独立Expected／負例 | 製品上のConsumer |
| --- | --- | --- | --- |
| TA-01 Window | 同値の取引行と時刻付き観測データ、NULL・同順位・時刻境界を含む | frameの差で結果が変わること、Native SQLの取得範囲不明を完全集計と称さないこと | Studio DB Workbench＋一般分析アプリ |
| TA-02 Planning | WBS 6項目、依存DAG、非稼働日、2資源 | 最長経路の独立手計算、依存循環拒否、CPMと資源制約付き解の差 | Studio開発計画＋業務案件WBS |
| TA-03 Solver | 小さな制約充足と最適化問題 | feasible/optimal/infeasible/timeout/unknownを区別、単位不一致拒否 | 配置/割当アプリ、比較Inspector |
| TA-04 DOE | 2因子・2水準、ブロックと乱数種を固定した小事例 | 単なる直積列挙≠適切なDOE、欠測・交絡・実験順を保持 | TEIビルド性能測定＋品質分析アプリ |
| TA-05 Mathematics | 前提付き式変形・複数解・数値近似 | 前提のない平方根・除算の変形拒否、近似値≠証明 | 数式・業務計算の双方 |
| TA-06 Dynamics | 単純な熱収支モデル、単位・初期条件・時間刻み | 次元の不一致拒否、保存則の差分、数値刻みの影響を検出 | シミュレーションToolkit |
| TA-07 Biology | 2つのSpeciesと反応、Compartment、Rate | 量/濃度の混同拒否、反応方向・係数・図の意味喪失を検出 | 生化学Pathway Toolkit |
| TA-08 Visualization | 同一データの表/図/帳票、解像度違い | 色・レイアウト変更による原データ同一性維持、編集逆写像不能を明示 | Studioと生成アプリ |
| TA-09 Provenance | 同じモデル＋違うProvider版／乱数／Compiler | 再利用可否を別Claim、旧実行の結果で現行Providerを保証しない | 実験比較・Build・報告書 |

最初から全ケースを実装しない。TA-01/02を汎用構造の早期実証、TA-03/04をOperator実行と計算契約の検証、TA-05〜08を専門ツールキットの圧力ケースとする。実装済みの能力やCI成功として記述しない。

## 11. 実装時に照合する独立した期待結果

「説明ができること」と「生成して正しく動くこと」を分けるため、まず手計算や別系統の実装から期待値を定め、既存のScenario/Driverへ引き渡す。以下の値は**設計上の固定Fixture**であり、TEI実行による計測結果ではない。Test Pattern表や必要時のLean等による形式検証は、既存[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)の独立Expectedの一表現として扱い、第二のTest Runnerを導入しない。

### TA-01a：Window計算と行順序

対象系列を順序が一意な4行（値10、20、30、40）とし、行フレーム「現在行と直前2行」の平均を求める。

| 行 | 値 | 参照する値 | Expected |
| --- | ---: | --- | ---: |
| 1 | 10 | 10 | 10 |
| 2 | 20 | 10、20 | 15 |
| 3 | 30 | 10、20、30 | 20 |
| 4 | 40 | 20、30、40 | 30 |

- 順序を削除したQueryを同値扱いしない。時刻列に同順位がある場合、追加の安定順序キーまたは結果の未確定状態が必要となる。
- NULLを追加した別Fixtureでは、SQLの`AVG`がNULLを集計対象から除外することと、専門時系列Operatorが欠測値をどう扱うかを別Contractで検証する。NULL→0の黙示置換を認めない。
- 同じ4行でも`ROWS`と`RANGE`、カレンダーの3日間と直前3行は同じ処理とは限らない。
- Native SQLのRLS/Limitや非観測の条件により全行を取得したか不明な場合、`complete`な集計結果として受理しない。

### TA-02a：WBSと依存関係、資源制約の差

作業A=2、B=3、C=4、D=2（いずれも同一の時間単位、資源と休日は一旦無視）。依存関係はA→B、A→C、B→D、C→Dとする。WBS親子関係はこの依存関係とは別に保持する。

- CPMの最早時刻：Aは0–2、Bは2–5、Cは2–6、Dは6–8。完了時点は**8**、クリティカルパスは**A→C→D**、Bの余裕は**1**。
- BとCが同時に使えない専有資源を1単位だけ必要とする別Fixtureでは、両作業を直列化する必要があり、同じ依存条件で最短完了時点は**11**。この差を単なるCPM誤差ではなく、問題の制約追加として区別する。
- 依存DAGを循環させた場合はスケジュール計算前に拒否する。稼働日・休日・実績を追加した結果は、上記の単位時間Fixtureと混同しない。

### TA-03a：Solverの結果と状態

整数変数`x,y ∈ {0,1,2,3}`、制約`x+2y ≥ 4`、目的`min(x+y)`とする。手計算で最適解は**x=0、y=2、目的値2**。ただし実Providerがこの値を返しただけでは、最適性保証が得られたとは扱わず、実装の証明・Gap条件も確認する。

矛盾する別Fixture `x ≥ 2` かつ `x ≤ 1` の場合は、通常の解なし（infeasible）である。Timeout、実行エラー、外部Provider不達、unknownをinfeasibleへ読み替えない。

### TA-04a：DOEと「組合せ」以上の意味

要因A、Bがそれぞれ2水準で、同一条件を2回反復する計画を用いる。全組合せは**4通り**、実験単位は**8件**。各組合せの反復数が2であることと、乱数種・ランダム化法・ブロック・実行順序が記録されることを別々に期待する。

設計を通しただけでは、実際の試行が行われたこと、交絡がないこと、因果的な結論が成立することを主張しない。観測結果のない未実行Runや脱落を欠落のまま扱う。

### TA-05a：数学的意味の保存

実数`x`に対し、`√(x²) = |x|`であり、無条件に`x`へ簡約できない。反例として`x=-3`なら結果は3である。仮定`x≥0`が確認できる場合にのみ`x`へ変形可能となる。記号変形・数値近似・形式的な証明は別の能力として扱う。

これらのFixtureでは、TEIモデル、生成した実行コード、Studio表示、非Studioアプリ表示、説明・報告文に**同じ条件と期待値**が維持されることを確認する。Provider AとBの出力一致だけを独立Expectedとみなさない。

## 12. 実装の順序と完了条件

| 段階 | 作業 | 退出条件 |
| --- | --- | --- |
| P0 並行設計 | #2495/#2544/#2497/#4350などと照合したFit/Gap票、TA-01/02独立Expected、ツールキット候補を登録 | DSL/Core追加なしで表現可能な範囲、不可な範囲、Owner判断箇所が分かる |
| P1 Headless縦断 | Window＋Planningの各1件を既存Source→Operation/Provider→結果→独立Expectedで動作させる | 実入力・選択・実Call・出力に同一Source/Revision・Attemptの帰属がある |
| P2 実際の利用先 | Studioと非StudioのStudioと一般アプリの双方へ同一意味を投影し実使用する | 単なる図・合成結果ではなく、Target artifactと受領を別々に確認 |
| P3 専門能力 | Solver/DOE、次いで数式・物理・生物系のProvider/Rendererを適用する | 専門規格、数値的意味、ライセンス、負例、ドメイン専門家による受理 |
| P4 製品選定 | ツールキットごとに利用者の試行・生産性・保守費・差別化を計測する | Core汎用性と専門市場への適合性を別尺度で判断 |

全体P0は引き続き[#2831](https://github.com/hat47x/tei-platform/issues/2831)/[#4583](https://github.com/hat47x/tei-platform/issues/4583)の**非Plugin Studio Desktop Stage1→Stage2実再構築・生成したWindows WebView2 Consumerでの実使用**である。Toolkit機能をそのGateに加えない。計画・実測の小規模Dogfoodは並行して進められる。

反証の例：Source A→B→Aで旧計算結果を現在のものとして再利用する、同じ値域の別Facet演算を自動選択する、WBS親子を先行関係と扱う、NULLをゼロに変える、Window順序を省く、近似解を最適性証明とみなす、グラフ表示から元データへの可逆編集を偽装する、試験用Mockの成功を実Providerと実際の利用先の成功として扱う。いずれも不合格とする。

## 13. 計算の共通性を判断する基準

数理・統計・計画・科学分野を一つの基盤へ収める際に、共通化すべきものは「同じ見た目の構文」ではない。利用者が定義する値、条件、関係、計算の要求を、意味を失わずに保持し、どの実装を選んでも契約の違いが分かることである。TEIの標準DSLは、専門家が理解しやすい記述を優先する。数式や関数名を大量に予約語として追加する方針は採らない。

計算には、結果を一つの値として求めるものだけでなく、式の変形、制約を満たす候補の探索、実験条件の設計、時間に伴う状態変化などがある。それぞれの計算目的を区別したまま、既存のData・Function・Rule・Relation・Operator契約で受け止められるかを検証する。

| 処理の種類 | 利用者が求めるもの | 共通化する候補 | 同じものとして扱わない条件 |
| --- | --- | --- | --- |
| 集計・Window | 集合や順序に基づく派生値 | 型付き集合、粒度、順序、範囲、計算規則 | NULL、取得範囲、同順位、フレームの違い |
| 記号計算 | 前提を保つ数式の変形・求解 | 式、記号、定義域、仮定、変換関係 | 無条件の同値、近似値と証明の混同 |
| Solver | 制約を満たす解や目的値 | 値域、制約、目的、評価条件 | 実行成功と可解性、実行結果と最適性の混同 |
| 実験計画法 | 比較・検証のための試行条件 | 要因、条件、実験単位、観測・評価 | 組合せ列挙と実験設計、相関と因果の混同 |
| スケジューリング | 作業・資源・暦を考慮した配置 | 階層、依存、期間、制約、実績 | WBS親子と先行関係、CPMと資源制約解の混同 |
| 動的システム | 状態の時間変化と相互作用 | 状態、量・単位、関係、時刻、イベント | 微分・代数・離散イベントの評価規則の違い |

ここで挙げた概念は、正式なCore型や新しいDSL予約語の一覧ではない。まず既存の型・Facet・Role・Operator Contractへ対応付け、足りない意味を具体的な反例で示す。例えば、SQLの`PARTITION BY`と実験計画法のブロックには「集団を分ける」という共通点があるが、その分割の統計的な意味と演算規則は異なる。同じ`Group`という名称にまとめることだけでは汎用化したことにならない。

### 横断Fit/Gap票の最小記録

検証対象ごとに、(1) 原文と意味の定義元、(2) 必要なデータ構造・Facet、(3) Operatorが要求する計算意味、(4) Provider/Targetが実際に満たす範囲、(5) Studioと一般アプリケーションの操作、(6) 意味を失う変換・編集・計算の反例、(7) 独立した期待結果、の七項目を記録する。

変換が一方向にしか成立しない場合は、その範囲を明示する。既存の数学・科学言語をTEIへ無条件に完全変換したとみなさず、原文のまま保持する経路も正規の選択肢とする。標準表現型に収まらないことと、計算ができないことは別の問題として扱う。

## 14. 設計・計算・実行・受理を分ける

実験計画、最適化、性能比較、帳票の集計結果には、計算前の設計、選択された実装、実際に渡した入力、得られた結果、用途に応じた採否判断がある。これらの対応を、既存のSource、Operation、Build、実行Attempt、Evidenceと結び付ける。

| 段階 | 保持・確認するもの | 確認できたとはみなさないもの |
| --- | --- | --- |
| 設計 | 対象、条件、計算規則、想定する結果、Source位置 | 元の文章が自動的に正式な意味として受理されたこと |
| 構成 | Operator契約、必要な能力、Providerとその版、実行先 | Providerの宣言だけで実呼出しが成立したこと |
| 試行 | 入力データの版、取得範囲、乱数種、反復、呼出しAttempt | 設計したすべての試行が実行されたこと |
| 観測 | 実際の返答、解の状態、精度、欠測、警告、費用 | 数値が返っただけで、最適性や科学的妥当性が保証されたこと |
| 検証 | 独立した期待結果、誤差条件、負例、再実行の条件 | 異なるProviderの結果一致だけで独立検証が済んだこと |
| 受理・利用 | 確認した主体、用途、実Consumerが受け取った結果 | 計算結果が業務確定、外部効果の許可や製品完成へ自動昇格したこと |

既存のWorld Fingerprint、Model Revision、Artifact Revisionは計算Runの同一性を代用しない。入力値が同じでも、取得時点、Providerの版、乱数種、実行環境、計算精度が異なる場合がある。再利用してよいのは、対象となるClaimに必要な条件が改めて満たされるときだけである。

数値結果を比較する際は、ビット単位の同一性、許容差内の数値的一致、数学的な同値、統計的な妥当性、業務上の受理を別の判断として扱う。近似的な結果に必要な誤差の種類と範囲は、分野・演算・用途ごとに定める。共通の浮動小数点許容差を全Operatorへ強制しない。

この扱いは、TEI Studioのビルド性能比較にも共通する。生成された成果物が同じでも、測定対象のWorkload、Cache状態、実際の実行経路が違えば、改善の証拠としては不足する。逆に、実測が改善していてもSourceの意味が変わった場合は同等な最適化として受理しない。

## 15. Studioと生成アプリケーションが共有する編集の仕組み

TEI Studioは、設計文書の構造を読むだけの専用IDEにしない。Schema、Markdown、表、グラフ、数式、SQLなどのSourceを解釈できる範囲でモデルに対応付け、ツリー、図、Inspector、入力支援、診断、差分へ投影する。この仕組みを、専門ツールキットを組み込んだアプリケーションにも利用できるようにする。

最初の題材は、外部形式として広く使われるJSON Schemaの**固定した小さな例**とする。SchemaをすべてTEI DSLへ変換するのではなく、プロパティ、参照、必須条件、値の制約を読み取り、原文の位置に戻れる表示を作る。見た目を変えただけで意味が変化しないこと、構造を一意に戻せない表示からは無条件に書き戻さないことを確かめる。

編集は次の順序で検証する。

1. 固定したSourceとRevisionを読み取り、構造と原文位置を表示する。
2. 対象を選び、どのSource occurrenceに対応するかを固定する。表示上の一時的なフォーカスだけでは編集対象とみなさない。
3. 一項目だけの変更案を作り、型、参照、影響する範囲、変更しない部分を示す。
4. 元のRevisionが変わっていたり、逆写像が一意でなかったりする場合は、書込みを止めて再選択を求める。
5. 承認された変更を元の文書へ局所適用し、再読取と再表示によって、対象外の内容を保てたことを確認する。

この一連の流れは、StudioのSchema編集に限らず、WBSの作業、グラフの辺、分析式、科学モデルのパラメータを編集する際にも応用できる。ただし、専門形式ごとの編集可能範囲はそれぞれ明示する。Coreに新しいParser、汎用の文法実行エンジン、独立した編集用Runtimeを加えることを、初期実証の条件にはしない。

**優先順**は、既存[#2831](https://github.com/hat47x/tei-platform/issues/2831)/[#4583](https://github.com/hat47x/tei-platform/issues/4583)のStudio Desktop実セルフビルドを全体P0、Schemaの読み取り専用表示・原文への移動を並行する小規模な設計検証、編集・再投影およびDSL自己記述を後続の検証とする。現行のBuilder、通常CLI、Wails実Consumerの完了条件を変更しない。

## 16. 最初の三つの薄い縦断実証

全分野の機能を先に実装せず、現在の契約で表せる範囲を最小の事例で確かめる。ここでは、既存のTA-01〜09を**実装可能な順序と差分の条件**へ落とす。新しいScenario体系は作らず、既存[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ引き渡す。

### 16.1 ウィンドウ集計：まず小さなQueryから始める

四つの値10、20、30、40を一意な順序で扱い、現在行と直前二行の平均10、15、20、30を独立した期待結果とする。次にNULL、同順位、Partition、空集合、取得範囲の部分性を加え、結果の意味が変わる条件を確認する。

最初に確認するのは、既存のQueryとSQL方言の契約が、必要な`WINDOW`構成要素や実行条件を運べるかである。`WINDOW`句を生成できることは、任意のウィンドウ関数やフレーム・データ型に対応した証拠ではない。実際のDBを読む段階では、既存[#2387](https://github.com/hat47x/tei-platform/issues/2387)/[#2586](https://github.com/hat47x/tei-platform/issues/2586)の実Read、取得範囲、独立Consumer受領の条件を使う。Studioと一般分析アプリで同じ値を表示するだけでなく、どのSource・入力・Providerの結果かをたどれるようにする。

### 16.2 工程計画：階層と依存を混同しない

WBSの親子関係と作業の先行・後続関係を別の構造として保持する。A=2、B=3、C=4、D=2という小さな作業群で、A→B、A→C、B→D、C→Dを設定した場合、資源制約のない最短完了時点は8であり、A→C→Dがクリティカルパスとなる。同じBとCに排他的な一つの資源を割り当てれば最短11になる。

**動く（試験だけ、2026-12-09）**：TA-02aの固定Fixtureを、手計算の独立Expectedとともに[`tools/reference-planning-cpm`](../../tools/reference-planning-cpm/README.md)として実装した（入力候補・期待値は[`plan/fixtures/planning-cpm/`](../fixtures/planning-cpm/README.md)）。確かめたのは六つである。(1) base fixtureのCPM（完了8、Bの余裕1、クリティカルA・C・D）が手計算と一致する。(2) 専有資源の追加はCPMの答え（8）を書き換えず、直列化の答え（11）を**別の問い**として返す。並びは資源の作業同士の**到達可能性**（他の作業を経由する間接順序を含む）を満たす優先度つきトポロジカル順（優先順はearliest start、同点はtask id）で、一般の最適性は主張しない。同点でID順が依存と衝突する境界（Z 0 → A 1 を両方資源に載せる）、間接依存の境界（Z→X→A、資源はZとAのみ）はどちらも依存を満たす並びになり循環しない。(3) 依存循環は`rejected`になり、完了欄を持たない。循環の構成員を**強連結成分として**構造化して名指し、ループの下流にある非構成員を混ぜない。ゼロで埋めない。(4) WBS親子を先行関係として読む変異はbase fixtureを循環させるので、**既定の読み方が親子と依存を分けていること**を試験が固定する（`TreatParentsAsPrecedence`変異）。(5) 期待値の読み手自体を拘束する試験がある: 完了0の捏造、循環メンバーの混入、識別子2件を1項目へ畳んだ報告は不一致になる。完了欄の値固定と不在要求の併記は読み込みの段で拒む。期待値を8→9へずらす変異と、余裕計算を破る変異が落ちることも実測した。(6) 日数の合計が表現域を超える加算（A=MaxInt → B=1）は折り返した値を日程として返さず`DURATION_OVERFLOW`で拒否する。CIは[`tei-planning-cpm-ci.yml`](../../.github/workflows/tei-planning-cpm-ci.yml)が3件のfixtureのCLI照合と、終了コード契約（一致0・不一致1・不正入力2・Expected無しの`rejected`は0）を実バイナリで確かめる。各作業の`duration`は必須であり、欠落をmilestone 0として読まない。**未実装**：暦（稼働日・休日）の反映、確率的見積（PERT）、資源最適化、実データ・実画面・実PostgreSQL、`tei`バイナリへのCLI公開、Core型・製品構文・プラグイン契約の採用（#2495・#2501・#2514・#1180への引渡し対象）。

実装では、データ構造を表示すること、CPMを計算すること、資源を考慮して予定を決めること、実績を保存することを別々に検証する。暦の休日や時刻帯の意味は、時間単位だけの例を通した後に追加する。TEIの開発計画と一般案件のWBSで同じ編集・計算契約を共有できるかを確かめるが、Studio用のProject Managerを先に必須としない。

SUIのカードやキャンバス上の島は、検討中の情報を整理するための表示・分類であり、作業の実行順序を確定したものではない。SUIから工程管理へ展開する場合も、元カードのIDと出典・受理状態、WBSの作業ID、依存DAGの辺ID、工程計算の結果を別々に追跡する。自動配置や階層化を理由に依存関係を推測してはならない。

### 16.3 Solverと実験計画法：計算契約の差を確認する

Solverでは、値域・制約・目的を先に定め、実Providerの`feasible`、`optimal`、`infeasible`、`unknown`などの結果を区別する。最適解が返る場合と、最適性が証明された場合は別の主張である。実験計画法では、二要因・各二水準・二反復で四条件・八試行を定義し、実行順、乱数種、脱落、観測値を保持する。

両者は同じ「条件と結果」を扱うが、Solverは目的に沿って候補を探索し、実験計画法は条件の影響を調べるための実験を構成する。通常の条件列挙を実験計画法として受理しない。最初は外部部品の入出力契約とMockによるシミュレーションを認め、実Providerでの計算、独立検証、専門家による解釈を後段で確認する。

## 17. 専門ツールキットを製品として判断する条件

専門ツールキットの価値は、その分野の利用者が課題をどこまで解決できるかで判断する。数式処理、生命科学、物理シミュレーションなどは、汎用性が高いものだけを残すのではなく、専門的な能力を深く提供する選択肢を保持する。

ただし、数式やアルゴリズムを一つ呼び出せるだけでは、実用的なツールキットの完成とはしない。入力や既存資産の利用、モデルの編集、計算、結果の可視化、誤りの診断、出典の確認、レポートと成果物の受渡しまでを、対象分野で必要な範囲に限定して評価する。技術面の評価と、実際の利用者の生産性・継続利用・市場性の評価を別に記録する。

Toolkitの構成は、既存のPackage、Contract、Provider、Generator、表示用Contributionと構成Lockの仕組みで表せるかを先に確認する。専門分野ごとのソフトウェア、ライブラリ、データ、モデルの利用条件は、導入先・生成物への同梱・再配布のそれぞれで確認する。外部エンジンの採用がTEI本体の単一Goバイナリ配布を崩す場合は、本体に埋め込むのではなく、必要な生成Targetや外部実行環境との連携を優先する。

**採用の判断は二つ**に分ける。汎用基盤へ取り込むかは既存Core/DSL/標準データ・OperatorのOwnerが、専門ツールキットとして提供するかは対象分野の用途・利用者・必要な機能を根拠に検討する。後者の判断を前者の採用と取り違えない。

## 18. 既存計画への具体的な引渡し

| 優先順 | 次に作るもの | 主な既存Owner／接続先 | 受入の条件 |
| --- | --- | --- | --- |
| 全体P0（変更なし） | TEI Studio Desktopの実Stage1→Stage2セルフビルド | [#2831](https://github.com/hat47x/tei-platform/issues/2831)、[#4583](https://github.com/hat47x/tei-platform/issues/4583) | 生成した実Windowsアプリの起動・利用と、そのSource/Artifactの追跡 |
| 並行設計 | Window・WBS・Solver・DOEのFit/Gap票 | [#2495](https://github.com/hat47x/tei-platform/issues/2495)、[#2497](https://github.com/hat47x/tei-platform/issues/2497)、[#988](https://github.com/hat47x/tei-platform/issues/988) | 既存の意味・構造で表現できる範囲と、失われる情報が明確 |
| 最初の計算実証 | TA-01のWindow計算と独立した期待結果 | [#2387](https://github.com/hat47x/tei-platform/issues/2387)、[#2586](https://github.com/hat47x/tei-platform/issues/2586)、[#1180](https://github.com/hat47x/tei-platform/issues/1180) | Source→実Provider→結果→独立した期待値を区別して検証 |
| 次の構造実証 | TA-02のWBS/依存DAG/CPM | [#2495](https://github.com/hat47x/tei-platform/issues/2495)、[#2501](https://github.com/hat47x/tei-platform/issues/2501)、[#2514](https://github.com/hat47x/tei-platform/issues/2514) | 階層・依存・資源の意味を保ち、期待結果と負例を照合 |
| 並行する編集検証 | 固定JSON Schemaの読み取り専用表示とSource位置への移動 | [#2497](https://github.com/hat47x/tei-platform/issues/2497)、[#2620](https://github.com/hat47x/tei-platform/issues/2620)、[#1124](https://github.com/hat47x/tei-platform/issues/1124) | 原文の保持、安定した対象選択、編集不能な写像を明示 |
| 後続の専門実証 | Solver/DOE、物理系・生命科学の連携 | [#951](https://github.com/hat47x/tei-platform/issues/951)、[#1016](https://github.com/hat47x/tei-platform/issues/1016)、[#3791](https://github.com/hat47x/tei-platform/issues/3791) | 専門的な意味、計算品質、外部Provider、配布条件を確認 |

### CLI/MCPから始める、意味のあるセルフビルド

別途進めているTEI本体のセルフビルド設計では、初期段階からStudioのGUIを必要とはしない。むしろ、CLI/MCPから `*.tei.md` の設計要素を読み、受理済みの意味を使ってコードを生成し、その生成結果をテストする経路を先に確立する。数理・統計ツールキットは、この方式が実際に効果を持つかを測る小さな題材になる。

現時点で実行済みなのは、既存GoのSQLite方言生成器を使ったWindow計算の限定テストである。CTEやSQLをGoテスト内の文字列に記述したことを、TEI自身による計算定義や生成器のセルフビルドとは数えない。以後は次の違いを検証する。

| 段階 | 計算・生成の担当 | 必須となる観測 | 現状 |
| --- | --- | --- | --- |
| C0：既存機能の参照 | 固定Fixtureと既存SQL方言生成器 | 生成SQL、実SQLite行、独立Expected | SQLite方言CIは限定合格 |
| C1：TEI定義の実消費 | `*.tei.md` の型付き要素から既存の意味・Operatorへ結ぶ | Source位置・Revision・適用条件、生成物に届く変更、拒否すべき未対応 | 未実証 |
| C2：TEIからのコード生成 | 受理された計算の定義をGo等のTargetへ変換 | Native SQL文字列の委譲だけでなく、構造・規則を用いた生成差分と独立テスト | 未実証 |
| C3：生成Pluginの自己適用 | Generator／Operator／検証Pluginの実装可能部分をTEI定義から生成 | Plugin自身の生成・ビルド・次回利用、Targetの版と適合 | 未実証 |
| C4：実利用先での受領 | 通常CLI／MCP経路、続いてStudio・一般アプリ | 実選択、実Call、生成Artifact、Consumer受領・開示条件 | 未実証 |

C1からC4は新しい製品Gateを追加する名称ではなく、既存[#988](https://github.com/hat47x/tei-platform/issues/988)、[#1121](https://github.com/hat47x/tei-platform/issues/1121)、[#2600](https://github.com/hat47x/tei-platform/issues/2600)、[#2831](https://github.com/hat47x/tei-platform/issues/2831)等の計画に対する**用途別の検査段階**である。C0の成功をC1以降へ流用しない。また、C1の最初のReaderが未接続であれば、正規の受理済みReaderを使ったものとして報告せず、欠けている経路を明示する。

TEI化の進捗は単純なファイル数や生成コード行数で判断しない。**計算の業務・数学的意味、入力・出力・例外、生成規則のうち、どこまでを`*.tei.md`から再生成できるか**を機能単位で記録する。外部Go関数への単純な委譲、一般のライブラリ呼出し、TEIが意味を保って生成した計算コードを区別する。定義の簡潔さも、隠れたGoコードを増やして達成したものと混同せず、同じ意味・期待結果を保った改訂前後で比較する。

Studio・SUI・CLIからAIハーネスへ設計対象を渡す際は、表示中の文字列やGraphの座標ではなく、**選択したSubject、Source occurrenceとRevision、必要な関係・依存、現在の利用資格**を特定する。提案した編集を自動承認とみなさず、既存のSource-backed Patchと受理手順に戻す。この情報は既存の選択・参照・Providerの契約を使用し、専用のハーネスABIや意味権限を新設しない。


### 既存の生成器Referenceと、数理Toolkitの未接続部分を照合する

TEIには、**受理済みValidationからGoの実装を生成して独立Expectedで選抜する**Reference経路がすでにある。[生成器作成の標準方式](AI_GENERATOR_AUTHORING_STANDARD_2026-11.md)と[`reference-generator-selection`の実装・Fixture](../../tools/reference-generator-selection/README.md)を、数理Toolkitの生成器検討より先に参照する。

このReferenceの最小題材は`sales.order_line.quantity_positive`であり、受理済みWorkspaceのValidation（kind `positive`）を契約で固定する。生成器Sourceは`deterministic-transform-v1`、実評価器は`internal/plugin/transform`、Target成果物はGoの検証プログラムである。独立Expectedは[契約](../../tools/reference-generator-selection/testdata/validation-positive/contract.json)と[Fixture](../../tools/reference-generator-selection/testdata/validation-positive/fixtures.json)から参照でき、正値・ゼロ・負値・高精度小数と、missing／null／type-mismatchを区別する。誤った生成器が同じFixtureで不合格になることまでReferenceの設計対象としている。

**現在の実装が示す範囲を過大評価しない。** このGeneratorは受理済みValidationを入力とするが、`*.tei.md`に書かれた表・式を直接解釈しない。現在のValidation生成対象は`positive`に限定され、`AVG`、`PARTITION BY`、`ROWS`、`RANGE`からSQLを作る実装ではない。既存のSQLite方言テストは逆に、型付き`SelectOptions`からSQLを生成・実行できるが、受理済みTEI定義からその`SelectOptions`を構成する経路を証明していない。**この二つの成功を足してC1／C2達成とはしない。**

| 既存の実装・検証 | すでに担っている役割 | 数理Toolkitへ進む前に足りないもの |
| --- | --- | --- |
| `validation-positive`の生成器選抜 | Workspace上のValidation契約→Transform Source→Go成果物→独立Expected | Markdown Reader、数理Windowの意味、Query/SQL Targetへの適格な入力生成 |
| SQLiteのWindow回帰（`window_reference_test.go`／`window_frame_change_test.go`） | `SelectOptions`→SQLite方言SQL→実DB→全七行の独立Expected | `*.tei.md`→受理済みWindow意味→`SelectOptions`、実ProviderのScopeと通常製品Consumer |
| CLI先行セルフビルドのGraph／Rule固定題材 | 二つの同名Node・別IDの多重Edgeと向きを保った生成・Plugin再利用の計画 | 正式Reader→実生成Go→実Plugin Call→次Stage再入の実装・検証 |

### 先に通す一往復と、後から広げる実証を区別する

全体のセルフビルドで最初に実装するのは、既存[製品完成計画](../workstreams/PRODUCT_COMPLETION_PLAN.md)が固定した**Graph／Ruleからの実Go生成**である。Node `n-1`／`n-2`は表示名が同じ、Edge `e-1`／`e-2`は別ID・同方向とし、向き変更・ID重複・レイアウトだけの変更を比較する。これはGraph／Ruleによる実装生成を最短で実証するための題材であり、数理ToolkitのWindowをその前提に追加しない。

数理Toolkitは**次の用途別の実証**として、Graph／Ruleで確認した正式Reader、Source/Meaning Revisionの追跡、生成器の実選択、独立Expectedの検証を再利用する。その際、次の順に既存Ownerへ引き渡す。

| 引渡し順 | 実装担当に確認する具体的な一件 | 未成立の場合に示す診断・証拠 |
| --- | --- | --- |
| 1. Sourceと意味 | `*.tei.md`の七行観測表とWindow定義を、明示的Profile／Role／Operatorに束縛し、行ID・NULL・Source occurrenceを保持する | 対応する正式Reader／Roleがない場合は`unsupported`。説明文から勝手に意味を推定しない（#988/#2620/#2621） |
| 2. 計算条件の検査 | Partition＝系列、Order＝順序と観測ID、Frame＝直前二行と現在行、AVGのNULL処理を、型付き意味として検査する | 同順位の順序が一意でない、欠損とnullの区別が失われる、計算前の入力範囲が閉じない場合は`unverified`または不適合（#2495/#2387） |
| 3. 生成器とTarget | 受理したWindow条件から、既存のSQL方言Generatorへ渡す`SelectOptions`を生成し、SQLiteで実行する | Native SQL文字列をSourceから丸ごと委譲した場合はC2未達。Generator Source・版・Target入力byteを追跡（#1121/#2016/#2595） |
| 4. 二つの変化の比較 | Frame＝直前二行→直前一行の変更ではA3が20→25、A4が30→35。説明文だけの変更では計算結果を維持する | 定義変更がTargetへ届かない、あるいは表示変更だけで意味が変わった場合は失格（#2514/#2600） |
| 5. 実利用への接続 | CLIの正式Entry→選択Provider→実SQLite Read→独立Expected→Consumer受領を同一Attemptに結ぶ | SQL Adapterの単体成功、Mockの結果、同一数値だけでは、正式CLI／Provider／Consumerの合格としない（#1251/#2586） |

生成器の評価では、**受理済み意味、Generator Source、実行Generator、Target成果物、独立Expected、実Builder／Consumerの観測**を互いに置き換えない。生成器は`positive`用Referenceを無理にWindow対応へ拡張せず、既存の生成器候補・選抜・Provenanceの仕組みを再利用可能な範囲で使う。型付きWindow入力の生成が現行の契約では不可能なら、`unsupported`と必要な最小Gapを返す。新しい汎用Generator DSL、独立Test Runner、数理専用Hostを最初の解決策にしない。

**独立Expectedの自己生成を禁止する。** 生成器が出したGoやSQLの結果を、そのまま期待値ファイルへ転記して正しさを主張しない。Fixtureは候補選抜より前に固定し、生成器を変更しても同じ正例・負例で比較する。Goにすべてを委譲した場合は、実装できた機能の分母から除かず「外部委譲」として残す。プラグインの次Stage実利用や、定義が簡潔になったかどうかは、既存セルフビルドOwnerが別に測定する。

### CLI・Studio・リモートで同じ計算契約を使う条件

他の設計で検討しているCLI／Desktop／Serverの構成は、数理Toolkitでも実行場所と受入資格の違いとして現れる。**共通化するのはApplication Operationの意味・入力・結果の契約であり、HTTPやWails、子プロセスそのものではない。** この節は既存[#1158](https://github.com/hat47x/tei-platform/issues/1158)（Application API）、[#951](https://github.com/hat47x/tei-platform/issues/951)（Provider選択）、[#1251](https://github.com/hat47x/tei-platform/issues/1251)（CLI/Studioの実利用）、[#2586](https://github.com/hat47x/tei-platform/issues/2586)（実Read）などの担当へ渡す検証条件であり、別のBackend APIやHostを新設する提案ではない。

| 入口と構成 | 計算を実行する側 | 最初に区別すること |
| --- | --- | --- |
| ローカルCLI（直接利用） | Go単一バイナリのWails非依存Backend | 通信Serverを必須にしない。現在の型・Contract・実Providerに到達したか |
| ローカルCLI（分離が必要な場合） | 明示的に起動・選択したローカルBackend子プロセス | 同一APIの要求・応答、IPC相手・版・プロセス帰属、実Callを確認する |
| Desktop Studio | **現行の実装基線**はNative同一プロセス。ローカルBackend子プロセス／IPCは将来の分離候補 | 現行経路の実Consumerと、将来の子BackendのHandshake・版・権限を別の資格で検収する |
| リモートCLI／Client | 接続先ServerのBackend | Server側のProvider構成・権限・実データ範囲を正本とする。ClientのローカルPluginやCacheを勝手に代用しない |
| MCP／AIハーネス | 明示されたCLIまたはBackend経路 | 引き渡したSubjectと開示許可を再確認し、説明やSkill文書だけから実行を許可しない |

初回の計算実証でローカルCLIをHTTP待受け必須にしない。Desktop側はUIの都合でWailsを使っても、CLI／Backendの実装はWailsに依存しない。現行DesktopのNative同一プロセス経路と、将来の子Backend／IPC分離案は混同しない。後者の採否・起動・互換性・回復は[検討中のPR #4705](https://github.com/hat47x/tei-platform/pull/4705)と既存のBackend Ownerに委ねる。**単純な一回の計算のために専用の科学Serverや常駐Processを先に必須化しない。**

実行要求を渡す前に、最低限、対象のSubject／Source・Meaning Revision、要求するOperator ContractとProfile、対象Target、実行Backendの識別情報、選択したProviderと版・構成、利用主体とRead Scopeを照合する。ClientとBackendの互換性を確かめるHandshakeや構成Digestは**既存のContract／Compositionの表現で実装可能かを先に確認する候補**であり、この計画から新しい通信Schemaや必須ABIを確定しない。

例えばローカルにSQLite対応Pluginがあっても、接続先Serverが同じ能力・入力全件への読取許可を持つとは限らない。Remoteで未対応・権限不足・部分取得となった場合、Clientがローカルへ入力を持ち帰って暗黙に再計算してはならない。数値が一致しても、実行場所・Source・入力範囲・Providerが違えば同一Attemptの証拠ではない。

結果をConsumerへ渡す際は、選択した実Entry／Provider・Version、Run Attempt、対象入力のIdentity・粒度・順序・Snapshotと取得範囲、生成SQL／Artifactの版、実結果・Failure・Consumer受領を、必要な粒度で結び付ける。**呼出し前の不適合拒否と、実呼出し後に結果契約の不一致が判明した場合を区別する。** 後者では副作用の有無が不明なまま無条件で再送・別Providerへ切替しない。読取り専用と確認できたWindow計算も、現在の権限・入力範囲を再確認しなければ再試行できたとは扱わない。

PluginやCLI／Backendの更新は、選択中のContract／構成と、更新後の互換性・配布資格を検査してから**明示的な更新操作**として扱う。バージョン不一致を理由にCLIの自動更新、旧Grantや旧Bindingの復活、バックグラウンドでのProvider入替を行わない。これは既存のUpdater／Composition計画への圧力事例であり、科学Toolkit独自のUpdaterを作る判断ではない。

### 最初の`*.tei.md`候補は、普通のMarkdownとして読める表から始める

前述のC1〜C4の最初の対象は、すでに独立した期待結果とSQLite方言の実行テストがあるCTK-01/03/10を再利用する。Sourceを新しい専用数式言語で囲い直す前に、**GitHubでそのまま読めるMarkdown表**と、計算条件の短い説明で必要な意味を表せるかを調べる。

次は**表現の試案**であり、現行TEIのReaderが解釈できる正式な文法・Role・Operator宣言ではない。見出しや列の日本語は説明用であり、実装での名前・型への束縛は既存Language/RoleのOwnerが決定する。

| 観測ID | 系列 | 順序 | 値 |
| --- | --- | ---: | ---: |
| A1 | A | 1 | 10 |
| A2 | A | 2 | 20 |
| A3 | A | 3 | 30 |
| A4 | A | 4 | 40 |
| B1 | B | 1 | 5 |
| B2 | B | 2 | NULL |
| B3 | B | 2 | 15 |

この表の「NULL」は明示的な欠測値であり、**空欄、列の欠如、未取得**とは異なる。実装時には、記法のProfile、表と対象Roleの対応、観測IDの同一性、値の型・欠測、Source行位置、版を明示する。Roleへの対応が未確定なら表は説明資料として保持し、正式な意味へ自動昇格させない。

| 計算名 | 対象 | 演算 | 系列の分割 | 並び順 | 計算する範囲 |
| --- | --- | --- | --- | --- | --- |
| 直近三行の平均 | 観測値 | AVG | 系列 | 順序・観測ID | 現在行と直前二行（ROWS） |
| 累積ROWS平均 | 観測値 | AVG | 系列 | 順序・観測ID | 先頭から現在行まで（ROWS） |
| 累積RANGE平均 | 観測値 | AVG | 系列 | 順序 | 先頭から現在の順序キーまで（同順位を含むRANGE） |

表の見出しだけでは計算を一意に実装できない。例えばAVGがNULLを除外するか、同順位の順序をどのキーで決めるか、どの範囲が取得済みかは、**契約として確定しなければならない**。数式・Native SQL・説明文・Markdown表は、すべてを同じ見た目へ書き換えるのではなく、意味を変えずに対応付けられる範囲だけを結ぶ。

最初の縦断試験では、この表に相当する固定Sourceを読み、受理された意味からSQLite向けの計算を生成し、既存の`window_reference_test.go`と同じ期待結果へ照合する。Native SQLをSourceへ丸ごと貼り付けてGoから呼ぶだけでは、C2の成果とみなさない。

変更への応答を判別するため、次の二種類を必ず比べる。

1. **意味が変わる変更**：直近三行の`ROWS 2 PRECEDING`を直近二行（`ROWS 1 PRECEDING`）へ変更する。A3は20から25、A4は30から35に変わる。受理された変更が生成SQLまたは生成Goコードに反映され、別途固定した期待結果と一致すること。
2. **意味を変えない変更**：計算に影響しない説明文や表示配置だけを変更する。Sourceの版が変わった事実は残しつつ、計算の意味・出力結果は同じであること。ビルドの省略やArtifact再利用の可否は、既存のWorld／Model／Artifactと依存条件で別に判断する。

いずれも、編集前後のSource、意味Revision、生成結果、実入力、実Call、独立Expectedを混同しない。表の再表示やPythonによる記法試作の成功を、Go本体の正式Reader・通常CLI・MCP・生成アプリの合格へ引き継がない。

### WindowもMarkdownの固定入力と独立Expected候補から始める

[Graph／Ruleの固定入力](../../testdata/tei-md-graph/README.md)に続き、数理側にも[Windowの固定入力5件](../../testdata/tei-md-window/README.md)と[独立Expected候補](../../testdata/tei-md-window/independent-expected.candidate.json)を追加する。どちらも**Markdown表を定義元とし、派生図・派生した表示を意味の正本として上書きしない**方針で統一する。

| 入力候補 | 意味上の差 | 対応する既存CTK |
| --- | --- | --- |
| 基準 | 七行とB2のNULL・B2/B3同順位。三種類のWindow結果を固定 | 01／03／10 |
| Frame変更 | movingを直前三行から直前二行へ。A3=20→25、A4=30→35、B3=10→15 | 14 |
| 表示のみ変更 | 説明段落のみ変更。計算の意味と結果は同じ | 15 |
| 観測ID重複 | A3を異なる値で二回記述。勝手に一行へ統合せず拒否する | 13 |
| 古い派生結果 | Frame変更後も旧movingを表示。定義元へ逆反映せず、不一致を報告 | 17 |

Expected JSONの`adoption=proposal-only`は、既存#1180/#2514による受理を待つ状態であり、新たなScenario正本や製品Schemaではない。GraphとWindowのそれぞれに専用Parserを追加しない。まず両分野の表Cell／Source位置とRoleを正式Readerに引き渡し、意味を保てる範囲を比較する。

既存SQLite方言の回帰はC0に限定される。新しい`window_candidate_oracle_test.go`は候補JSONの基準・Frame変更を読み込み、`SelectOptions`で生成したSQLを実DBで照合するが、**Markdown本文を解釈しない**。候補ファイルの存在や結果一致は、C1の正式ReaderやC2のTEI定義由来生成の合格を意味しない。

### 固定Expectedと実Sourceの組を崩さない

[Windowの固定入力](../../testdata/tei-md-window/README.md)には各`*.tei.md`の**元バイト列のSHA-256**を追加し、`window_candidate_oracle_test.go`で五つのSourceすべてを照合する。これまでは候補JSONに示したMarkdownファイルの存在確認だけだったため、入力中のA3値やFrameが変わっても固定SQLとExpectedの比較だけでは検知できない問題が残っていた。

新しい照合では、定義元の観測値を書き換えた場合も、派生する説明・表示だけを編集した場合も、古い`sourceSHA256`を持つ候補との組を`STALE_SOURCE_CLOSURE`として拒否する。**一致が示すのはSourceバイトの同一性であって、意味の受理や計算の正しさではない**。説明だけの変更でもSourceのRevisionが変わる。意味が変わらないと判断して下流Artifactを再利用できるかは、既存のWorld／Model／Artifact、依存閉包、現在のOwner判断と別に照合する。

[Graphのread-only参照Reader #4722](https://github.com/hat47x/tei-platform/pull/4722)では、限定的なMarkdown表からNode／Edge候補と元byte spanを取り出すGo実装がmainに入った。**GraphのReferenceが読めることと、正式なWorkspace Readerが受理済みであることは別**である。まず既存のSource選択・元byte位置・診断を共有できるようにし、Window用の新しい独立Parserや汎用数式Readerを追加しない。

次のReader／Loweringの縦断では、固定Sourceのバイト同一性に加え、(1) 実際に選択された観測表・計算条件のCell位置、(2) Role／Operatorの受理、(3) Frame・Partition・Order・NULLの型付き意味、(4) 生成器が実消費した入力、(5) SQLite実結果と独立Expectedを順番に観測する。**Sourceのハッシュを更新するだけでExpectedの再受理や再生成を済ませたとはみなさない**。既存[#2595](https://github.com/hat47x/tei-platform/issues/2595)／[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ引き渡し、第二のReceipt／意味正本を増やさない。

### 期待値のSourceだけでなく、検証すべき負例の集合も固定する

Window候補5件はSHA-256で元ファイルと結び付いているが、**候補の一部をJSONから削除しても基準計算のテストだけは成功し得る**。そこで、`window_candidate_oracle_test.go`に5件の候補ファイル名・必須件数・期待状態の閉包検査を追加する。重複IDの拒否候補を消す、`valid`へ変更する、古い派生表示を一致扱いする変更はそれぞれ拒否する。数理計算の数値一致と、検証の対象・負例が残っていることを区別する。

[Graph／RuleのSource Index実連携 #4742](https://github.com/hat47x/tei-platform/pull/4742)に合わせ、Windowの全5入力でも`sourceindex.NewArtifact`／`Index.Validate`／`RangeFromOffsets`を使う実Go回帰を追加する。既存の`sourceSHA256`と同じ元バイトを指すこと、B2の明示NULLを含む既知の文字列の元byte span、説明追記による古いSource Indexの失効を確認する。**これはSource位置と原本の整合検査であり、B2のCellを正式Readerが意味として選択した証拠ではない。**

この閉包は**独立Expected候補のテスト上の固定条件**であり、正式な意味受理や新しいScenario正本ではない。現在の検証で成立するのはSource byteと期待値候補の組、既存SQLite方言が生成するSQL、実DBの結果までである。負例に対して製品Readerが正確なSource位置で診断を返せたことや、Markdown表から意味を生成できたことではない。

また、[Graph／Ruleの生成バイナリ実引数試験 #4733](https://github.com/hat47x/tei-platform/pull/4733)は、同じ生成Go Binaryへ別々のNode IDを渡し、結果の違いと未知・空IDの拒否を検証する**局所的な実行例**である。Windowを次の応用へ広げるときも、入力変化に対する実結果と独立Expectedを確認するが、製品のFunction Entry／Provider／CLIの実Callには自動昇格させない。

[MarkdownのFence境界修正候補 #4725](https://github.com/hat47x/tei-platform/pull/4725)は未統合のDraftであり、GraphとRuleの例示領域を定義に誤認しないための負例を扱う。これは統計表・KaTeX式・Graphviz／Mermaidが共存する文書でも必要な境界である。Readerの正式採用時は、バッククォートとチルダのFence、開始長・終了長、インデントコード、未閉領域、BOM／CRLF、元byte spanを検証し、**表示や例示に現れた数式・計算条件を実行可能な定義へ勝手に変えない**。KaTeXは表示、TEIが意味・演算・検証を担う方針を維持し、専門Parserや第二の数式正本を追加しない。

### 元データとWindow結果を別の独立Expectedで照合する

従来のWindow回帰は七行の平均を照合し、入力行ではB2のNULL有無や系列の非空だけを確認していた。入力が変わったにもかかわらず偶然同じ平均になる場合を見逃さないよう、[WindowのExpected候補](../../testdata/tei-md-window/independent-expected.candidate.json)を`v2`とし、七行の観測ID・系列・順序・入力値・明示NULLを**結果のExpectedとは別に固定**した。実SQLの入力行と三つのWindow計算結果を同一行IDについて照合する。JSONの欠落値、明示NULL、整数、非整数を区別する負例も加える。

同時に、原文の五つの`*.tei.md`に手書きの観測行が一致することを既存`sourceindex.RangeFromOffsets`でbyte位置まで照合する。これは**試験対象の字句的なSource対応**であり、正式ReaderがMarkdownのどの表を実定義として選んだかの検査ではない。Graphの限定Source Index実証と、WindowのC0実DBをつなぐための引渡し材料であり、TEIの正式Role／Operator受理やC1／C2の完成とは区別する。

[Manifest管理RootとPinned SourceのS0予備試験 #4751](https://github.com/hat47x/tei-platform/pull/4751)はmainに統合済みである。実Workspaceの管理Root選択、宣言外draftの隔離、Pinned Rootの元byte、Source Indexの失効をテスト内で検証したが、正式な`Workspace.Load`は依然として`TEI_MD_PARSER_UNBOUND`を返す。Window側で第二のWorkspace Loaderを作らず、#2621/#988の既存Ownerが正式Readerを接続した後に、**同じPinned Sourceから選択した表Cell→型付き観測→計算定義→生成SQL→実Provider→独立Expected**を一つの試行として追う。複数HEADの局所CIを寄せ集めて、製品の一貫生成が完了したとは扱わない。

### 独立した入力候補を実SQLiteへ束縛し、同じ生成SQLで入力変更を確かめる

[Window入力候補v2](../../testdata/tei-md-window/independent-expected.candidate.json)では、七行の観測値と三つのWindow結果がそれぞれ固定された。しかし既存のSQLite回帰は、入力側のCTEに`VALUES`を直接書き込んでおり、**固定した入力候補を実DBへ渡したこと自体**は検証していなかった。

新しい`internal/database/sqlgen/sqlite/window_bound_input_test.go`では、候補JSONの七行を既存の`validateCTKWindowInputRows`で検査し、`obs_id`を主キーとする実SQLite表へプレースホルダーを使って挿入する。B2は数値のゼロではなくSQL NULLとして渡す。既存`SelectOptions`のWindow演算・`OrderBy`を再利用して、今度は**実表を読み込むSQLを生成**し、元の独立Expectedと七行すべてを照合する。直前三行／直前二行の二条件を同じ入力で比べる。

さらに、実表のA3だけを30から300へ更新し、**生成済みSQLを変更せず再実行**する。直前三行のA3平均が20から110へ変わることを確かめ、入力が変わったのに以前の結果を返す経路を検出する。これは入力→実DB→生成SQL→観測結果の限定C0試験であり、受理されたTEIの`*.tei.md`定義から実行したという意味ではない。候補JSONの手入力を受理済み意味に昇格させず、正式Readerや既存Query／Provider契約を迂回しない。

[Graph／Ruleの候補構造指紋 #4758](https://github.com/hat47x/tei-platform/pull/4758)はmainに統合された。限定Referenceの生成バイナリが構造候補の指紋を応答できるようになり、**Raw SourceのSHA-256・候補構造の指紋・実BinaryのSHA-256は別の値と資格**であることを実証した。ただし正式Reader・Owner受理・現在の実行許可はこれだけでは成立しない。Windowに第二の指紋体系を増やさず、今後は正式Readerで選択した表Cell・意味Revision・実生成入力・Artifact・実Consumerの対応を既存Source Index／Build契約で検証する。入力変更後に生成SQLが同じでも、**実DBデータ版と実行結果の証拠は同じではない**。古い計算結果を現在の結果として再利用しない。

また[入れ子Opaqueの拒否修正 #4755](https://github.com/hat47x/tei-platform/pull/4755)はレビュー中である。標準QueryがWindowを意味表現できないままNative SQLの一部を取り落とす経路は引き続き拒否する。今回のテストで扱う既存SQLite方言のWindow直接生成を、標準QueryのWindow対応やNative SQLの実行許可として受理しない。

### NULL、ゼロ、行不在を実データで区別する

計算結果の一致だけでは、入力がすべて揃っていたとは言えない。既存[Window実表バインド試験 #4760](https://github.com/hat47x/tei-platform/pull/4760)へ、**B2の明示NULLを0へ変更し、その後B2行を削除する負例**を追加する。いずれも元の候補JSONや生成済みSQLを変更せず、同じ実SQLite表の内容と計算結果だけを観測する。

B2がNULLのとき、B3の累積RANGE平均は10である。B2を0へ変更すると、同順位を含む平均は`20/3`へ変化する。さらにB2を削除すると、B3の平均は**元と同じ10**へ戻るが、取得できる観測は7行から6行へ減る。したがって、**同じ平均値が得られても、「NULLを含む七行」と「一行欠落した六行」を同じデータ・同じ観測資格として扱わない**。ROWSとRANGEの計算範囲、同順位、明示NULL、行の不在、Source取得完全性を区別する。

この負例は[BRMSの部分観測・否定判定 #4765](https://github.com/hat47x/tei-platform/pull/4765)と[標準データ様式のGraph／Window共通Source入場 #4807](https://github.com/hat47x/tei-platform/pull/4807)の受入条件を補強する。計算の一致、Node／観測行の同定、取得閉包、元Source・Meaning・実Dataset版、Providerの現在資格を別の証拠として記録する。実SQLiteのテストでB2を削除できたことは、製品のReaderや正式Queryで欠落を検出できたことではない。独立Expected候補は`proposal-only`のままであり、数理専用Reader／Runtime／新しい完全性Gateは設けない。

### Windowの固定原文を、既存Workspaceが選択するSourceとして扱うS0-P

[Graph／RuleのManifest/Pinned Root S0予備試験 #4751](https://github.com/hat47x/tei-platform/pull/4751)に倣い、`internal/workspace/tei_md_window_pinned_source_test.go`を追加する。基準とFrame変更の二つの`*.tei.md`候補を、実一時WorkspaceのManifestが宣言する`semantic` Rootに置く。同じ拡張子の`drafts`は宣言外に置き、既存の`scanManagedFiles`が選択済みSourceだけを管理対象として列挙することを確かめる。

**選択したWorkspaceのPinned Rootから読み込んだ実バイト列**を、候補JSON v2の`sourceSHA256`と既存`sourceindex.NewArtifact`で照合する。B2の明示NULL行と、基準／変更後の`moving` Frame行について、`RangeFromOffsets`が元バイト範囲を正しく返すことを確認する。A3の元データを書き換えると旧Indexは失効し、変更の前後で`Workspace.Load`は引き続き`TEI_MD_PARSER_UNBOUND`を返す。**これらはテスト専用S0-Pの選択・原文取得・鮮度検査であり、製品Readerの意味受理を解除する変更ではない。**

この接続が重要なのは、前段の[Window実表バインド試験 #4760](https://github.com/hat47x/tei-platform/pull/4760)が、現時点では固定JSON候補をSQLiteへ直接渡しているためである。S0-Pで元文書が選べることと、実表へ期待どおりの値を渡せることは**別々の成功**であり、まだ同一Attemptとして接続していない。次のS0-Aは#2621/#988の正式Frontendが**同じPinned Source**から選択した観測表とWindow条件を型付き候補にし、例示・派生表示・未選択のRootを実定義へ昇格させず、Owner受理へ引き渡すところを最小実装とする。Window専用Readerや第二Workspace Loaderを追加しない。

[BRMS決定分析 #4765](https://github.com/hat47x/tei-platform/pull/4765)で明確になった部分観測の境界も同様に適用する。**期待値候補に七行あることは、製品のSource取得が完全だった証拠ではない**。未読Sourceや未解決Cellが残る間は、観測された行の整合を言えても、他に行がないこと・全件の唯一性・結果の現在性を保証しない。Source閉包、入力Datasetの版、生成SQL/Artifact、実行観測、Owner受理を既存のEvidenceとRevisionで区別し、同じSource指紋から結果再利用の資格を自動導出しない。

### 管理Sourceに負例が含まれても、原文の来歴を失わない

WindowのS0-Pは当初、基準と計算範囲変更の二つの正例に限っていた。これを**五件の固定候補すべて**へ拡張し、表示だけの変更、観測IDの重複、計算定義と古い派生表示の不一致も、既存WorkspaceのManifest管理Rootから元バイト列として特定・再読取できることを確認する。選択されない`drafts`には**選択済み原文と異なるバイト列**を置き、取り違えを検出できるようにする。管理対象に含めないだけでなく、選択済み原文のSHA-256とも混同しない。五つの`sourceSHA256`、B2のNULL行、各Frame、負例固有のA3重複行／旧表示行をSource Indexのbyte位置に照合する。原文変更で旧Indexを失効させることも共通に検査する。

ここでの「読める」は、**Managed Sourceの発見と原文の取得**に限る。意図的に不正な候補でも、問題を報告するためのSource位置は失ってはならない。一方、製品`Workspace.Load`は五件とも`TEI_MD_PARSER_UNBOUND`として拒否する。重複IDを本番Readerが診断したこと、古い表示との差分を意味的に判定したこと、Rule／WindowがOwnerに受理されたことにはしない。負例を管理対象から外して検査を成功させることも、CandidateをValidへ変更して判定をすり抜けることも認めない。

[自己記述の有限Bootstrap #4779](https://github.com/hat47x/tei-platform/pull/4779)と[プロセス実行モデル #4777](https://github.com/hat47x/tei-platform/pull/4777)がmainに統合した、Source→Meaning→生成→実Entry/Effect→Observationの資格分離をここでも使う。Windowの固定JSONやSQLiteへの入力バインドは、将来の正式Readerの**照合用候補**であって、正式Readerの代理ではない。最初の製品S0-AはGraph／Ruleで選択Frontendと原文Role／Cellを確立し、その後Windowの負例診断・Frame意味・Providerを接続する。第二Reader、第二Scenario正本、汎用Hard Gateは追加しない。

### 正式Readerが未接続である現状から、最小の実読取りへ進む

2026-11-14時点の`internal/workspace/loader.go`は、管理Sourceを走査したあと、`rejectUnboundTEIMarkdownSources`で管理対象の`*.tei.md`を**`TEI_MD_PARSER_UNBOUND`として明示拒否**する。現在の`loadSemantics`が呼ぶ`syntax.NewParser(...).ParseSemanticFile()`は従来形式のParserであり、Markdownの表・フェンス・本文のRoleを実際に解釈した証拠ではない。`ManagedFile`の列挙、`ReadByLoader`の真偽、Parserでの解釈、意味の受理、Buildでの実消費はそれぞれ別の事実である。

この拒否は不備を隠さないための安全策である。Guardを削除して、管理対象に入っただけの`*.tei.md`を「読めた」とする対応は採用しない。実装順は既存の[Markdown移行計画](TEI_MD_UNIFIED_AUTHORING_MIGRATION_2026-11.md)のMR-0〜3、および検討中の[Reader最小実装PR #4704](https://github.com/hat47x/tei-platform/pull/4704)へ合わせる。#4704は**レビュー中の設計であり、Readerの実装完了ではない**。

| 検証する段階 | 最初に通す内容 | 数理Windowに適用する際の限界 |
| --- | --- | --- |
| MR-0：現行の明示拒否 | Workspaceに管理された`*.tei.md`で、Readerが未束縛なら`TEI_MD_PARSER_UNBOUND`。旧`*.tei`と普通の`README.md`は従来どおり扱う | Window表もこの時点ではMeaningとして読めない。C1は未達 |
| MR-1：選択した宣言領域 | Markdown容器の元byte列から、選択した宣言領域を抽出する。引用・説明・例示の表は意味に昇格しない | 最初は従来文法のコード領域を候補にできるが、**通常のMarkdown表を読めるわけではない** |
| MR-2：既存Parserと元位置 | 抽出した実byte列を既存Parserへ渡し、Source occurrenceと診断を元Markdownのbyte spanに戻す | CRLF、BOM、日本語、複数Fence、同名の別領域で位置を推測しない。式やWindow Roleは別に資格化 |
| MR-3：正式Loader／実消費 | 明示選択した領域の実読込・Source Index・Build入力を照合する | 構文が読めても、WindowのPartition／Order／Frame／NULLを受理してSQLを生成できたとは限らない |
| 数理用途への拡張 | Markdown表の識別子・値・欠測、Windowの演算・範囲を既存の型・Role・Operatorへ束縛する | この範囲はMR-3の当然の結果ではない。Source→意味→Target生成→実Providerの各資格を別に検収 |

最後の段階を新しい汎用Authoring Gateや別のParserにしない。最初は**一つの宣言領域の元byte→既存Parser→元Source位置**を通し、Markdown表全体の意味解釈は、その読み取り能力を前提に対象を明示選択する。単純なFence抽出でTEI内部へ貼った旧DSLと、普通の表から型付きWindow意味を作れたことを混同しない。

CTK-13とCTK-17の反例は、既存Reader計画のMR-X1（未束縛拒否）、MR-X3（選択領域と説明の区別）、MR-X4（元byte span）、MR-X5（旧新同ID競合）、MR-X8（Required Source未取得）へ対応付ける。新たなExpectedの正本を作らず、`internal/workspace/tei_md_source_guard_test.go`の既存負例を第一の回帰基線に使う。数理Window側の七行Expectedは、Readerが本当に解釈したSubjectと同じSource Revisionへ結び付いた場合だけ後段に渡す。

### 記法の試作から製品実装へ渡す範囲

別途検証されている「標準データ構造＋Role＋Operator」の書き方では、字下げした定義、Markdownの表、関係を表す矢印、説明の本文を同じ意味に対応付ける構想がある。しかし、試作に使われた記法は**現行製品の採用済み文法ではない**。実装するReaderをそのままPython試作から移植したり、数理用の独立Parserを追加したりしない。

最初に判定するのは、既存Languageと標準構造が、表・式・対象ID・原文位置の対応をどこまで扱えるかである。正式Readerが未完成ならC1を未実証としたまま、必要な最小のGapを[#988](https://github.com/hat47x/tei-platform/issues/988)、[#2619](https://github.com/hat47x/tei-platform/issues/2619)、[#2620](https://github.com/hat47x/tei-platform/issues/2620)、[#2621](https://github.com/hat47x/tei-platform/issues/2621)へ渡す。意味受理済み入力を仮定した限定生成試験はC2候補にできるが、**C1からつながる製品一往復**としては別途検収が必要になる。

また、完成後のToolkitでは人間とAIの双方がOperatorやProviderの説明と依存する上位契約をたどれる必要がある。まず既存のPlugin文書・Skill入口・参照解決を使い、式を見ただけで実行資格が付いたり、AIが未知の関数や単位を自動承認したりしない。説明の読取り、Provider選択、生成物への包含、実呼出しはそれぞれ観測する。

この表は、既存Ownerへの**受入候補の引渡し**であり、各Issueの優先順位や完了条件を直接変更するものではない。新たな横断Gate、第二の設計正本、共通計算Runtime、中央Evidence Storeを作らない。現行の実装・CI・Consumer受領や専門家による意味の採否は、各担当の記録によって別途確認する。

**この追補の状態**：設計と実証条件を具体化した段階。Windowについては既存SQLite方言の限定的な生成・実行テストを追加し、対象コミットのCIで確認した。TEI定義からの計算生成、Solver・実験計画法・専門ツールキットの実装、生成アプリケーションでの利用、利用者による製品評価は未実施である。

## 19. RDB・NoSQL・ログから計算するときに保持する意味

データベースの種類を広げることと、同じ計算がどの情報源でも成立することは別の課題である。TEIのQueryとOperatorが保持すべき情報を明確にし、各Providerが表現・実行できる範囲を検証する。既存の[Data Source Workbench設計](DATA_SOURCE_WORKBENCH_STANDARD_SCOPE_2026-11.md)、[SQL方言の実装上の制限](SQL_DIALECT_LIMITATIONS_2026-11.md)、[#2387](https://github.com/hat47x/tei-platform/issues/2387)/[#2586](https://github.com/hat47x/tei-platform/issues/2586)を担当の正本とし、本稿では数理・統計用途から必要な条件を引き渡す。

| 情報源と利用形態 | 最初に確かめること | 計算結果へ持ち込んではいけない推測 |
| --- | --- | --- |
| RDB／SQL | Relationと業務上の粒度、複合キー、結合条件、明示的な行順序、NULL、取得範囲 | SQLが実行されたので、意図した全件と業務上の一意な実体が得られたという判断 |
| Document／NoSQL | 文書のidentity、可変な構造、fieldのmissing／null、配列の多重度、検索・ソート能力 | 観測した文書のサンプルからCollection全体のSchemaが確定したという判断 |
| Graph／階層 | ノード・辺のidentity、向き、多重辺、探索範囲、訪問条件 | 同じlabelのノードを同一実体とする判断や、部分的な探索を完全な関係とする判断 |
| 時系列／ログ／Stream | イベント発生時刻、受領時刻、順序キー、遅着、重複、Window境界、Watermark／観測範囲 | 到着順が発生順と一致し、現在見える範囲が確定済みの全期間であるという判断 |
| 外部API／ファイル | ページング、Token、取得上限、権限・公開範囲、Source版、途中失敗 | HTTP成功やファイル読込み完了だけで取得対象全体の完全性を保証する判断 |

共通の計算計画では、少なくとも**対象のidentity、計算単位（grain）、順序、範囲、NULL／missing／未取得、評価時点、結果の完全性、SourceとProviderの版**を、必要な用途ごとに説明できなければならない。これらは既存のQuery、Data Context、Facet、Provider、EvidenceへのFit/Gap確認項目であり、新しいCore Schemaの必須列を宣言するものではない。

例えば、明細2件の金額がそれぞれ100で、別の関係にある配送行3件と単純に結合すると、明細を6行として集計するおそれがある。業務上の明細金額は200でも、JOIN後に何も考えず合計すれば600となる。同額明細が2件あるため、`SUM(DISTINCT amount)`でも100となり、正しい解決策ではない。**何の単位を数えているか**をモデル・Query・報告書の間で保持する必要がある。

Documentの配列も同様である。文書の件数と、配列要素を展開した後の行数は同じではない。配列要素のidentityを失ったまま表へ変換したり、missingをnullへ統一したりした場合には、変換の情報損失を明示する。表示上の行番号やGraphの位置だけで元のDocumentへの更新先を確定してはならない。

## 20. 計算Providerの能力と結果の同等性を分けて検証する

既存のSQL方言実装では、`SelectOptions`が名前付き`WINDOW`句を運べること、SQLiteの限定的な実行試験があることは確認されている。しかし、SQLのWindow frameや全集計関数、任意の方言への意味保存まで実証されたわけではない。**構文を出力できること、実行に成功すること、結果が独立した期待値に一致すること、利用先がその結果を受け取ったこと**を別々に確認する。

最初の検証では、同じ固定した四つの観測値をRDBとDocumentへ用意する。値は10、20、30、40、各観測には一意なIDと順序キーを付ける。現在行と直前二行の平均が10、15、20、30になることを、実装に先立つ期待値として保持する。SQLはDB側でWindow計算できる範囲を、Document側はProviderが順序付き取得や集計を保証できる範囲を確認する。**両方を無条件に同じ方法へ変換することは求めない。**

| 状況 | 期待する判定 |
| --- | --- |
| 対象Providerが必要なWindow計算と順序・範囲を保証 | その能力を明示して実行し、実入力と結果を独立Expectedへ照合する |
| 計算能力はないが、権限・取得上限・費用・対象範囲が明示され、有限の全入力を取得できる | 別の計算経路は明示的なPlanとして提示可能。自動Fallbackはしない |
| 先頭・末尾の切取りやRLS、APIページング等で対象全体が観測できない | 部分的な観測として表示し、全件に対する結果を確定値としない |
| missing／null／NaN、Decimal精度、時間帯、同時刻の順序がProvider間で異なる | 非同等、要変換、比較不能のいずれかを理由付きで示す |
| 全件取得・ローカル計算が秘密情報の開示や予算を超える | 計算を拒否または再計画する。黙った転送や実行は行わない |

### 最小試験パケット：七つの観測値から始める

最初の試験には、順序が一意なA系列の四行と、同順位・NULLを含むB系列の三行を用いる。数値は小さく固定し、丸め誤差の検討は次の段階に分ける。以下は**SQLite向けの参照SQL**であり、TEIのQuery生成器が現時点でこのSQLを生成できるという主張ではない。

```sql
WITH obs(grp, seq, obs_id, value) AS (
  VALUES
    ('A',1,'A1',10), ('A',2,'A2',20),
    ('A',3,'A3',30), ('A',4,'A4',40),
    ('B',1,'B1',5),  ('B',2,'B2',NULL),
    ('B',2,'B3',15)
)
SELECT grp, obs_id, seq, value,
  AVG(value) OVER (
    PARTITION BY grp ORDER BY seq, obs_id
    ROWS BETWEEN 2 PRECEDING AND CURRENT ROW
  ) AS avg3,
  AVG(value) OVER (
    PARTITION BY grp ORDER BY seq, obs_id
    ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
  ) AS cumulative_rows,
  AVG(value) OVER (
    PARTITION BY grp ORDER BY seq
    RANGE BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
  ) AS cumulative_range
FROM obs
ORDER BY grp, seq, obs_id;
```

| 系列・行 | avg3 | 累積ROWS | 累積RANGE | 何を確かめるか |
| --- | ---: | ---: | ---: | --- |
| A1 | 10 | 10 | 10 | 先頭行 |
| A2 | 15 | 15 | 15 | 直前一行 |
| A3 | 20 | 20 | 20 | 三行に達した時点 |
| A4 | 30 | 25 | 25 | 直前三行と累積範囲は別 |
| B1 | 5 | 5 | 5 | 系列の分割 |
| B2（NULL） | 5 | 5 | 10 | NULLの除外と、RANGEが同順位B3を含むこと |
| B3 | 10 | 10 | 10 | 同順位でもobs_idによってROWSの順序を確定 |

上のSQLは**SQLite 3.46.1で単独実行して値を照合した参考例**である。これはSQLの参照結果に関する限定的な確認であり、TEIのSource読込、SQL生成、通常CLI、実Provider選択、Studio表示、生成アプリケーションの受入試験ではない。

比較すべき追加の負例は、A1を計算入力から削除したときA3のavg3が20ではなく25になること、B2とB3で順序キー`obs_id`を落とすと`ROWS`の結果を一意に決められないこと、Documentの値が未記載（missing）である状態をSQLのNULLに黙って変換しないこと、の三つとする。結果表示のページングだけを変更した場合は、計算前の入力を変更していない限り同じWindow結果でなければならない。

実行に移すときは、独立した期待値、固定FixtureのRevision、実Provider/DBとSQL、読み取った範囲・権限・順序、実際の出力、Consumerの受領を別々に記録する。DB接続、閲覧、テスト結果の表示を一つの「PASS」にまとめない。これらは既存のScenario/Expectedに引き渡す入力であり、第二のTest Runnerを作るものではない。

### 既存SQL生成器を通す最小回帰テスト

上記の参照SQLだけでなく、既存のSQLite方言生成器 `internal/database/sqlgen/sqlite` の `SelectOptions` を使ったGo回帰テスト `internal/database/sqlgen/sqlite/window_reference_test.go` を追加した。固定CTEと名前付きWindow定義を使い、生成されたSQLを実SQLiteへ渡す。**SQL Generatorの出力からDB実行結果までを確認する試験**であり、TEI DSL/Queryの意味モデル全体がWindowに対応した証拠ではない。

最初の試験では、A1〜A4・B1〜B3の全七行を独立した表の期待値と照合する。次の試験では、外側の表示件数を三行に制限してもA3の移動平均が20のままであることと、Window計算前の入力からA1を除外するとA3が25になることを対比する。これにより、表示範囲と必要な計算入力の違いを、実際のSQL生成器に対して検証する。

**資格**：2026-11-14にGo回帰テストを追加した。コミット `d16168c643ad117d49a435a348c43b1a941a62c0` について、[SQL Dialect Plugin CI](https://github.com/hat47x/tei-platform/actions/runs/43587503926)の `sqlgen-test` が成功し、[Repository Health](https://github.com/hat47x/tei-platform/actions/runs/43587503897)も完了・成功した。これは**当該コミットのSQLite方言の生成・実DB試験**の資格であり、現在の全DB・全TargetやTEI自身のDSL/Queryの意味保存を証明するものではない。Providerの実選択、通常の製品`tei` CLI、各種DBでの同等性、Studio/非Studioの実Consumer受領は今回のテストに含まない。将来の正式なQuery→Providerへの接続は既存[#2387](https://github.com/hat47x/tei-platform/issues/2387)/[#2586](https://github.com/hat47x/tei-platform/issues/2586)の縦断検証で判断する。

### 計算条件を変えた場合の回帰検査

CTK-14の回帰として、既存SQLite方言の`SelectOptions`内でWindowの`ROWS BETWEEN 2 PRECEDING`を`ROWS BETWEEN 1 PRECEDING`に置き換え、生成SQLを実SQLiteで実行する`window_frame_change_test.go`を既に追加した。全七行を照合し、A3は20→25、A4は30→35、B3は10→15に変化する一方、変更していない二種類の累積Windowは元の結果を保つことを期待する。

これは**SQL方言生成器におけるC0の意味差分テスト**である。正式な`*.tei.md`を読み込んでいないため、C1のReader成功やC2のTEI由来Go生成を示すものではない。既存のFrame変更と候補JSONを使ったSQL方言テストは、それぞれの対象コミットのSQL Dialect Plugin CIで成功している。Source byteのSHA-256照合を加えた今回の試験は、変更後の対象コミットで別に確認する。

### Window未対応の標準Query変換では、SQLを失わず明示拒否する

[Graph／Ruleの局所Go生成実証 #4729](https://github.com/hat47x/tei-platform/pull/4729)は、選択したMarkdown規則表から`if`の実条件を生成し、別のGo Processで独立Expectedへ照合する段階までmainへ入った。これは**実際に定義が生成コードの挙動を変えた**限定的なReferenceであり、正式WorkspaceのMeaning・Target Generator・Plugin実Call・Stage1→Stage2の受理ではない。Windowもこの実証の条件（Source同一性／明示規則／実行生成物／独立Expected）を再利用するが、Graph専用の意味やReaderを数理表へ流用したことにはしない。

他方、`internal/query/standard/model.go`の`StandardQuery`には、Windowの`PARTITION`・`ORDER`・`ROWS`／`RANGE`を保持する正式Nodeがない。既存SQLite方言の`SelectOptions.Window`は文字列でSQLを生成できても、**Native SQL→StandardQuery→Target SQLの意味的な往復**を保証しない。特に、`WINDOW`などの未解釈トークンをParserが残したまま成功扱いしたり、`Opaque`をGeneratorが読み飛ばして別の`SELECT`を出したりしてはならない。

今回の最小実装は、SQL全文を構造化できない場合は**元SQLを`Opaque`に保存し、診断を返す**という既存の契約を確実にする。具体的には、`ParseSQLToStandard`が単一の末尾セミコロンを除き、消費していないSQLトークンを検出して失敗とする。`StandardToSQL`は`Opaque`を別の不完全SQLとして再生成せず、`OPAQUE_QUERY_UNSUPPORTED`で拒否する。CTE内に`Opaque`がある場合も、空のCTE本文を含むSQLを返さない。 さらに、`FROM`のSubquery、`IN`／`EXISTS`、Scalar Subquery、`CASE`や関数式の入れ子に未対応SQLが含まれる場合も、外側のGeneratorが子の診断を捨てて部分SQLを返さないようにする。限定Go修正は[#4752](https://github.com/hat47x/tei-platform/pull/4752)で実装・回帰を追加したが、**同PRのexact HEADのCIが成立するまでは採用済みとはみなさない**。

この修正の回帰は、名前付きWindow、`OVER`を含む式、未対応のロック句、二番目のSQL文、単一SELECT末尾のセミコロン、CTEの中にある未対応Queryを固定する。さらに、**実際のSQLite `Dialect.Select`が生成した名前付きWindow SQL**を`ParseSQLToStandard`へ入力し、元SQL全体を`Opaque`に保持して`StandardToSQL`が拒否することを確認する。**拒否はWindow対応そのものではない**。元SQLを保持することとNativeで実行する許可は別であり、Owner／Provider／Scopeの確認なしに`Opaque.SQL`をそのまま実行しない。正式なWindow意味NodeやQuery Loweringを導入するかは既存[#2387](https://github.com/hat47x/tei-platform/issues/2387)／[#2586](https://github.com/hat47x/tei-platform/issues/2586)に委ね、無理に`StandardQuery`の型を先行拡張しない。

### Query変換の適合を説明するための判定語彙

SQLとTEI Query、NoSQLのNative Pipeline等を相互に扱うときは、次の区別をレビュー票に残す。この分類は**設計上の記録語彙の候補**であって、新しいCore enumや正式なSQL AST/IRの採用を宣言するものではない。

| 判定 | 意味 |
| --- | --- |
| Equivalent | 対象、粒度、順序、NULL、Window範囲、取得条件が保たれることを検証済み |
| Conditional | 明記した入力型、Provider能力、範囲・版・権限等の条件下だけで意味を保てる |
| Native | 専門記法を原形のまま保持する。汎用Queryへの変換や逆変換は保証しない |
| Unsupported | 必要な意味や実行保証を現在の経路で表現・実行できないため拒否する |
| Unverified | 対応の可能性はあるが、必要な実装や検証の証拠がない |

`Equivalent`は構文の形だけで判定しない。`Conditional`は条件が満たされなければ`Unsupported`または`Unverified`に戻す。`Native`を選んでも、元のSQL・Pipelineを実行してよいかは対象Provider、入力、Hostの許可・開示条件に従う。

時系列のWindowは、取得した表示範囲だけで計算すると境界近くの値が変わることがある。例えば第3行の平均は、全系列では10・20・30の平均20だが、第2行以降しか取得できなければ20・30の平均25になる。**表示する行の範囲と、計算に必要な入力の範囲は異なる**。入力の必要範囲を満たせない場合は、欠けたデータを埋めたことにせず、未確定とする。

異なる情報源を結合する場合には、スナップショットの時点、データの鮮度、読み取り権限が一致するかを確認する。共通時点を保証できない複数Providerを、ひとつの整合した分散トランザクションの結果として扱わない。結果が偶然一致しても、両Providerの実行保証が同じとは限らない。

Providerの選択は「SQL対応」「NoSQL対応」という種類だけでは足りない。**対象Instance、実際に読むデータ、環境、利用主体とそのScope、要求するOperation**の組合せに対し、必要な能力が利用できるかを確認する。現在の権限や開示条件、入力の取得範囲が確定できない場合は、分析結果の完全性を高く見積もらない。

## 21. 工程計画・イベント・科学計算の時間を区別する

WBS・PERT・CPMで扱う予定は、作業の開始・終了を計画するための情報であり、実行Hostがその時刻に処理を起動した証拠ではない。実験計画法の試行順序も、実験室での実際の実施時刻とは異なる。ログやStreamの到着時刻、計算対象の発生時刻、Studioが結果を受け取った時刻も区別する。

したがって、同じ時間軸を画面へ表示しても、**計画時刻・対象の有効時刻・観測時刻・実行Attempt・通知／受領**を必要に応じて分ける。関係をGraphとして表示することはできても、どの規則で時間が進み、遅延や重複を扱うかはModel of ComputationとProvider/Hostの契約に属する。既存の[実行モデル設計](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)と[#4198](https://github.com/hat47x/tei-platform/issues/4198)/[#4495](https://github.com/hat47x/tei-platform/issues/4495)に従い、新しい汎用SchedulerやEvent LoopをCoreに追加しない。

例として、工程計画に表示した「9時開始」を起点に実ジョブが起動した場合でも、起動要求、実際の開始、処理完了、結果の保存、通知の受領は別の出来事である。計算が失敗したり、通知だけ再送されたりすることがある。表示上の予定をそのまま実行・確定の証拠にしない。

科学計算では、モデルの時間刻みと実計算にかかった時間も区別する。物理シミュレーションの時刻`t=10s`は壁時計で10秒後を意味しない。刻みの誤差、単位、状態遷移条件、Providerの収束結果を保持し、時系列表示が正しくても計算の妥当性まで確認済みとはしない。

## 22. 最小のFit/Gapと検証票を既存担当へ渡す

ここまでの方針を、実際の設計・実装判断に使える最小事例へ落とし込む。以下は既存TA-01〜09および[#1180](https://github.com/hat47x/tei-platform/issues/1180)/[#2514](https://github.com/hat47x/tei-platform/issues/2514)へ渡す**追加の反例候補**であり、新たなテスト体系や合否の正本ではない。

| 例 | 独立Expected・拒否条件 | 既存担当 |
| --- | --- | --- |
| CTK-01 | 同じ四観測をRDB／Documentで扱う。完全に観測した入力のWindow平均のみ10、15、20、30と判断する | #2387／#2586／#3270 |
| CTK-02 | 時刻同順位、欠損、null、NaN、数値精度の違いを黙って同一視しない | #2495／#2514 |
| CTK-03 | 画面表示の先頭行が失われたことでWindow境界が変わる場合、完全集計として表示しない | #2506／#2586 |
| CTK-04 | 明細2件×配送3件のJOINで、金額200を600や100へ誤変換しない | #2387／#1126 |
| CTK-05 | Document配列を展開しても文書・要素のidentityを追跡。missingをnullへ無断変換しない | #2495／#2497／#3270 |
| CTK-06 | ProviderにWindow機能がなく全件取得も許可されない場合、黙ったローカル代替計算を行わない | #951／#2622／#3270 |
| CTK-07 | 工程の予定時刻があっても、実処理の起動／保存／通知が未観測なら実行済みと表示しない | #4198／#4495 |
| CTK-08 | 二つのProviderで数値が一致しても、Snapshot時点・実入力・Scope・許可が異なるなら同一条件の再現と扱わない | #2582／#2600／#2514 |
| CTK-09 | 分析・Window・科学計算の読取り操作が、DB未初期化を理由に暗黙のDDLやMigrationを実行しない | #4234／#4657／#3270 |
| CTK-10 | B2のNULL、同順位のB3を含む参照SQLで、ROWS 2 PRECEDING／累積ROWS／累積RANGEの値を取り違えない | #2387／#2514 |
| CTK-11 | SQL／Query／Nativeの往復でWindowなど未対応の意味を落とさない。消費していないSQLは元文字列をOpaqueに保持して診断し、Opaqueを含むCTE・FROM/式内サブクエリから誤ったSQLを再生成しない。単一末尾セミコロンを誤拒否しない | #2387／#951／#2497／#2514 |
| CTK-12 | SUI上のカード・島・配置をWBSの先行関係へ自動昇格させず、独立した作業IDとDAGを保持する | #2495／#2497／#3791 |
| CTK-13 | 普通のMarkdown表の行ID・列・空欄／NULL／未取得を、Sourceの位置と版を保持して対応付ける。対応するRoleが未受理なら意味化を拒否する | #988／#2619／#2620／#2621 |
| CTK-14 | ROWS範囲を直前三行から直前二行へ受理済みで変更すると、生成物が変わりA3=25、A4=35となる。Native SQL文字列の単なる委譲では合格にしない | #1121／#2387／#2514 |
| CTK-15 | 表示配置・説明だけの変更では計算の意味と結果を変えない。Build・Evidenceの再利用資格は別途評価する | #2497／#2600／#2514 |
| CTK-16 | 数値型・単位・定義域を維持し、二進浮動小数点とDecimal、異次元加算、絶対温度と温度差を無断で同一視しない | #2495／#988／#2514 |
| CTK-17 | 記法のPython試作やMock成功を正式Language/CLI/Provider受理へ昇格させない。欠けたReader・Role・Operatorの契約を明示する | #988／#951／#1121／#2514 |
| CTK-18 | TEIが生成したPluginを次世代のBuildで実際に使用し、Go委譲のみの箇所・生成できる箇所・独立Expectedの変化を別々に記録する | #1121／#2600／#2831／#2514 |
| CTK-19 | 同じ受理済みWindow計算をローカルCLI直接経路と必要時のBackend子プロセス経路で照合。ローカルCLIにHTTPやWailsを必須化せず、実Entryを確認する | #1158／#1251／#2514 |
| CTK-20 | RemoteでServer側に必要なProvider／Read Scopeがなければ不適合とし、ClientのローカルPluginやCacheへ無断Fallbackしない | #951／#2586／#2514 |
| CTK-21 | CLI／Backend／Plugin版や構成の不一致、A→B→Aの変更によって、古いProvider Binding・Grant・Receiptを自動復活させない | #951／#2600／#2514 |
| CTK-22 | 実Call前の不適合拒否と実Call後の結果契約違反を分け、後者を無条件の再試行・Provider変更で隠さない | #4495／#1129／#2514 |
| CTK-23 | HarnessやSkillから取得した説明が正しくても、選択Subject／Source Revision／公開可能範囲／実Providerの現在性なしに実行しない | #951／#2516／#2514 |

分析や科学計算を目的とする読取り操作から、DBの作成・Schema変更・Migration適用を暗黙に起動しない。未初期化のDBを必要とする場合は、既存のDB設計・Migrationの計画、明示的な実行許可、実DB再観測へ別の操作として引き渡す。Solverが提示した業務案も、承認された業務操作や外部Effectとは別に扱う。この境界は、既存[#4234](https://github.com/hat47x/tei-platform/issues/4234)/[#4657](https://github.com/hat47x/tei-platform/issues/4657)の実装・受入に従う。

実装順は、既存のStudio Desktopセルフビルドを最優先としたうえで、まず**既存SQL方言で表せる限定Window計算**のSource・SQL・実結果・独立Expectedを照合し、次に**固定Documentの読取りと表への投影**を試す。その後、RDBとDocumentで意味上同じ計算が可能な範囲、計算できないときの理由、実Consumerでの表示を確認する。Document側に存在しない集計能力を、無条件のローカル全件取得で補わない。

Solver・実験計画法は、同じ計算契約・観測・受理の分離を使う後続事例とする。Rや科学計算の外部Providerについても、型、精度、実行方法、ライセンスと成果物の配布条件を、対応Targetごとに確かめる。StudioのDB Workbenchや図表示の完成を計算の第一歩の前提にはせず、Headlessの限定実証から必要なUIとTargetへ広げる。

**現在の状態**：本節は既存のRDB・NoSQL・Query・実行モデル設計を、数学・統計ツールキットの条件として読み替えた計画である。SQLite方言のCTE／名前付きWindowを実行する限定的なGo回帰テストを追加し、上記HEADのCI成功を確認した。ただし全体機能の受理とセルフビルド適合は別に確認する。RDBとDocumentの計算同等性、外部データソースの完全性、専門Provider、実Consumerの受領を新たに検証したものではない。

## 23. 外部資料（仕様調査の入口）

- [Wolfram Language：Equation Solving](https://reference.wolfram.com/language/guide/EquationSolving)
- [R CRAN Task View：Experimental Design](https://cran.r-project.org/web/views/ExperimentalDesign.html)
- [OR-Tools：Scheduling（CP-SAT）](https://github.com/google/or-tools/blob/stable/ortools/sat/docs/scheduling.md)
- [PostgreSQL：Window Functions](https://www.postgresql.org/docs/current/tutorial-window.html)
- [Modelica Language Specification](https://specification.modelica.org/)
- [FMI Standard](https://fmi-standard.org/)
- [SBML](https://sbml.org/) / [SBGN](https://sbgn.github.io/)

外部資料は参考資料であり、TEIの意味仕様や対応済み機能の証明ではない。各実装で必要なアルゴリズム・規格・版・ライセンスは、採用時に再照合する。

## 24. 確認できたことと未実証のこと

2026年11月15日時点で、数理ツールキットは**原文を追跡する試験専用S0-P**と、**固定入力・生成SQL・実DB・独立Expectedを照合するC0**までを、それぞれ段階的に実証した。両者はまだ正式な`*.tei.md` Readerから連続して実行された一つの製品経路ではない。現行`Workspace.Load`は、選択されたMarkdownでもReaderが未束縛なら`TEI_MD_PARSER_UNBOUND`として拒否する。

実証の到達点は次のように区別する。

| 対象 | main統合済みの実証 | まだ主張できないこと |
| --- | --- | --- |
| Source選択・原本 | [#4776](https://github.com/hat47x/tei-platform/pull/4776)、[#4792](https://github.com/hat47x/tei-platform/pull/4792)：Manifest管理Root、Pinned原文、五つの候補のSHA-256・元byte位置・旧Index失効、管理外draftの隔離 | Markdown表の正式Role/Cell抽出、重複ID・派生表示不一致の意味診断、Owner受理 |
| 入力と固定Expected | [#4754](https://github.com/hat47x/tei-platform/pull/4754)：七つの観測ID、系列、順序、整数、B2の明示NULLと三種のWindow結果を別々に照合 | 固定JSONが正式Readerの選択した意味であること、外部Sourceの全件取得・一意性 |
| 実SQLと入力変更 | [#4760](https://github.com/hat47x/tei-platform/pull/4760)、[#4822](https://github.com/hat47x/tei-platform/pull/4822)：七行の実SQLite表へのバインド、Frame変更、A3更新、B2のNULL→0→行削除で同じ生成SQLの結果と入力閉包を比較 | 標準QueryのWindow意味、製品Providerの実Call、現在のデータSnapshot／実行許可 |
| 生成コードと資格の境界 | [Graph／Rule #4758](https://github.com/hat47x/tei-platform/pull/4758)：限定Reference生成物から候補構造指紋を実照会。[WindowのOpaque拒否 #4731](https://github.com/hat47x/tei-platform/pull/4731)：未対応SQLを意味欠落したSQLへ変換しない | 正式Target Generator、意味受理の継承、Plugin二Consumer、Studio Stage1→Stage2 |
| 計画構造（TA-02） | [`tools/reference-planning-cpm`](../../tools/reference-planning-cpm/README.md)（2026-12-09）：TA-02aの固定Fixtureと手計算Expectedで、CPM（完了8・Bの余裕1・クリティカルA・C・D）、資源直列化（CPMの答え8を保ったまま別問いの11）、循環の名指し拒否、WBS親子を先行関係として読まないこと（読む変異は循環になる）を試験で固定 | 暦・PERT・資源最適化、実データ・実画面・実PostgreSQL、`tei`バイナリへのCLI公開、Core型・製品構文・プラグイン契約の採用 |

特に[#4822](https://github.com/hat47x/tei-platform/pull/4822)では、B2をNULLから0に変更するとB3の累積RANGE平均は10から`20/3`に変わり、B2行を削除すると**平均は10へ戻るのに入力が七行から六行へ減る**。これは[BRMS決定分析 #4765](https://github.com/hat47x/tei-platform/pull/4765)で整理した部分観測と同じ問題である。**集計値の一致は、元データの同一性、取得の完全性、現在の意味・実行資格を証明しない**。元Source／候補構造／受理済みMeaning／生成Artifact／実Dataset／Observationの版・資格を、既存のEvidence／Build契約に従って区別する。

検証結果の範囲も維持する。#4754と#4760では対象HEADの全体健全性を含むCIの成功を確認済み。#4776は8件のCIが成功している。#4792はmainへ統合されたが、対象HEADの全体Healthには**別のDesktop設計書のMarkdown escape不備による失敗**があり、その後のmainで該当不備が修正されたことと当時の合格判定を混同しない。#4822は対象HEADの**SQL Dialect Pluginと増分Cache CI成功を確認して統合**したが、統合時点で全体Healthは待機中だったため合格を先取りしない。これらは別々のHEAD・Attemptの証拠であり、成功結果を寄せ集めて一つの製品E2E受入にはしない。

次の最小接続は、既存#2621/#988の製品S0-Aにおいて、**Manifestで選択した同じPinned Sourceを正式Frontendが実消費し、どの表・Cellからどの型付き意味候補を作ったか**を確認することにある。Graph／Ruleを先行し、次にWindowの観測・Frame／Partition／Order／NULLを受理済み意味から生成SQLへLoweringし、通常CLI→実Provider／独立Consumerまで照合する。Studio Desktop Stage1→Stage2の実セルフビルドは全体P0として維持する。

数学・統計・Solver、実験計画法、専門科学Provider、NoSQLとの意味同等性、R／Python等の外部実行は本節の局所回帰によって完成したわけではない。新しいReader、専用Runtime／Host、Scenario正本や一括Hard Gateは追加せず、型・精度・作用範囲・ライセンスを含む採否判断は既存OwnerのIssue／ADRと実Evidenceへ引き渡す。
## 25. KaTeXの表示とTEIの式意味を分ける受入契約（2026-11-19）

### 位置づけと最小の縦断

KaTeXは、Markdownに書かれた数式と、TEIが受理した式を読みやすく示す**表示Projection**である。数式の解析器、計算器、意味正本、業務上の受理者として扱わない。自由な数式を表示できることと、それがTEIのExpression／Operator／Function Data Contextに適格な定義であることは独立する。専門家が読み慣れたTeX表記は残し、Goの構文やRenderer独自の構文をDSLへ露出させない。

一つの式について、次の四つを混同しない。

1. **原文**：Markdownの原byte、式の出現位置（occurrence）、文書版、明示されたAuthoring Role。コード例・引用・通貨記号を自動的に式定義として取り込まない。Raw Draftなら解釈できなくても保存できる。
2. **表示**：選択した式断片、マクロの有効範囲と版、KaTeX/CSS/font版、表示設定、出力先から生成したHTML/MathML等。Rendererの成功は表示資格だけを示す。
3. **式の意味**：必要な場合にだけ、既存のRole／式サブ文法と型付きExpression・Operator・Context・Owner受理に束縛する。等式・代入・制約・関数定義を見た目の記号だけで推定しない。単位・精度・定義域・NULL／欠損・入力の完全性・適用時点は意味契約側に置く。
4. **計算と検証**：実際に選択・呼び出したTarget／Providerの入力と結果、独立Expected、実Consumerの受領を個別に照合する。式の表示と評価値の一致だけで、計算・証明・業務受理・実行権限を保証しない。

StudioのInspector／SHOの引用／帳票は、この四つのうち実際に観測した資格だけを示す。例えば意味未受理の式もDraftプレビューには表示できるが、生成GoやRuleの実行対象としては未受理のままにする。式表示に共通の新AST、専用数式DB、第二Renderer RegistryやHostを設けない。

### Authoring・表示・編集の条件

- Markdown全体への無差別なAuto-renderではなく、Markdown Readerが認識した数式領域、または利用者が明示的に選択した範囲だけをRendererへ渡す。通貨表記、インラインコード、Fenced/インデントコード、引用中の例示、未閉Fenceを誤認しない。単一`$`区切りの扱いはAuthoring Profileに明示し、通貨`$100`のような文章を数式へ昇格させない。`\(...\)`、`\[...\]`の表示可否もSourceの役割と切り離して判定する。
- Source Spanと表示要素の対応は「**当該出現を開くためのread-only位置**」とし、編集対象を決めるWriter資格とは別に保つ。No-op保存では原文byte・糖衣記法を変えない。編集する場合も現在のSource Revision・対象Occurrence・Writer/Grant・Preview/Review/Accept・保存後再Readが確定しなければ提案表示で停止する。別出現へ誤書戻ししない。
- マクロは明示的な文書／対象範囲の構成として保存し、同じ描画設定を再現できるよう版と依存を保持する。KaTeXの`\gdef`などによる共有`macros`オブジェクトの変更は、文書間や無関係Consumerに漏らさない。同一文書内で順序依存マクロを認める場合は、そのスコープと依存順序を可視化する。マクロ変更は影響する表示を再生成するが、それだけでAccepted Meaningを変更しない。
- 未信頼Sourceの描画では`trust: false`を既定とし、`maxExpand`／サイズ上限・出力HTMLの取扱い・CSPを限定する。`throwOnError`、`strict`の選択をProfileで固定し、未知コマンドやレンダリング失敗を「空白なので式なし」に変換しない。Rendererのエラーを元Spanへ示し、Raw Draftの原文は保持する。
- WebView2等のStudioではローカル配布のRenderer/CSS/fontを基準とし、オフラインでの表示と再現性を確認する。標準の出力候補は`htmlAndMathml`としてアクセシビリティを検証する。ただしMathMLが出力された事実だけでは読み上げ品質・印刷品質の合格としない。HTMLプレビュー、PDF、DOCX、書籍、Excel等は別々のTarget／出力資格として照合し、HTMLを出せたから他形式も同等とは扱わない。

### 選択的失効を、既存のBuild／Evidence契約で扱う

| 単独変更 | 再確認するもの | 無条件に失効させないもの |
| --- | --- | --- |
| 空白・配置・表示モード、CSS/font・KaTeX版 | 変更した出力先の描画とアクセシビリティ | 式のOwner受理、意味から生成したGo、計算結果 |
| マクロ定義・適用順序 | 依存する表示断片と出力物（依存不明なら文書全体の再描画） | 依存しない意味・Target計算 |
| Expression／Operator、単位、丸め、定義域、適用時点 | 型付き意味、影響する生成物・実計算・独立Expected | 無関係な原文出現・表示部品 |
| Provider入力、NULL、欠損、取得範囲・Snapshot | Contextの充足、結果・Claim、Consumerの現在資格 | 固定された原文・過去の表示結果の履歴 |
| Source移動・A→B→A、RoleやOccurrenceの再選択 | 現在のSource位置、束縛・受理資格、編集対象の再解決 | 過去の受理記録そのもの |

ここでいう「表示の入力組」は既存Artifact／Build Evidenceに記録する比較要素であり、新たな独立Fingerprint正本ではない。**World Fingerprint、Model Revision、Artifact Revision、受理資格は一つの描画hashへ統合しない**。文字列や画像が同一でも、式の出現位置・意味・実入力が同じとは限らない。

### 最初に固定する独立Expected候補（KTX-01〜12）

| ID | 対照 | 受入条件／拒否条件 |
| --- | --- | --- |
| KTX-01 | 通貨`$100`、インラインコード、Fence内の`\frac{1}{2}`、通常の表示対象 | コード・文章を式定義へ自動昇格しない。明示した数式のみ表示対象にする |
| KTX-02 | 正常に描画された未受理のTeX | 表示可、Meaning/Buildは未受理。生成Go・Ruleへ勝手に昇格しない |
| KTX-03 | `\sqrt{x^2}=\lvert x\rvert`と定義域、等式／代入／制約の異なる意味 | 実数の仮定や演算Roleを保持し、表示記号だけの同値受理・Target生成を拒否 |
| KTX-04 | `\gdef`の再定義・式順変更・別文書への切替 | スコープをまたぐマクロ汚染を拒否。表示版／依存差分を検出 |
| KTX-05 | TeX原文は同一でKaTeX版・CSS/font・出力先のみ変更 | 表示と出力資格を再確認し、計算Meaningは変更済みと誤判定しない |
| KTX-06 | 同じ`x`という表示で単位・精度・適用時点・Expression参照が異なる | 表示一致を意味一致とみなさず、必要な契約が未確定なら意味昇格を保留 |
| KTX-07 | 値`0`、NULL、未取得、partial、時点違い | 数値表示から「取得済み・完全・現在の値」を捏造しない |
| KTX-08 | Source移動、同じ式の二出現、改版A→B→A、古いEditor応答 | Source locatorとMeaning/Writer資格を再解決し、別出現への書戻しを拒否 |
| KTX-09 | 未信頼TeXの外部リソース／HTML拡張、過大展開マクロ | `trust: false`と制限設定で危険な描画を許さず、診断と原文を保持 |
| KTX-10 | 未対応コマンド、閉じていない数式、レンダリング失敗 | エラーを表示し、黙って空欄・正常な式・未観測値へ変換しない |
| KTX-11 | WebView2／オフライン／MathML、PDF・DOCX別Target | 元の式参照・代替テキスト・出力品質を出力先別に検証。DOM描画だけでは合格しない |
| KTX-12 | Raw DraftのNo-op保存と明示編集、Role未束縛／Writer不在 | 原byte保持。Writer未対応ならread-only提案で停止し、保存後再Readを省略しない |

KTX-01〜12は**既存#1180／#2514に渡す独立Expected候補**であり、ここで新たなScenario Storeや試験Runnerを作らない。実受入にはSourceのexact revision、必要に応じたMacro構成・Renderer版、期待値の根拠、実Consumer、最初に失敗した境界、判定語彙（PASS／FAIL／NOT RUN／UNSUPPORTED／UNKNOWN／STALE）を記録する。

### 実装順とOwner

1. **P1・K0（Source／Roleのread-only確認）**：#2621／#4370／#988で、式領域・例示領域・Source spanを抽出する候補と正式Readerを区別して、KTX-01/02/08/10/12の停止条件を固定する。正式`*.tei.md` Readerが未接続なら、それを明記してSource選択だけを合格にしない。
2. **P1・K1（最小のStudio/SHO表示）**：#4133／#4353／#2497で、意味未受理のRaw Draftも含めて限定数式をread-onlyで表示する。マクロの隔離、描画エラー、オフライン、表示元Span、`htmlAndMathml`の実確認を行う。KaTeXの表示を製品Meaning受理に昇格しない。
3. **P1・K2（型付き意味との束縛）**：#2620／#988／#2506／#2495で、既存Expression／Operator／Contextから式とデータ取得条件を検査する。KTX-03/06/07をOwner受理と生成Targetの前提として検収する。式の自由文章を暗黙の契約へ変換しない。
4. **P2・K3（計算と複数の出力先）**：既存#951／#1251／#2514／#2831と各Output Target担当で、正式選択した式→実Target計算→独立Expected→実Consumer、Studioの実Windows WebView2、必要なPDF／DOCX等の資格を個別に検証する。

**製品全体のP0は変更しない**。Studio Desktop Stage1→Stage2（#2831/#4583）、通常CLI→実Provider／独立Consumer（#2586/#1251）、Graph／RuleのCLI先行生成が優先。数式・表示・SHO・専門科学ProviderはこれらのHard Dependencyではない。

**今回の状態**：設計・受入条件の追補のみ。新しいKaTeX描画実装、MathML読み上げ、PDF/DOCX出力、数式Reader／型付き意味受理、実計算、Go生成、Studio/SHO実Consumer、Owner採用、KTX試験実行は**NOT RUN**。

KaTeX公式仕様（表示オプションと安全性）：https://katex.org/docs/options ／ https://katex.org/docs/security ／ https://katex.org/docs/autorender


## 26. 実行可能な数学的記述：数式からアルゴリズムへ（2026-12-09）

ユーザーの12/9の着想を、§25の表示と意味の分離を維持したまま発展させる。目標は数学・機械学習・統計・最適化・科学計算の専門家が普段読む式を、必要最小限の型、束縛、前提、求解・実行条件と組み合わせ、同一Sourceから説明・実行・検証へ展開すること。KaTeXの描画用AST、HTML、Presentation MathMLを実行の正本にしない。以下は設計候補と独立実験であり、新しい製品DSLや採用済みProviderの宣言ではない。

### 26.1 技術要素と既存Ownerへの接続

| 段階 | 必要な契約 | 既存責務／参考技術 |
| --- | --- | --- |
| 原文選択・Role | Source span、Workspace、版、明示的な実行対象選択。説明や例示から暗黙実行しない | #5683/#2621、既存Language Plugin |
| 構文・束縛 | 簡約前の構文、曖昧性、自由変数、添字・総和の局所束縛、演算候補 | #4359/#2620/#988、SymPy Lark、I♥LA |
| 型・意味 | スカラー・配列・行列、次元・添字集合・単位、定義域、欠損、演算の結果と前提。数学記法は既存構造への糖衣 | #2619/#2502/#988、I♥LA、Dex |
| 変換 | 代入・簡約・微分を許す条件、数学的同値と数値精度の区別。変換規則の由来 | #1121/#988、SymPy、Lean等 |
| 計算IR・Provider | 既存Operator Contractから評価・自動微分・Solver・テンソル処理へLowering。対象能力、数値型、停止、資源、並列化 | #951/#1251/#1121、JAX、TACO。EKIは実行候補 |
| 生成・観測 | 実入力、選択Provider/版、生成物、独立Expected、実測結果。学習結果をモデル定義に暗黙に書き戻さない | #1180/#2514/#2831、既存Build/Artifact/Evidence |
| 表示・文書 | 同じ式のTeX・MathML・表・学習曲線・説明。表示上の出現と意味ID、要求世代を分ける | #5683、SHO #5、#6091、#1551 |

I♥LA（https://iheartla.github.io/、論文 https://doi.org/10.1145/3478513.3480506）は数学に近い記法を曖昧性のない言語にしLaTeXと複数計算言語へ生成する先行研究。Dex（https://research.google/pubs/getting-to-the-point-index-sets-and-parallelism-preserving-autodiff-for-pointful-array-programming/）は添字集合と並列性を保持する自動微分を研究。TACO（https://tensor-compiler.org/docs/pycomputations.html）はテンソル添字式と格納方式から実行を導く。SymPyのLaTeX解析は実験的機能であり、https://docs.sympy.org/latest/modules/parsing.html の曖昧性・Larkの記述を参照。既存Language/Operator/Provider/Generatorを活用し、第二の意味正本・独自ML実行Host・独自Evaluator・Registryを設けない。

### 26.2 第一の機械学習Fixture：線形回帰をスカラー式まで展開する

数学上の記述は L(w)=||Xw-y||²/n、勾配更新は w(t+1)=w(t)-η∇L(w(t))。まず X=[[1,2],[2,1]], y=[1,2], n=2 を固定し、行列・添字の正式構文導入を待たずに、以下の限定されたLaTeX式を用いる。

```tex
\frac{(w_1+2w_2-1)^2+(2w_1+w_2-2)^2}{2}
```

w_1,w_2は独立した実数パラメータ、初期値(0,0)、学習率0.1。手計算の独立Expectedは次のとおり（実装から期待値を作らない）。

| w | L | ∇L |
| --- | ---: | --- |
| (0,0) | 2.5 | (-5,-4) |
| (0.5,0.4) | 0.225 | (-0.9,0) |
| (1,0) | 0 | (0,0) |
| (0,1) | 1 | (-1,1) |

初回更新後は(0.5,0.4)、損失0.225。2026-12-09に隔離されたローカルPythonで、SymPy 1.14.0のLark LaTeX Parser、記号微分、NumPy 2.3.5による評価、JAX 0.9.0.1のCPU・64bit設定による自動微分を実行。4点×損失・記号勾配・AD勾配、更新と更新後損失、4負例で18観測一致（絶対許容差1e-12、相対0）。初回試験では手書きExpectedの(0,1)の勾配符号を誤り検出、残差(1,-1)から再計算して(-1,1)へ修正し全件再実行。これは固定・信頼済み入力の縮小実験であって、TEI製品CI、正式Reader、受理、一般的なLaTeX安全性の証拠ではない。

### 26.3 反証：簡約より前に意味を確認する

同じ実験環境で次の実際のParser挙動を観測した。

| 原文 | 変換済みSymPy式 | 見落とす条件 |
| --- | --- | --- |
| w_1+z-z | w_{1} | 未宣言zが消える |
| w_1+0\sin(w_2) | w_{1} | 限定Profile外のsinが消える |
| \frac{w_1}{w_1} | 1 | w_1≠0という前提が消える |
| f(x) | 曖昧な構文木 | 関数適用／暗黙積 |

LarkLaTeXParser(transform=False) の未変換構文木には、上記のz、sin、fraction、曖昧な二候補が残ることを確認した。従って正式な入口では原文と簡約前の構文を保持し、変数の宣言・Role・型・定義域・演算適合を検査してから、許可された変換を適用する。変換済み式への許可リストだけでは不十分。実験中の許可リストは固定入力を説明するためのものにすぎず、任意のユーザー入力に対するサンドボックスではない。簡約前の正式な検査、Source spanの保持、変形前提をTraceへ引き継ぐ処理はまだ未実装。

### 26.4 段階的な製品への引渡し

- E0：上記の独立Expectedと簡約前反例を既存#1180/#2514へ引き渡す。今回の外部ライブラリ実験はE0の部分証拠。
- E1：既存Language選択とRoleを使い、許可した算術・変数・括弧・定数だけを既存型付きExpression/Operatorへ変換。未知・曖昧・未束縛・未定義を拒否し、説明用TeXはそのまま保存。製品Goの実Reader→既存評価経路→独立Expectedを最初に通す。
- E2：行列・ベクトル・添字集合、形状不一致、範囲外、空集合・欠損、単位を検証。数学的な結果と格納方式・並列性を分離。I♥LA/Dex/TACOをFit/Gap比較。
- E3：微分・勾配と反復更新を既存Operator/Provider/Processへ結合。記号微分とADを別方式として扱い、非微分点・定義域・浮動小数点・終了条件・初期値の違いを独立Expectedで観測。学習/推論/公開の資格を分離。
- E4：Solver・確率モデル・微分方程式・GPU/分散実行へ拡張。argminなどの問題定義は解法選択を一意に定めない。数値型・許容誤差・失敗/近似/収束状態をProvider契約として明示。
- E5：SHO/Studio上で数式・実行・結果・図表の双方向参照と選択的失効を検収。表示更新は意味受理や学習済みArtifactの再利用資格と混同しない。

直近の#2619のOperator性質による実行方式選択、#7756の入力束縛、#6091の出現識別、#1551の原文版・生成世代、#2831の生成規則自己実装の分離を共通条件とする。P0はplan/NOW.mdのまま。#5683/PR #7772の保存済み数式読取の検収と、本節の数学実行研究の合格は別に追跡する。新しい依存は製品へ導入していない。


### 26.5 添字の意味・キー・順序を区別する（2026-12-09、E1/E2接続）

#2619の数学的等価性と精度・丸めを含む実装等価性、#7756のOperator別の入力束縛、#6091の意味IDと出現位置、#4198の実行可能性・最適性・実行資格の分離を接続する。多次元の計算では「同じ型・同じ長さ」だけでは演算対象を確定できない。行列の添字を、単なる整数位置ではなく、**既存の型付きRelationや入力Roleに対応する添字集合**として扱うことを検討する。添字記法は共通構造の糖衣であり、専用のTensor Registryは作らない。

例えば機械学習の設計で、サンプルの集合 S、特徴量の集合 F、X:S×F→実数、w:F→実数、y:S→実数とする。予測 p(s)=Σ（f∈F） X(s,f)w(f)、損失 L=Σ（s∈S） (p(s)−y(s))²/|S| と記述する。総和の束縛変数と自由変数を別々に解決し、束縛された添字の名前変更は意味を変えないが、SとFの交換は同じ要素数でも許容しない。欠落・重複・異なるキー集合・範囲外・空のSは、計算に先立つ資格検査または定義域の条件として扱う。未取得集合は空集合ではない。キーの順序の違いは、完全性と一意性が確認でき、明示的な対応付けを行う場合に限り吸収できる。物理配列へのLoweringで順序を固定し、結果と勾配を対応する意味上の添字集合に戻す。

**現行実装のFit/Gap（main d2f70ef0の静的確認）**

| 現行実装 | 再利用できる範囲 | 残るGap |
| --- | --- | --- |
| internal/semantic/model.go: Type / OperatorInputDeclaration / Operator | Canonical ID、型・名前付き入力・行単位の宣言 | 現行Rule用Operatorは真偽判定の契約。一般の数値関数・配列結果・添字集合・局所束縛まで実装済みではない |
| internal/semantic/operator_value.go: OperatorValue | 数値のbig.Rat、型と値の区別 | 実数・浮動小数点・テンソルの精度/形状/単位、型付き複合出力。既存numberを黙ってfloatへ変換しない |
| internal/query/standard/model.go: Expr, BinaryOp, Parameter, FunctionCall | 方言中立Query構文の既存Loweringの参照 | SQLの式意味・NULL・型変換を汎用数学意味として使い回さない |
| internal/functioncontext/functioncontext.go: Context | 同一取得試行の入力・Binding・列/Rowsetの来歴 | 数学の束縛環境・完全な添字集合を保証しない。取得の完全性を別に検査する |
| #2620のFunction Role・#4359/#988の意味解釈 | 関数表・数式・DSLを同じ型付き構造へ接続する設計のOwner | 現行Goに一般の型付き数学Expression評価器が成立済みとは扱わない。E1で既存担当と最小の入出力契約を確定する |

**独立実験（E2/E3の局所的な反証、製品試験ではない）**

固定入力 S=(s1,s2)、F=(f1,f2)、X=[[1,2],[3,4]]、w=[2,-1]、y=[1,0]。独立手計算では予測=(0,2)、残差=(-1,2)、MSE=5/2、勾配=(-1+6,-2+8)=(5,6)。サンプル行、特徴列、wの順序、yの順序をそれぞれ独立に二通り並べ替える。NumPy 2.3.5 / JAX 0.9.0.1 CPU float64で行列積と自動微分を実行し、固定期待と絶対許容差1e-12・相対0で照合した。

| 観測 | 結果 |
| --- | --- |
| Roleとキー集合を検査し、同じ意味の順序へ揃えた実行 | 16/16一致 |
| 同じ形状だけを確認し、物理位置で演算した対照 | 12/16で予測・損失・勾配のいずれかが不一致 |
| 異なる軸Role、重複・未知・欠落キー、空S等の固定負例 | 7/7拒否 |
| Xを転置する対照（同じ2×2形状） | 予測=(-1,0)、損失=2、勾配=(-2,-6)。期待と不一致 |

実験コードはローカルの /tmp/tei5683-axis/probe.py（SHA256 13d2a0ac1837d71d3f1aa375545663d250ada2d69daef91e46bb674614db871e）。計算には JAX の `jnp.mean((a @ b - c)**2)` と `jax.grad(loss, argnums=1)` を使用し、各順序についてキー照合後の配列と位置だけの配列の結果を比較した。この実験のキー照合は固定fixtureの縮小模型であり、TEIのRelation取得・型推論・一般の添字解析・Lowering・Providerの実装ではない。製品への依存追加も行っていない。

**次の製品検収**：#2620/#4359の既存Function Role/Language選択に、まずスカラーの入力名・意味型・定義域・数値結果を持つ式の一往復を接続する。その後この固定fixtureをRelationのキー・入力Port・添字集合から導出し、欠落と未取得を区別した上で実ProviderへLoweringする。数学的な束縛の正しさ、数値結果の同等性、実行方式選択、実行資格を別々に検収する。空入力でも不正なRole/束縛は拒否し、並列化やキャッシュ再利用は別のOperator性質と実行条件で判定する。既存のP0、数式表示のK0〜K3、SHOの出力検収は独立に保持する。


### 26.6 数学的同値、浮動小数点同値、微分同値を別々に検収する（2026-12-09）

直近の数理CS・Forma・DSLの議論では、条件付き変形、単位と精度、値と診断、意味選択と実行方式選択の分離が進んだ（他担当の試験は今回再実行していない）。E1/E3の具体的な反例として、機械学習の活性化関数 Softplus を用いる。実数上の関数は log(1+exp(x)) であり、導関数は sigmoid(x)。同値な数式の数値計算を安定化するため、max(x,0)+log1p(exp(-abs(x))) や logaddexp(x,0) を選べる。しかし、数学上同じ関数であること、所定の浮動小数点契約に適合すること、ADが所定の導関数を返すことは別条件である。

固定した13点 (-1000,-100,-40,-20,-1,-1e-8,0,1e-8,1,20,40,100,1000) で、JAX 0.9.0.1 CPU、NumPy 2.3.5、mpmath 1.3.0（120桁）を用いて実行。独立Expectedは高精度の log1p(exp(x)) と 1/(1+exp(-x)) を対象dtypeへ丸めた値。比較はfloat32の相対許容差2e-6、float64の1e-12、絶対許容差0。非有限値は失敗とし、このfixtureでは非ゼロのsubnormalをゼロにしてよいとはしない。

| 実現方式 | float32 関数値 | float32 AD | float64 関数値 | float64 AD |
| --- | ---: | ---: | ---: | ---: |
| log(1+exp(x)) | 8/13 | 10/13 | 9/13 | 12/13 |
| max(x,0)+log1p(exp(-abs(x))) | 12/13 | 11/13 | 13/13 | 12/13 |
| logaddexp(x,0) | 12/13 | 12/13 | 13/13 | 13/13 |

観測：単純式の x=1000 では値inf・AD nan。安定化した max/abs 式はfloat64の関数値全点で合格した一方、x=0 のADが0（Expected 0.5）となった。全体の数学的関数は原点でも微分可能だが、個々の非滑らかな構成演算のAD規則が合成後の数学的導関数と一致するとは限らない。またfloat32の x=-100 では logaddexp も値と勾配を0にし、対象dtypeへ丸めた非ゼロExpected約3.78e-44と一致しなかった。これは今回のCPU・ライブラリ・dtype・比較条件での結果で、すべてのProviderやCPU/GPUでの挙動を断定しない。

再現用スクリプト（固定・信頼済み入力、外部依存を製品へ追加しない）：

```python
import math
import jax
jax.config.update('jax_enable_x64', True)
import jax.numpy as jnp
import numpy as np
import mpmath as mp
mp.mp.dps = 120

def naive(x): return jnp.log(1+jnp.exp(x))
def split(x): return jnp.maximum(x,0)+jnp.log1p(jnp.exp(-jnp.abs(x)))
def stable(x): return jnp.logaddexp(x,0)

points = [-1000.,-100.,-40.,-20.,-1.,-1e-8,0.,1e-8,1.,20.,40.,100.,1000.]
for dtype, rtol in [(jnp.float32,2e-6),(jnp.float64,1e-12)]:
    for name, fn in [('naive',naive),('split',split),('logaddexp',stable)]:
        counts = [0,0]
        for x in points:
            z = mp.mpf(x)
            v = float(np.asarray(float(mp.log1p(mp.exp(z))), dtype=np.dtype(dtype)))
            g = float(np.asarray(float(1/(1+mp.exp(-z))), dtype=np.dtype(dtype)))
            a = float(fn(jnp.asarray(x,dtype=dtype)))
            b = float(jax.grad(fn)(jnp.asarray(x,dtype=dtype)))
            counts[0] += math.isclose(a,v,rel_tol=rtol,abs_tol=0)
            counts[1] += math.isclose(b,g,rel_tol=rtol,abs_tol=0)
        print(dtype,name,counts)
```

元の診断付き実行スクリプト SHA256 c1e8762d4838b7c4774f8d2c4439e44471856d85d13c869dcb5edd414eb65fab。上記は同じ計算・Expected・比較条件を記録した短縮再現コードであり、元ファイルそのものではない。

**既存契約への引渡し（設計候補）**

- #2620/#4359/#988：数式の意味は関数Role・型・定義域・数学的導関数の要求として確定する。単なるAST変形で定義域・束縛・単位・微分条件を失わない。既存Ruleの真偽Operatorを数値計算の万能評価器としない。
- #1121/#2619：Lowering候補の数学的同値と、指定dtype・誤差・非有限値・subnormal・丸め・実行資源の適合を別に検査する。学習用に微分が必要なら微分同値も必須にする。各条件を満たす候補の中でのみ速度や費用を比較する。数学的同値を証明しても実装全体の適合を証明したことにはならない。
- #1180/#2514：独立Expectedで関数値・微分・定義域境界（原点・極端値）を別に観測し、Provider・版・dtype・実入力と紐付ける。有限の点での一致は一般の同値証明ではない。Lean等の実数上の証明と数値実装/ADの実測は併用する。
- #5683：表示上は同じ数学的関数を保持できる。内部の実現方式・微分規則・数値契約の変更によって学習用Artifactの検収が失効しても、原文の表示や数学的定義まで変更したと扱わない。原文選択や描画成功は計算・学習・配布の資格を与えない。

今回はE3の固定外部実験と設計追補まで。正式な数学Reader、Function Role接続、AD Provider、Proof、GPU実行、性能、Studio/SHOの製品実証は未実施。P0はplan/NOW.mdに従い維持する。


### 26.7 スカラー数式から数値結果へ：定義域と数値表現の引渡し（2026-12-09）

E1の最小候補を除算 a/b とする。入力の意味Role、束縛した型、値の取得状態、除数がゼロでないという定義域、出力の数値契約を確定した後に実現方式を選ぶ。型・値・取得状態・業務上の結果と、数式の表示状態を混同しない。数学上の有理数の除算をSQLや機械学習の浮動小数点演算へ移す際、表現可能性と誤差の許可を別に検査する。

実行した固定fixtureは [math_scalar_quotient_20261209.py](../fixtures/dsl-syntax-candidates/math_scalar_quotient_20261209.py)。SymPy 1.14.0（Lark 1.3.1）で信頼済みTeXの除算を解析し、整数入力を束縛して厳密有理数を求めた。SQLite 3.46.1へは手書きの固定SQL候補をパラメータ付きで実行し、値と取得・定義域の状態を独立した手書きExpectedに照合した。SQLは自動Loweringの出力ではない。比較は厳密有理数としての等値（許容誤差なし）。近似数値を許す用途の適合性は別検収とする。

| 入力 a, b | 厳密結果 | SQLite 整数除算 | SQLite REAL除算 |
| --- | --- | --- | --- |
| 1, 2 | 1/2 | 0 | 0.5 |
| -3, 2 | -3/2 | -1 | -1.5 |
| 1, 3 | 1/3 | 0 | 0.3333333333333333 |
| 9007199254740993, 1 | 9007199254740993 | 9007199254740993 | 9007199254740992.0 |
| 0, 2 | 0 | 0 | 0.0 |

厳密値の一致はSymPy 5/5、SQLite整数除算2/5、REAL除算3/5。残り6件（非ゼロ/ゼロ、ゼロ/ゼロ、入力不在、NULL、左右いずれか未取得）では通常のSQLite値はすべてNULLだったが、固定候補の状態列は定義域外・不在・NULL・未取得を区別し、値を返さなかった。全11件の状態がExpectedに一致した。この優先順位は固定模型の仮定であり、複数異常同時発生の製品意味を決めるものではない。実験の元ファイルSHA256 4803579c08781de59f0715a29614d2805085be79fd5294502fa8165d93b645dc。Pythonの外部依存を製品やCIへ追加しない。

**既存実装と担当への引渡し**

- 現行の semantic.OperatorValue は big.Rat を数値に使うため、厳密値の保持は既存の数値表現と整合する。一方、Rule用Operatorの真偽結果を一般の数値Functionへ拡張済みとはみなさない。decisiontableの数値AnswerKindも一般の式評価器ではない。semantic.Capability の型付き入出力と実現Bindingは参考にするが、数式から業務Capabilityの実行権限を推論しない。
- #2620/#4359/#988のFunction Roleで、入力a,bの名前・意味型・単位と結果の型、定義域、精度・丸め、取得状態を確定し、既存のOperator/Provider選択に渡す。#7756のPortごとの入力束縛、#8061の型付き参照・NULLキーの資格、#2619の変換契約に接続する。単なるSQLのNULLを意味上の診断や未取得の証拠にしない。
- #2620の粒度変換の議論から、明細ごとの除算の集約と、集約後の除算は別の計算として扱う。分母ゼロの行を捨てるかどうかも意味契約であり、Providerの都合で決めない。
- E1の次の製品受入では、この固定fixtureを選択済みReaderから型付き入力と数値結果へ接続し、同じ入力・定義域・結果契約について実Providerの候補ごとに独立Expectedを照合する。厳密契約のままでは整数除算/REAL除算の双方が反例を持つため、部分合格を一般の変換資格にしない。必要な数値表現の実現や近似契約の明示が先である。式の解釈・値の計算・Providerの適合・実行資格を別々に確認する。

今回の成果はE1への外部ライブラリ実験と再実行可能な検証fixture。正式Reader、汎用数値Function、製品Goの実行経路、実PostgreSQL、KaTeX描画は未接続。ローカルのGitHub DNS解決に失敗したため製品checkoutとGo/CIの再実行は行えていない。P0とK0の検収を維持し、新評価器やRegistryを作らない。


### 26.8 分割した数学的計算を正しく再合成する（2026-12-09）

#2620の粒度変換・集約後の逆操作資格・配賦契約、#2619の演算性質と抽象化、#4359の意味選択と受理を、機械学習のバッチ分割に適用する。#7308のアルゴリズム分解と意味論的再合成、#1130のバッチ、#4194のTEI→EKI→Providerへの引渡しにも接続する。

平均二乗誤差 L(w)=Σ(i∈S)(x_i w−y_i)²/|S| を複数の非空バッチ B に分割する。各バッチが損失分子 s_B、勾配分子 g_B、件数 n_B を返すとき、全体の損失は Σs_B/Σn_B、勾配は Σg_B/Σn_B である。同じ w を参照した、互いに重複しない完全なサンプル集合であり、サンプルが等重みで損失がこのように分解可能であることが前提。バッチ平均の単純平均では、件数の違いを無視してしまう。学習パラメータ更新をバッチごとに実施するSGDと、固定パラメータで分割計算した全勾配を合成して一度更新する方式は別アルゴリズムである。

固定した4件 (id,x,y)=(1,1,1),(2,2,0),(3,3,2),(4,4,1)、w=1 では、残差は(0,2,1,3)、二乗和14、勾配分子38。独立Expectedは損失7/2、勾配19/2。実行済みの [math_batch_reduction_20261209.py](../fixtures/dsl-syntax-candidates/math_batch_reduction_20261209.py) では、SymPy 1.14.0/Larkで固定TeXを解析し記号微分を照合、SQLite 3.46.1で手書きパラメータSQLによる行別値を取得し、Python Fractionで厳密な統合を実行した。SQLは自動生成ではなく、SQLiteから行別に読んだ値をローカルで加算している。

| 試験 | 結果 |
| --- | --- |
| 4件の全15種類の集合分割 | 件数付き再合成 15/15 一致 |
| 各分割の全バッチ順序、計75通り | 75/75 一致 |
| バッチ平均を等重みにした対照 | 5/15 一致、10/15 不一致 |
| 欠落、重複と欠落の同時発生（総件数同じ）、再送、旧パラメータ、空バッチ、対象外ID | 固定模型で6/6拒否 |

例えば、サンプル1だけのバッチと残り3件のバッチでは、等重み平均は損失7/3、勾配19/3になり、Expectedと不一致。対象件数だけでは重複・欠落を見分けられない。固定模型は期待ID集合と結果のID集合の一致およびパラメータ値を照合する。試験スクリプトのSHA256は 5d593e3fbcd51a70de9d748b951fe5a96134bb593ce22eac4fe22d7148f0a2c4。局所実行方法はリポジトリrootから Python で当該fixtureを実行する。SymPy/Larkは研究環境の依存であり製品依存ではない。

製品では、同じ数式から分割・部分結果・再合成を選ぶため、既存Operator Contractに結合可能な部分結果の粒度・集約則・定義域・必要な取得完全性を持たせる。既存Function Data Contextと実入力、意味版、モデルパラメータの版、データ取得の同一性、実行試行と重複排除を照合する。数学的加算の結合則を浮動小数点でのビット単位同値に流用しない。空集合の扱い、標本重み、正則化項、batch normalizationなどバッチ間依存がある関数は別の意味契約であり、今回の等重み加法モデルを一般化しない。

EKIへの委任は既存のDirect→EKI Native→外部Providerの検収を再利用する。返却された数値だけでなく、どの入力・どのパラメータ版の部分結果かを観測できる場合に合成する。結果再送と新規実行、意味上の重複と通信上の再送を区別し、学習状態の確定は既存の実行・効果・権限境界へ委譲する。新Scheduler、独自ML Host、第二評価器、Registryは設けない。

本試験のIDとパラメータ値のチェックは説明用の有限模型であり、実分散計算、同一DBスナップショット、真正なProvider証跡、実際の並列処理性能や浮動小数点の再現性を証明しない。製品の正式Reader、Function Role、実Provider接続は未検収。E1の最小数値結果の製品接続を先行させる方針とP0を維持する。


### 26.9 数式から生成する実装と独立した期待、差分計算の局所性（2026-12-09）

#7308の局所性・frame条件、既存modelcasesのreadAttrsと変更属性の照合、#1180/#2514の独立Expectedを数式実行へ接続する。数式から関数値、記号微分、実装を導出できても、同じ式から期待値まで自動生成すれば意味選択の誤りを共有し得る。選択した式の変換適合性と、目的に対する数学的定義の妥当性を別に検証する。

[math_independent_oracle_20261209.py](../fixtures/dsl-syntax-candidates/math_independent_oracle_20261209.py) は、固定した1行の二乗誤差をSymPy 1.14.0/Lark 1.3.1で解析し、記号微分とlambdifyにより実行する。独立期待は残差 r=xw−y から二乗 r² と勾配 2xr を別途記述した整数演算である。x,y,wそれぞれ−2〜2の125組について、損失と勾配の組を照合した。意図的に数式や勾配を変異させ、同じ式から生成した期待による検査との違いを測る。

| 変異 | 同一変異式由来の期待との一致 | 独立期待との一致 |
| --- | ---: | ---: |
| 残差の減算を加算へ | 125/125 | 45/125 |
| 二乗を除去 | 125/125 | 10/125 |
| 特徴量と教師値の交換 | 125/125 | 45/125 |
| 勾配の符号反転 | 値のみの比較では125/125 | 41/125 |

正しい式は125/125一致。上の共通誤り対照は同じ変異式から計算した値の比較なので、意図的な自己参照の模型である。独立期待も有限入力の検査であり、数学的同値性の一般証明ではない。機械学習の学習規則を自動生成するなら、予測・損失・勾配・更新・停止条件それぞれの期待を持ち、値の成功で微分や学習を合格にしない。

同じ固定4行の計算を部分結果として保持し、ID・特徴量・教師値・パラメータ・固定数式を明示的な依存キーとする。元の4行から一つずつ変更した7ケースで、再利用した部分結果と新しい計算結果の合成を独立した全件再計算と照合した。

| 変更 | 再利用件数 | 再計算件数 | 合成後の独立期待との一致 |
| --- | ---: | ---: | --- |
| 無関係なラベル | 4 | 0 | 一致 |
| 特徴量 | 3 | 1 | 一致 |
| 教師値 | 3 | 1 | 一致 |
| 行追加 | 4 | 1 | 一致 |
| 行削除 | 3 | 0 | 一致 |
| 並べ替え | 4 | 0 | 一致 |
| パラメータ変更 | 0 | 4 | 一致 |

全7ケース一致したが、旧集約値の無条件再利用は5ケースで不一致。教師値を依存から外した負例でも古い計算結果を誤再利用する。局所性の適用には、実際の読み取り対象・演算の契約・入力の取得完全性・数値契約・対象集合の変化を検査する必要がある。既存Dependency Index、Function Data Context、modelcases、Build/Evidenceに対応付け、新しいキャッシュ基盤や検証Engineを先行実装しない。実数/浮動小数点の異なる丸め、非決定的演算、動的依存、Provider版変更、外部読取、承認や公開資格は別の検収条件であり、今回の固定整数模型では検査していない。

試験ファイルのSHA256は 15a6e77bf02ea19c8e4d61aeb7dc94b4bab9b02e785718ad9f47379ce008064a。Pythonで当該fixtureを実行した局所研究であり、正式な数学Reader・Function Role・Provider・キャッシュ・実分散・Studio/SHOの製品実装は未接続。#7308の研究再開条件とP0を維持し、この局所試験を製品受入へ読み替えない。


### 26.10 数学的な変形と単位の原点：数量の尺度を保存する（2026-12-10）

#2497/#4350/#4351のquantity Facet（dimension/unit/scale point-delta-ratio-log）と、#4359の意味候補選択、#2619の適格性を先に検査する実現方式選択、Excel取込み時の未知式保持を接続する。数式の変形は型と次元が一致するだけで認めない。例えば温度の点と温度差は同じ次元でも異なる尺度上の役割を持つ。

華氏の温度点 f を摂氏へ変換する T(f)=5(f−32)/9 は原点を移すアフィン写像である。重み u,v に対して T(uf₁+vf₂)−(uT(f₁)+vT(f₂))=160(u+v−1)/9。従って正規化した重み付き平均（u+v=1）の変換を前後へ移せるが、一般の和や任意重み付き線形結合では成立しない。これは座標上の等式であり、負の重みや温度点の加算を業務上許可するものではない。温度差には係数5/9のみを使う。

実行した [math_affine_units_20261210.py](../fixtures/dsl-syntax-candidates/math_affine_units_20261210.py) では、固定TeXをSymPy 1.14.0のLark Parserで読み、独立した5つの温度対応（32/50/68/86/104°F → 0/10/20/30/40°C）とFractionによる厳密演算で検査した。重みは−1,0,1/2,1,2から二つ選ぶ。

| 観測 | 結果 |
| --- | --- |
| 温度点変換 | 5/5一致 |
| 重み和1の変換前後 | 125/125一致 |
| 重み和1以外の変換前後 | 500/500不一致 |
| 原点差による補正後 | 625/625一致 |
| 温度差を温度点として変換する変異 | 25/25不一致 |
| 二乗残差と微分変数に応じた勾配の変換 | 25/25一致 |

損失 L_F=(p_F−t_F)² と L_C=(p_C−t_C)² は L_C=(5/9)²L_F。p_Fに関する L_C の勾配は (5/9)² を掛けた L_F の勾配であり、p_Cに関する L_C の勾配は (5/9) を掛けた L_F のp_F勾配である。微分の結果型は微分対象と変数の尺度に依存する。損失、勾配、学習率、停止条件の変換を別に検査し、数値の一致だけで学習アルゴリズムの等価性を主張しない。

現行の tools/reference-unit-conversion/unitconversion.go は宣言されたfloat64係数の乗算と逆数による反方向変換を扱う参照であり、原点の移動・尺度role・一般の次元整合までは表現していない。未宣言の変換を拒否する方針は活用するが、同ツールを任意の数量変換の製品実装とみなさない。既存quantity FacetとOperator契約に、変換の種類・定義域・変換時点・依存・精度と、変形が保存する観測を明示する。合成・集約・微分の各変形は、その条件を証明または独立検証できる場合のみ候補とする。条件未確定の式は保留し、効率だけで選ばない。

試験SHA256 5bd31b64fad9f6359894044c1061c09b5b2e1a46ae0b1b426f120bf3851bcbc1。初回実行では重み和1の手書き件数を75と誤記し、5組の重み対×25温度対=125に訂正して再実行した。固定の信頼済み入力に対する局所実験であり、任意TeXの解析・実数全域の形式証明・一般の数量型・実AD/学習・製品Reader/Providerの検収ではない。製品依存、新Registry、新評価器は追加しない。P0を維持する。
