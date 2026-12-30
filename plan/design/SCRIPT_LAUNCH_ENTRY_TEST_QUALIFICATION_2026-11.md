# Script・Function起動の製品検証：最初の一機能と直接テスト

- **状態**：横断設計・実装引渡し。CapabilityのInput／Result／Effect宣言の構造検査はGo実装としてmain統合済み（#4629／#4636）。正式なDSL／CLI ABI／API Schemaは新たに採用していない。公開Entryから実Providerを呼ぶ製品E2E、実DB・外部Consumerの資格は別検収。
- **目的**：Scriptを保存・公開できること、実Providerを呼んだこと、業務効果が確認されたことを別々に検収する。そのための最初の製品実装を、既存Go単一バイナリと共通アプリケーションAPIに絞る。
- **実装と受入の正本**：[Script Launch #4502](https://github.com/hat47x/tei-platform/issues/4502)、[P0実装 #4495](https://github.com/hat47x/tei-platform/issues/4495)、[Trigger #4497](https://github.com/hat47x/tei-platform/issues/4497)、[Script/Macro製品 #2502](https://github.com/hat47x/tei-platform/issues/2502)。本書は横断した実装順と証拠の読み方を示す。独立Expected・Scenario・試験実行器の新しい正本は作らない。
- **既存判断**：[共通アプリケーションAPI ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)、[Target固有成果物 ADR-0043](../adr/0043-target-native-artifacts-without-tei-host.md)、[認証非内蔵 ADR-0044](../adr/0044-authentication-not-a-core-concern.md)。

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. 利用者ができるようになること](#1-利用者ができるようになること)
- [2. 最初のPRと判断材料](#2-最初のprと判断材料)
- [3. 直接テストと横断シナリオを混同しない](#3-直接テストと横断シナリオを混同しない)
- [4. 起動が何を変えたかは別々に見る](#4-起動が何を変えたかは別々に見る)
- [5. 起動経路をたどる参照索引と、実行前の対象確認](#5-起動経路をたどる参照索引と実行前の対象確認)
- [6. 次に進める順番](#6-次に進める順番)
- [7. 現行mainの受入可能な足場と、P0でなお実証すべき最初の境界](#7-現行mainの受入可能な足場とp0でなお実証すべき最初の境界)
- [8. Preview後に変わるSource・Provider・権限と、同一Attemptの判定](#8-preview後に変わるsourceprovider権限と同一attemptの判定)
- [9. 標準Generatorの再利用・AIによる拡張と、実行時に使ったものの照合](#9-標準generatorの再利用aiによる拡張と実行時に使ったものの照合)
- [10. Script Launch・標準Generator・TEIセルフビルドの接続点](#10-script-launch標準generatorteiセルフビルドの接続点)
- [11. Script Launchの実装接合：Application APIから実Providerまで（2026-11-14 横断追補）](#11-script-launchの実装接合application-apiから実providerまで2026-11-14-横断追補)
- [12. 実装接合の再精査：Capability Resultを再利用し、Entry公開・実Call・実行資格を埋める（2026-11-14）](#12-実装接合の再精査capability-resultを再利用しentry公開実call実行資格を埋める2026-11-14)
- [13. P0-Lを実装可能にする最小の具体的変更範囲（2026-11-14）](#13-p0-lを実装可能にする最小の具体的変更範囲2026-11-14)
- [14. Studio Web/Desktop・Go WASMとの起動境界：共有するのは契約、権限と実CallはHostへ（2026-11-14）](#14-studio-webdesktopgo-wasmとの起動境界共有するのは契約権限と実callはhostへ2026-11-14)
- [15. 実PostgreSQL Readを再利用した最短Product接合とCLI衝突回避（2026-11-14）](#15-実postgresql-readを再利用した最短product接合とcli衝突回避2026-11-14)
- [16. 起動前Result契約のFail-Closed：実コード差分をP0-A1へ引き渡す（2026-11-14）](#16-起動前result契約のfail-closed実コード差分をp0-a1へ引き渡す2026-11-14)
- [17. #4629 main統合後のProduct起動最短実装・判定境界（2026-11-14）](#17-4629-main統合後のproduct起動最短実装判定境界2026-11-14)
- [18. 製品Function起動の実装接合点と受入順（2026-11-14）](#18-製品function起動の実装接合点と受入順2026-11-14)
- [19. 型付き実Read・生成Function・自己再構築の証拠を接続する（2026-11-14）](#19-型付き実read生成function自己再構築の証拠を接続する2026-11-14)
- [20. DSL Authoring診断と実行前宣言検査を、一つの不正定義で照合する（2026-11-14）](#20-dsl-authoring診断と実行前宣言検査を一つの不正定義で照合する2026-11-14)
- [21. 起動時のBindingと利用者への結果到達を一つの契約として検証する（2026-11-14 横断統合）](#21-起動時のbindingと利用者への結果到達を一つの契約として検証する2026-11-14-横断統合)
- [22. Execution Bindingの解決順序と不適合の扱いを固定する（2026-11-14）](#22-execution-bindingの解決順序と不適合の扱いを固定する2026-11-14)
- [23. Provider呼出し前後の失敗と業務作用の帰属を切り分ける（2026-11-14 実コード再確認）](#23-provider呼出し前後の失敗と業務作用の帰属を切り分ける2026-11-14-実コード再確認)
- [24. CLI起動からTEI主導のプラグイン自己構築へ接続する（2026-11-14）](#24-cli起動からtei主導のプラグイン自己構築へ接続する2026-11-14)
- [25. 最初の製品Entry実装をGoの接合箇所と受入試験へ分解する（2026-11-14）](#25-最初の製品entry実装をgoの接合箇所と受入試験へ分解する2026-11-14)
- [26. CLI・Studio従属Server・Pluginの実行配置とSession世代を接続する（2026-11-14）](#26-clistudio従属serverpluginの実行配置とsession世代を接続する2026-11-14)
- [27. 起動と継続実行を、版・権限・観測の異なる寿命に分ける（2026-11-15）](#27-起動と継続実行を版権限観測の異なる寿命に分ける2026-11-15)
- [28. 起動前の評価と契約付きMockを、実Providerの資格と混同しない（2026-11-15）](#28-起動前の評価と契約付きmockを実providerの資格と混同しない2026-11-15)
- [29. 最初の実Go Entryを、既存の二つのInvoke境界から組み立てる（2026-11-15）](#29-最初の実go-entryを既存の二つのinvoke境界から組み立てる2026-11-15)

## 1. 利用者ができるようになること

開発者は、既存のFunctionをCLI/CUIで調べ、公開されたEntryから型付き引数で呼び出し、選択した実Providerが起動したことと結果を確認できる。StudioやAIハーネスからも、後に同じ操作を呼べるようにする。内部のData Ruleや未公開Scriptが、自動的に公開Entryになることはない。

標準の業務設計では、**三要素分析法のデータモデル・機能モデル・業務モデル**の対応を尊重する。ただし三要素分析法をTEI Coreに固定せず、非業務用途や通常のコーディングも可能にする。Role、DSL、表示図、UIの個々の名称を実行権限の根拠にしない。

### 代表例（既存の有限Fixtureを再利用）

`quantity=2`と`unitPrice=300`から`600`を求める副作用のないFunctionを一つ使う。これは**例示する入力とExpected**であり、現行mainにこのFunctionが公開Entryとして実装されているという主張ではない。着手時に #2502 と #1130/#4410 から実在するSource・意味ID・テストFixtureを照合し、対応がなければ最初の未実装点を記録する。

同じ受理済みFunction/入力/Targetに対し、①型付きアプリケーションAPI直接呼出し、②製品GoバイナリのCLI実プロセスを実行する。両者で戻り値が`600`でも、片方がReferenceExecutor、もう片方が別のProviderなら**製品起動の入口一致は不合格**。CLIのJSON外殻や時刻ではなく、復号後の意味値、版、実呼出先、結果の検証対象を一致させる。

## 2. 最初のPRと判断材料

初回PRは[#4495のPR-A](https://github.com/hat47x/tei-platform/issues/4495)をそのまま実装対象とする。新しい`run`構文、スケジューラー、Script Runner、全GUI、EKI、実DB書込みを含めない。

| 順序 | 実装・試験で確認すること | 不合格となる最小反例 |
| --- | --- | --- |
| P0-0 | 現行mainのSource/Function/Entry、typed Operation、Provider選択/Load/Invoke、実CLI dispatchの**最初の欠落箇所**を確定 | Referenceの二入口を「製品Providerの二入口」と数える |
| P0-1 | FunctionとEntry公開を区別し、非公開EntryはProviderを一度も呼ばず拒否する | 同名Functionの存在だけで実行できる（EL-01） |
| P0-2 | actual selected・loaded・called ProviderおよびArtifactを実Attemptと結ぶ | Provider B選択に対しAを呼び、同じ600を返して合格とする（EL-04） |
| P0-3 | 直接APIと実CLIプロセスが同じ型付きOperationへ至る | APIは実Provider、CLIはMemoryUnitOfWorkの参照Executor（EL-08） |
| P0-4 | 実結果本文・診断・Failure／unknownを照合する | exit0/transport ACKのみ、実Result bodyが未取得（EL-12） |
| P0-5 | 入力のmissing、明示NULL、未取得を区別する | 未表現の状態を0へ無言で変換する（EL-05）。既存型で不能なら実装予定のGapとして残す |

PR-Aの必須の最小集合は**P0-1〜4**。PRの合格記録には実Main/PR HEAD、Fixture Sourceと独立Expected、実製品バイナリ、CLI argv/exit/結果byte、実Provider Call Site、異なる入口からの実呼出しと拒否点を示す。CIが成功しても、要求テストが0件一致・skip・MockのみならProduct Q2の合格にはしない。複数TargetやUI完成で初回PRを待たせない。

## 3. 直接テストと横断シナリオを混同しない

`*.tei.md`内の図表、DSL、SQLなど、対象要素の近傍にOKF等で管理する安定した識別子を置き、直接テストを対応付けることを検討する。この考え方は**開発時の診断・変更影響・AIによるテスト生成**に有用だが、OKF IDの存在だけではSourceのロード、Meaningの受理、実行を意味しない。

| 検査階層 | 主な問い | 既存の担当・保存先 | 成立する合格範囲 |
| --- | --- | --- | --- |
| **要素の直接テスト** | 型、Rule、式、Operator、Query、Entry宣言の単独入力・出力・拒否は適切か | #4359/#988/#2620、既存Validation/Scenario・#2514 | その要素と固定Required Setの局所検証。実DB/Provider起動は未証明 |
| **同一Function内の結合テスト** | 入力→計算/Query→Provider→Resultで同じ意味と実ロード物を使ったか | #4495（pure起動）、#2586（実Read）、#1163（同一Attempt） | 選択した実Providerへ到達した範囲まで。対象集合・権限・Commitは別資格 |
| **複数Function/Hookのライフサイクルテスト** | Business Task→Function→Data Rule→Effect→通知と戻りを、順序・取消・重複込みで確認したか | [Driver Scenario #1180](https://github.com/hat47x/tei-platform/issues/1180)、#1129/#1174/#1130/#2514 | 実Scenarioに含めた分岐・Effect/Receiptの観測範囲。独立Expectedと実Provider Evidenceが必要 |
| **Target/Consumer検収** | CLI/Web/Studio/SHO/外部Harnessで同じContractを実現し、受け手が再解決できたか | ADR-0048、#2509/#2515、#3422、#1163 | 実行した入口・受領先だけ。外部ACKや同じ出力から全Target同値を推定しない |

直接テストを編集画面の近傍に表示できても、**Driver Scenarioの第二正本を作らない**。複数要素を横断するCaseは、既存ScenarioにID/Source/Required Rule/分岐/Expectedへの参照を持たせて再利用する。合成Expectedをテスト対象のDSL evaluatorや生成AIの同一出力から作り、正解として自己採点しない。単純なケースは独立に手で固定した値、業務上の判断を要するケースは既存Ownerの通常のレビューを使う。新しい承認組織や形式的な儀式を設けない。

変更前後のカバレッジは、**設計要素／分岐／状態遷移／外部作用**を別欄にする。既知の依存グラフに対象が出ないだけで「影響なし」と判定しない。未探索・未読込・非開示の依存がある場合は、用途に応じて`unknown/partial`を残す。

### 最小の横断負例

- **T-L01** 同じSource byte spanに、改版後は別Ruleが存在する。OKF/Anchor位置だけで旧テストや旧Pinned Selectionを別Meaningへ付け替えない。
- **T-L02** `quantity`をTable定義から削除したが画面とScriptの対応欄が残る。Mapping欠落を示し、同名の別列へ自動接続せず、実DDLが変更済みとも言わない（#4502 MC-L2）。
- **T-L03** Scriptと決定表は同じ600を返すが、表側が不要な秘密列を先に読んでしまう。Value合格でもRead Footprint/Disclosureは不合格（#988 DTQ）。
- **T-L04** Functionはpure、CLIの`-out`または`-operation-log`がファイルを生成する。Function計算とHostのファイル作用を分離して判定（#2605/#2504）。
- **T-L05** Triggerは予定時刻に発火したが必要Partitionが未読込。業務期の集計完了と判定しない。同じRunの再開、差分実行、遅着・訂正後の再確定を分ける（#4497/#1130）。
- **T-L06** 既にDB Commitしたが取消要求・返信断でACK不明。取消しを未実行やrollbackに読み替えず、同一Operation IDのReceipt照会を要求（#1174）。

上記は新たな独立Fixture正本や実装済みTest名ではない。既存EL・TR・Driver Scenario・モデル直接テストの判別観点を示した**受入候補**である。

## 4. 起動が何を変えたかは別々に見る

| 資格 | 実行する主体・必要な根拠 |
| --- | --- |
| **Q0** 定義・公開 | Function/Entry/Target/Source/意味版、公開面 |
| **Q1** Reference | 合成Runner/MemoryUnitOfWorkの計算・拒否。永続性を推定しない |
| **Q2** 実製品pure起動 | Go実バイナリ、actual Provider call、CLI/API二入口、実出力 |
| **Q3** 実Owner読取り | SQL byte/bind、実Rowset、取得範囲と開示 |
| **Q4** 保護されたEffect | 現在Grant、同一Operationの実Commit/Receiptと独立Observation |
| **Q5** 外部受領・業務結果 | 相手先の受信確認と、必要な業務対象の完全性 |
| **QX** Target適合 | 必要な入力、時点、Artifact、EffectをそのTargetへ表現できる証拠 |

Q0〜Q5は**一律の逐次実装段階ではない**。pure FunctionをQ2まで実証するために実DB書込みや外部送達を要求しない。現在の`ReferenceExecutor`での`Committed=true`、`Persisted=false`、`Durability=none`は矛盾ではなく、永続化・実Host Grantを証明しない。

Script保存→Entry公開→Trigger登録→Preview→実行→履歴という利用者体験も、**公開停止／Trigger停止／実AttemptのCancel／Grant失効／Commit済みEffect／現在Disclosure**を分ける。停止ボタンが押されたという事実を、起きた副作用の取戻しと表現しない。

## 5. 起動経路をたどる参照索引と、実行前の対象確認

他チャットのStudio/Modeler設計（[#1124](https://github.com/hat47x/tei-platform/issues/1124)、[#4515](https://github.com/hat47x/tei-platform/issues/4515)）で重視する、**項目レベルの参照・被参照一覧、未使用候補、キーボード中心の高速移動、AIへの対象指定**をScript起動にも適用する。ただし、参照インデックスは**既存のSource/Meaning/Entry/Trigger/Runから導く読取り用の索引**であり、新しい公開Registry、権限エンジン、Runtime Dispatcherではない。索引に載ることは、現在の公開・認可・実呼出しを保証しない。

### どの参照を数え、どこへ移動するか

| 参照の種類 | ナビゲーションで示すもの | 混同しない実行上の事実 |
| --- | --- | --- |
| **定義上の直接参照** | Field/Rule/Function/Script/Entry/Triggerの参照元・参照先とSource位置。削除・改版で未解決となった辺 | Source文字列上の一致、受理済み意味、実起動は別 |
| **導出された間接参照** | Function→公開Entry→Trigger Binding、Function→Query/Relation/Hook、必要なら複数段の到達経路 | 宣言上の到達性と、実際に選択・読取・呼出した経路は別 |
| **実行時の観測** | Attemptのselected/loaded/called Provider、実Read、Effect/Receiptの照合可能な範囲 | Reference結果、Planの「resolved」、過去のRunだけで現在の有効性を示さない |

参照先は**Workspace/SubjectのKind＋ID、Source/Revision、出現位置・Role、必要ならRelationの辺ID、対象Scope**で解決する。同じ表示名や同Kind同IDが別Workspace/Sourceに存在しても先勝ち・後勝ちで結ばない。三要素Modelerの**同一モデル内・同Kind同ID重複の診断と曖昧IDの索引除外は[PR #4524](https://github.com/hat47x/tei-platform/pull/4524)でmainへ統合済み**。ただしそれだけではWorkspace越境・外部Source横断の一意性、公開Entryの解決、GUIのPinや現在Grantを証明しない。正式なRelation occurrence IDが未提供の場合は該当辺への正確なPin/ジャンプを`unsupported/ambiguous`として保留し、画面描画用の一時IDを正式IDに昇格させない。

**参照数0は「調査した範囲内で既知参照が0件」**である。インデックスの対象Source/選択Plugin/Role/動的参照/外部Consumerの探索が未完了なら、`0 (partial)`または`unknown`と示し、「絶対に未使用」や「削除して安全」と断定しない。閲覧権限外の参照を件数・名称・エラーメッセージから漏らさない。未読込Pluginを全件起動して索引を構築する設計も採らない（[#1251](https://github.com/hat47x/tei-platform/issues/1251)）。

### Focus・固定対象・AI文脈・実行権限を分ける

CLI/GUIで選択した対象を**固定した作業対象（Pinned Work Set）**として保持し、通常のフォーカス移動・検索・IME・表示切替で意図せず解除しない。対象の参照可能性と現在版は、表示継続の可否とは別に再検証する。固定対象がstale/ambiguous/非開示になった場合は**表示上の固定を維持しつつ、AI共有・変更適用・起動をそれぞれ保留**する。AIハーネスに渡すのは閲覧許可された範囲のQualified Target Refと文脈のProjectionであり、Host Grantや「実行してよい」という認可を内包させない。起動はあくまで#4495の公開Entry/現在のHost権限で行う。

モデル編集でFieldが消え、UI項目・ScriptのInput Mapping・Triggerの旧参照が残った場合、**参照切れを可視化し、同名Field/Functionへの自動再接続はしない**。A→B→AのSource復帰、Source改版、権限変更、Plugin選択変更、部分取得、非同期で遅れた索引結果は、それぞれ現在資格を再判定する。定義/出現位置のジャンプ、参照元へ戻る操作、未解決への移動、現在Pinned対象への復帰を、マウス中心の操作を必須にせず提供する。ただし個々のショートカットキー割当や新CLI構文は実測前に固定しない。

### 受入と実装順（既存の独立Expectedを使用）

最初の**Q2純粋Function・実CLI二入口PRのHard Gateにはしない**。次段で#1124/#4515のread-only参照・固定選択と#4495/#4502のEntry/Trigger対象を接続し、次の対照を既存#1180/#2514のScenario/Expectedに追加する。

- **ゼロ件と未知**：実際に参照0の公開範囲、未読込Sourceがある範囲、現在Disclosureで隠された参照を分け、「未使用」と断言できる範囲を示す。
- **一意性と改版**：同名異ID、同Kind同IDの重複、同端点間の複数Edge、Source位置変化、削除→再作成、A→B→Aで旧Pinned対象/Entry/Triggerを勝手に再束縛しない。
- **操作と実行の分離**：Focusを移してもPinは残る一方、Grant/Entry/Artifactが失効したら起動拒否。AI共有は現在Disclosureで再投影し、受信したHarnessが権限を獲得したと見なさない。
- **索引と実Callの分離**：静的参照が1件あってもactual Provider未呼出ならQ2合格0件。Provider B選択・A呼出なら参照索引の健全性に関係なくEL-04不合格。
- **性能と拡張**：定義数・参照辺数・Plugin数を変えた固定Fixtureで、索引初回構築、増分更新、参照ジャンプ、Pin復元の待ち時間とメモリを計測。選択されないPluginの初期化・追加により実起動の経路や体感応答が悪化していないか、[#1251](https://github.com/hat47x/tei-platform/issues/1251)の実Provider非干渉と別に検査する。数値目標は計測結果と製品対象規模を見てOwnerが定める。

索引の**直接参照と実行経路の観測情報**は、Studio/CLI/AIに同じ意味で提供する。ただしこれを理由に新しい共通Run StoreやGraph Engineを設けず、既存OwnerのSource/Dependency/Runtime Receiptへ照会する。個々のIndex結果はSource/Plugin/Target版と探索範囲を明示し、`unknown`を0へ変換しない。

## 6. 次に進める順番

1. **いま着手**：#4495のPR-A。現mainの第一不足辺を実コードで特定し、既存Fixtureを用いてQ2 Productのpure一件を成立させる。#2586の実Read、#2514/#1180の検証基準とは並行。
2. **並行準備**：#4359/#988/#2620で直接テストの対象とSource位置/Meaning/Operator Pinを保ち、T-L01/03を局所試験へつなぐ。全Language/新Syntaxが動くまでP0を待たない。
3. **次段**：#4502/#1124でモデル変更時のdangling依存をHeadlessに観測し、#4497/#1130でTrigger/Input Closureと取消・再計画を検査。Schema変更・現DB効果は各Ownerで独立検収。
4. **実Providerが観測できてから**：Studio・SHO・外部Harnessへ同じ型付きOperation/Contextを送る。受信者が現Source/Subject/Scope/Disclosureを再確認した証拠と、Effect/Consumer受領を分ける。

**完了報告の最小形**：対象Issue/固定commit、対象Function・Entry・Source/Meaning/Artifact、実Consumer/Provider、元から独立したExpected、試験Caseと観測値、実行コマンド、PASS/FAIL/NOT RUN/UNSUPPORTED、Claimの上限、残る最初の不足点。CIの成功本数や追加したコメント・テスト数だけで製品完成率を表さない。


## 7. 現行mainの受入可能な足場と、P0でなお実証すべき最初の境界

### 7.1 今回確認した実コードの資格

| 現行mainに存在する証拠 | 実際に確認できる範囲 | #4495のP0-Lへ流用できないもの |
| --- | --- | --- |
| [#4524](https://github.com/hat47x/tei-platform/pull/4524)、`internal/threeelement/model.go`（blob `70a663e26efb3879d98a68ca76d44b4e669e2d7d`） | 単一の三要素モデルにあるData/Function/Business各Kindの重複IDを診断し、曖昧なIDを`Index()`から除外する。無関係な一意IDは参照できる | Workspace/Artifact/Entry/Targetまでの全域Identityと、Hostの実行認可 |
| [#4517](https://github.com/hat47x/tei-platform/pull/4517)、`tools/reference-b2c-change-inspector/source_bridge_test.go`（blob `3b14e58a1cfdbc566a3a3ccac7371064ce3bba45`） | テスト内で既存`workspace.Load`→`BuildSourceIndexFromLoad`→`operations.InspectionFromLoad`を使い、同じLoad時バイト列・Source occurrence・Workspace情報の限定的な一致と、変更/Root差の負例を確認する | 全Import/Sourceの読込閉包、原子的全ファイルsnapshot、Entry/Meaning受理、実Provider Invocation |
| `cmd/tei/cli_view.go`（blob `45538bbd185468652df5045adf11b317655b1948`）と`internal/studiohost/command.go`（blob `562312cedd0b89c2dbc7588268531e05bc84aa31`） | 現行の一部Command入口は`ReferenceExecutor`/`ReferenceDataExecutor`と`MemoryUnitOfWork`を使い、`Committed`と`Persisted`を分けている | 実公開Entry→実ロード/呼出Provider、DB永続化、実Host Effect、CLI/API両入口の製品Q2合格 |

上の「統合済み」は **mainの個別成果** を指す。**#4525がmain最新HEADへ追随したこと、同一checkoutで三者を結合実行したことは別**であり、この文書だけから主張しない。#4521のRelation Map/Locate、#4504のWorkspace誤再束縛、#4527の問い相対閉包は別Draftとして扱い、mainの成立済み機能へ無言で数えない。

### 7.2 「何が分かれば起動できるか」を用途相対に判定する

一つのFunctionを起動するとき、**見つかった定義・実際にLoaderが読んだSource・解釈した意味・現在使うEntry・Hostの入場資格**を別に照合する。必要条件を巨大な共通Envelopeや全Workspace走査の固定手順にしてはならない。必要な集合は「このFunctionを、このTargetで、この入力・作用級で呼ぶ」という具体的な問いで決める。

- **Discovery**：`Function`のCatalogに表示されること、同名の実Sourceがあること、参照数が1以上であることは、現在公開中のEntryがある証拠にならない。逆に静的参照数0でも、動的/外部Callがあれば「削除して安全」にはならない。
- **Source/Identity**：Workspace/Kind/ID/Source occurrenceを確かめ、重複・別Root・Source変更で曖昧なら対象を推測しない。重複IDの局所拒否で、無関係な一意Functionまで全件不能と断定しない。
- **Required Closure**：Function/Entryの実評価に必要なRule、Input、Operator、選択Provider、Artifactなどを**宣言集合・読込集合・必要集合**として比較する。未取得・解釈不能・非開示を「Requiredが0件」や「検証済み」としない。選択されていない無関係PluginをすべてLoadすることも要求しない。OKFは根拠を追跡しやすくするが、実Reader/Meaning/Host資格を発行しない。
- **Q0 Entry/Preflight**：明示公開のEntry/Contract版、Typed Input（missing/NULL/unfetchedを区別）、Targetの表現可能性、Source/Meaning/Artifactの期待版を照合。成功はあくまで実起動**候補が解決したこと**である。
- **Q2 Product**：Hostが現在のWorkspace/Principal/Scope/Provider/Grant/Resourceを検査し、API/実CLI二入口から同じ実Providerを呼び、Result bodyと失敗を観測。事前資格と実Callの間の版変更・取消にも再検査する。Q2のpure呼出しにQ3実DB取得やQ4書込みを一律に要求しない。
- **Review / Disclosure**：起動前にSource全体をAIへ転送したり、失敗時に非公開の対象ID・Path・Rule内容を出したりしない。Source・実Provider・実呼出しの内向きEvidenceと、外部に見せる診断・Resultを分ける。

### 7.3 第一PRへ追加する、判別可能な五つの拒否・限定成功条件

| 受入候補 | 単一因子を変える操作 | 独立Expectedと合格上限 |
| --- | --- | --- |
| **PL-R01** | Data/Function/Businessの同Kind同IDを二重定義、無関係な一意Functionは保持 | 曖昧な対象は#4524の範囲で索引から除外。一意な別対象は局所Inspect可能。ただしEntry非公開なら起動不可。Model Index成功だけでQ0/Q2合格としない |
| **PL-R02** | Function/Subject IDとSource本文が同一、Workspace Manifest/Rootだけ相違 | 別Workspaceとして再解決。AのPinned Target/Entry/GrantをBへ黙って移送しない（#4517/#4504） |
| **PL-R03** | `workspace.Load`の後にSourceをA→B→Aと改版し、旧Index/PreparedInvocationを持つ | 旧Readは履歴に残るが、旧実行資格の自動復活は認めない。現在の必要Source/Entry/Artifactを再資格化する |
| **PL-R04** | Required Ruleの一部Sourceは宣言済みだがReader未取得、または`*.tei.md`のLanguage/Reader未選択 | 未取得を「存在しない」「全Rule充足」と解釈しない。Previewの限定正例は可能でもEntryを必要条件未確認で実起動しない（#2823/#4359/#3262） |
| **PL-R05** | 同一Function/Entry/TargetのP0 pure呼出しについて、APIがProduct実Provider、CLIが参照Executorへ到達 | 同じ結果600でも入口の意味同値は不合格。双方の実Call Site・Artifact/Provider identity・Result/Failureを固定したときだけQ2合格（EL-04/08） |

**最初の実装PRへの昇格条件**：PL-R01〜04は現行mainのReader/Indexを**再利用できる部分だけ**初回に組み込む。すべてをP0-Q2の直列Hard Gateへ追加しない。PL-R05と既存EL-01/04/08/12が最優先であり、共通Typed Operationと実Providerの最初の不足辺を閉じる作業に集中する。独立Expected/Driver Scenarioの保存先は#2514/#1180、Host/Effectの実装は#1174/#1129、Pluginの実選択・起動は#1251のOwnerとする。

**検証状態**：main個別Sourceの静的照合・既存限定testの確認、Draft計画の変更のみ。PL-R01〜05を同じ製品Binary・同じWorkspace/Source/Target・CLI/API二入口で実行した証拠は **NOT RUN**。実行/認可/DB/外部受領やOwner受理は未証明。

## 8. Preview後に変わるSource・Provider・権限と、同一Attemptの判定

他チャットの「問いに相対的な構成・実行・証拠の閉包」（[Draft #4527](https://github.com/hat47x/tei-platform/pull/4527)）と「参照ナビゲーション→近傍直接テスト→製品Entry実起動→実Read/Effect」（[Draft #4478](https://github.com/hat47x/tei-platform/pull/4478)）を、#4495の**実行直前の判定点**へ接続する。両PRは設計上の別Ownerであり、Draft文書の存在をこの製品機能の実装・採用に数えない。

### 8.1 Previewの成功は、実起動時点の資格ではない

**Preview時点（P）**で一意に解決したFunction/Source/Entry/Provider/入力であっても、**Admission/Dispatch時点（D）**までにSource、選択Plugin、Artifact、Target、Grant、期限、対象Scopeが変わり得る。PとDの間を「同じ名前」「同じ最終fingerprint」「同じResult」で連続していると見なさない。

- **Prepare（既存のSource/Operation）**：Workspace/Source occurrence、Meaning/Contract/Entry版、Required集合（未読込・hidden・否定依存を含む）、typed Input、選択Provider/Artifact、Target/予定時点、予定Operation IDを確定できる範囲だけ固定する。足りない項目は`unknown/not-observed`とし、未確認の値を生成AIが補わない。
- **Admit（現在のHost/Provider Owner）**：現在のWorkspace/Target/Grant/Source/Artifact/Provider適合と期限・対象を再検査する。受理済みの言語/モデルと、Hostが現在許す資源・OS到達性は別。特に外部Principal/Scopeの文字列やStudioでのPinはGrantでない。
- **Invoke（実際のProvider）**：選択・収録・ロード・Callの一致を実Call Siteで観測する。入場可から始動済みへの推定は不可。途中差替えやTargetの表現不足は`stale/unsupported`等へ止める。
- **Observe/Recover（既存Effect/Consumer Owner）**：Result body、出力ファイル/ログ、Read Footprint、実Commit/Effect、Consumer実受領を主張ごとに分類する。取消し要求・transport ACK・Run終了だけで、Commit未発生や再送安全を推定しない。

この再検査は**全ファイル・全Pluginを原子的に一度に固定できると主張するものではない**。既存の保証された読取り/Lock/Host機構がない部分は、全称的な「改版なし」を捏造せず、実施可能なClaimを限定する。Resource Lease・Effect fence/実DB Receiptの設計は#1174/#1129が所有する。

### 8.2 P0-Lの判定を強くする三つの一因子対照

| 受入候補 | Prepare時点は同一で変える条件 | Productで判別すべきこと |
| --- | --- | --- |
| **PL-R06** | Preview成功後にFunction Source/Entry版/Target Bindingだけ変更して実CLIを起動 | 旧Prepared入力を同名・同byte rangeへ自動再束縛しない。実Start時の対象と版が未解決なら拒否。過去PreviewのPASSを現Grantへ昇格しない |
| **PL-R07** | Build/SelectionはProvider B。Runtime Load/実Callで別Artifact/Provider Aを与え、結果値は同じ600 | `selected/included/loaded/called`を別観測にし、実Call不一致をFAIL。Pluginの同名VersionやArtifact digest一致だけで実Callを証明しない |
| **PL-R08** | API/CLIの計算値は600で一致。CLI側だけ結果本文欠落、出力Flag書込み、またはReceiverが部分受領 | 値計算の局所成功、Host I/O/Disclosure、実Receiver資格を別判定。Q2への必要Result bodyがなければQ2不合格／未確認。Q4/Q5は自動成立しない |

**P0の実装優先は変更しない**。EL-01/04/08/12・PL-R05を最初に実証し、R06/R07はそこで利用できる版Pin/Provider Call Siteから最小追加し、R08の実OS副作用や外部Consumerは#2605/#2504/#2516と後続の別試験で扱う。R06〜08は**提案された判別条件であり実装済みテスト名ではない**。

### 8.3 一回の起動に対する最小Evidenceの読み方

同一Attemptで `(Workspace/Source/Meaning)→(Published Entry/Contract)→(selected/actual Provider+Artifact)→(Host Admission/Dispatch)→(actual Result/Failure)` を対応させる。必要な入力・Source・実Providerが未取得なら、**最初に足りなくなった辺と、そのため成立しないClaimだけ**を返す。APIと実CLIの同値性も、その両入口について同じContract/Fixture/Target/Authority条件が満たされた範囲で判断し、別入口のReference結果を混ぜない。

最初のP0-Lの試験票には、元のIssue/Fixture IDと独立Expected（#1180/#2514）への**参照**を置く。ログからExpectedを再生成しない。AIがIssueやContextを読んで補助テストを提案する場合、未提示の必要情報を自律発見したか、公開Sourceの引用を反復しただけか、Provider/Consumerへ実到達したかを区別する。TEST-T1B（#2514）は独立Reviewerの判別基準を保ち、P0-Lの合否へ無条件に加算しない。

**完了上限**：同一Attemptで成功したpure Q2は、Q3の実SQL/rowsetやQ4の保護された書込み、Q5の外部受領を含まない。GitHub Actionsのsuccessも、PRの現在HEAD・該当Testの実PASS・実CLI呼出し・観測したClaimに照らして報告する。

### 8.4 Providerの実到達証拠は配布形態によって違う

TEIの第一配布形態はGo単一バイナリである。一方、外部Host向けのJava/.NET/WASMや、Script/Pluginの動的実行も許容する。**「実ロード」を一律に共有ライブラリのLoadイベントや外部プロセス起動へ限定しない**。代わりに、どのArtifactにどのProvider実装を含め、実行時に何を選択し、実際にどのCall Siteを通ったかを、配布形態ごとに検収する。

| 実現形態 | 実Provider到達の最小観測 | 誤った合格 |
| --- | --- | --- |
| **Go静的合成・単一バイナリ（P0）** | 固定されたGo Build/ArtifactとComposition・Provider選択、実Instanceへの型付きCall。合成の比較試験では**A/B二実装を同じResultにし、独立のCall Counter/Spy・Call SiteでBのみが呼ばれた**ことを観測する | 単に`ProviderID="B"`という自己申告を返す、BがBuildに含まれている、Resultが600 |
| **解釈Script／Language Plugin** | 消費した元Script Byte・Source occurrence・Interpreter/Operator版と実Executorが一致し、公開Entryの対象として実評価される | Parse/Anchor/Role labelだけで起動資格や無副作用を付与 |
| **動的Plugin／外部Process／WASM等** | Contract/Pin・選択Runtime実装・実ロード成果物/実Process・呼出し・能力表現の一致 | Package存在やプロセス起動、Wire ACKだけでFunction/Effect成功と宣言 |

「Bのみが呼ばれた」は**既存の型付きApplication API経由でテストし、参照ExecutorやStubへの別経路を用意して満たさない**。静的Linkの監査に不適切な動的Module IDを要求してGo単一バイナリを不利にしない。逆にGo Binaryが一つであっても、その中のどのProvider実装に実Dispatchしたかを結果値から推測しない。Hook/Child Functionが追加のProviderを呼ぶ場合、その到達は親の単一pure Q2に暗黙で加算しない。

**担当**：P0の型付きProvider Callは#4495、Build/Plugin選択は#1251/#951、外部Target/Process/WASMの能力差は#2390/#4384、OS egress/実資源は#2504。ここから新ABI・共有Runner・第二Plugin Registryを採用しない。

## 9. 標準Generatorの再利用・AIによる拡張と、実行時に使ったものの照合

標準的なGeneratorをTEIの再利用可能な部品として優先し、生成AIは**設計情報との接続・設定・案件固有の差分実装**を担う。既存の実装で必要な意味を表現できない場合だけ、新しいGenerator/Pluginの候補を作る。AIがEntry、Trigger、Adapter、Provider呼出し用コードを提案・生成できても、そのコードや設定が**公開されたこと・選択されたこと・実際に呼ばれたこと**を意味しない。生成AIの判断と実行許可も同一ではない。

**位置付け**：#4495のP0は、手で固定した一つのpure Functionについて**実Goバイナリ→同じTyped Operation→実Provider**を成立させる作業であり、Generator開発を先行必須としない。本節はその経路ができた後、同じ独立Expected・Fixture・Call Siteを生成されたEntry/Adapter/Provider実装にも再利用するための設計・受入計画である。Generator DefinitionとImplementation Candidateの役割は#1121/#2595/#2514/#2600、可変Lifecycleの義務は#4198が所有する。新しいGenerator RegistryやScript Launcher、万能のGraph Compilerを設けない。

### 9.1 生成・公開・実行を分離する

| 段階 | この段階で判定すること | まだ保証しないこと |
| --- | --- | --- |
| **生成対象の定義** | 受理したFunction/Entry/型/Effect、Targetと明示した生成範囲。人間可読な元DSL/Markdown糖衣は保持 | AIが提案した意味が自動的に正本になること |
| **Generator候補と独立検証** | Generator自身の版、対応するContract/Target、固定Sourceと独立Expected、既知Mutantを落とせるか | 別Contract/新Target・別Toolchainの正しさ、生成コードの自動公開 |
| **生成実体とBuild** | 入力として**実消費した**Source/依存byte、Generator・Toolchain/Target、出力Member/ArtifactとDigest、未列挙依存 | 生成できた・Digestが一致しただけでRun資格があること |
| **Entryの明示公開・現行Composition** | 対象Function/Entry版、選択Provider、公開先Target/Host、必要CapabilityとScope | Generatorが作成したEntryが自動で公開・認可されたこと |
| **起動と結果** | 現在Grant/対象/版を検証し、実GoコードまたはInterpreter/外部Hostの**実Call**、Result/Failureを観測 | HTTP/CLI成功、Callの自己申告だけで外部Effect/業務完了となること |

**意味保存は単一の数値一致だけで判定しない。** Missing/NULL/Unfetched、金額精度と丸め、条件分岐と短絡評価、Ruleの順序、Read Footprint、業務拒否と技術失敗、Effect宣言・現在のScopeを、Generator候補の適合Claimに応じて検証する。すべてを初回のsimple multiplyに強制するのではなく、**その単純例で判別できない義務を未検証として残す**。

Go静的合成は、Generatorの出力Member/Composition・ビルド実体と、実呼出したProviderを別に確かめる。動的Script/PluginではSourceとInterpreter/loaded artifactを検証する。方式が異なっても意味と独立Expectedは共通にできるが、物理的な実ロードや実OS資源の証拠の形を無理に同一化しない。

### 9.2 既存のGenerator実装から再利用する範囲

[#2595](https://github.com/hat47x/tei-platform/issues/2595)では、実評価Sourceと宣言Sourceの不一致が検討され、[PR #3673](https://github.com/hat47x/tei-platform/pull/3673)はScriptのD1→D2→D1入替えによる旧判定の偽陽性を特性化した。その後[PR #4213](https://github.com/hat47x/tei-platform/pull/4213)がmainへ統合され、`tools/reference-generator-selection/selection.go`の限定Generator候補評価では、照合したSource byteを使った**評価用Snapshot**へ処理が進んだ。これは本節の実装に有用な参照例である。

ただし、**Generator SelectorのReference上で単一候補Sourceを固定したことは、TEI製品Launcherが実Providerを同じSource/Artifactから呼んだ証拠ではない**。相対Import、環境変数、未列挙Goファイル、Builder自体、実RuntimeやOSの書替えを自動的に閉包しない。固定したPathの前後のDigest一致も、競合中に何を実読したかの完全な独立証明ではない。#2595/#2600の正しいスコープを利用し、#4495へReferenceをそのままコピーしない。

### 9.3 既存の独立Expectedに追加する一因子負例（計画・未実行）

| ID | 比較入力・故障 | 期待する拒否・限定的な合格 |
| --- | --- | --- |
| **GL-01** | 生成AIがまだ受理されていないFunctionから公開Entryコードを生成 | 候補の生成自体は可。**明示公開されたEntryや現在Host許可がなければ呼出しは拒否**。生成成功でQ0/Q2へ昇格しない |
| **GL-02** | Generator A/Bは双方600を返すが、BだけMissingを0に変換・Rule順序を変更 | 数値一致は局所合格に留まり、独立の負例で意味保存不合格。Generatorから出したExpected自身で自己判定しない |
| **GL-03** | ManifestでSource D1を申告し、実Buildは別のmain.go D2を消費する | 実消費byteと宣言byteの帰属が不一致。#2595のGo反例・既存Selectorに接続し、同じ名称や生成成功でPASSしない |
| **GL-04** | Source/Contractは同一、Generator/Toolchain/選択Plugin版だけが変化 | Artifact再利用、Build省略、Evidence再利用、**現在起動資格**を別に判断。等Digestでも旧受理・現在Grantは自動復活しない |
| **GL-05** | 生成したLifecycle Graph/Adapterが検証Guardを飛ばし、直接Effect呼出しへ接続 | Graph上の見た目や合成実行だけではOKにせず、#4198の不変Obligation・#1174のEffect境界で拒否。P0 pureを実Effect合格に拡大しない |
| **GL-06** | DSL/Markdown説明・レイアウトだけ変更し、実入力の意味・生成用依存は不変 | 根拠を明示できれば無関係な実Binary再Buildは不要。逆にSource/Role/Operator/公開Entryが変われば表示上同じでも現在資格を再評価 |
| **GL-07** | 生成されたCLI Adapterは実Go Provider A、直接APIはBを呼ぶ。両者600 | #4495 EL-04/08を**同じ独立Expectedで再使用**し、どちらかが参照Executorへ逃げても不合格 |

この表は新テストの正式ID採番や第二Scenario定義ではない。既存#1180 Driver Scenario・#2514独立Expected・#2595 Generator Selector反例・#4198 Graphの検証義務へ**参照を戻すための作業票**である。生成AI・Sonnet等のモデルの優劣ではなく、どの候補でも自分で改変できない固定検証基準によって適合を判定する。

### 9.4 既存計画へ渡す実装順と停止線

- **P0のまま**：#4495でEL-01/04/08/12を実Go Binary＋直接API/CLI subprocessでGreenにし、実Selected ProviderとCall Site・Outputを同一Attemptで確認する。
- **P1並列**：#2595/#2600で実消費SourceとGenerator/Build/Evidenceの再利用資格、#4359/#4536/#2620で元DSLの意味とRole/Operator解釈、#2514でIndependent Expected/Mutantを分担。
- **P1実起動への接続**：一つの既存Functionから生成したEntry/Adapterを、実ProviderのA/B同値返却負例とMissing/NULL負例へ通す。生成器の全機能・すべてのTargetを先に作らない。
- **P2**：#4198のLifecycle GraphからHook/Triggerを加え、Guardの迂回・Source改版・再送/Effect unknownの独立負例を検証。実DB、EKI、Web、Java/.NET/WASM、外部Harnessは各Ownerの実証へ任せる。

**停止線**：生成されたコードがEntry公開・Grantを自動発行する、Target/Effectに表現できない部分を黙って省く、Generator自身がExpectedを決めて自己採点する、Sourceの宣言と実Build/Call入力の違いを隠す、新しい中央Host/Registry/認可Engineを必須化する、といった案は採用しない。検証できない条件は`unknown/unsupported/NOT RUN`とし、現在のQ2成功を主張しない。

### 9.5 標準Generatorの合成・レビューと、AIの担当範囲

この節は#1016のApplication Composition Profile、#951のContract/Provider選択、#1121のLowering、#4198のLifecycle Graphを**再利用するための比較計画**である。新しいGenerator固有のResolver、汎用上書き優先順位、Coreの固定Plugin型、実行Engineを設けない。

**採用する作業順序**は、①既存の標準Generator/Pluginが必要な意味型・Target・Effectを満たすか照合、②受理されたモデルと標準部品を明示接続、③対応できない案件固有の差分だけをコード化、④独立Expectedで結果を検証、⑤生成結果のレビューとEntry公開を分離、である。通常の手書きコードや既存コードの段階的リファクタリングも同じTyped Function/Contractの利用形態として許容し、必ずGenerator経由へ作り直すことを求めない。

| 構成上の問題 | 先に確かめること | 許容・停止の原則 |
| --- | --- | --- |
| **出力所有の重複** | 二つのGeneratorが同じファイル・Symbol・Entry・Artifact memberを書こうとしていないか | 合成の明示契約がなければ競合とし、登録順/実行順での暗黙上書きを禁止 |
| **順序と依存** | Aの出力をBが読むときの依存・入力版・出力所有者、独立処理の可否 | 明示された有向依存だけに従う。循環・不定順で同じ最終byteが偶然出ても適合とはしない |
| **部分失敗と再試行** | どの生成出力が有効で、どのBuild member/Entryが未完了か | 一部成功を全体公開済みへ昇格させない。部分成果物の残存・旧版混入は#2600/#943の既存Artifact/Receipt境界で診断 |
| **意味と出力の一致** | Source意味、必要Field/Role、Target制約、Input/NULL、Effect、Failureが維持されたか | Text byteや構造一致だけでは振舞い同値としない。独立Expected/既知Mutant（#2514）を段階的に適用 |
| **公開・受領** | 生成物のファイルレビュー、意味受理、Entry公開、現在Host Grantと実Provider Call | それぞれ別の判断。AI生成・テスト合格・レビュー済みだけでは実行権限を得ない |

合成演算を最初から万能の`Add/Replace/Wrap/Parallel`言語に固定しない。最初の比較は、既存標準Generator **1件＋明示した案件差分1件**に絞り、必要な依存・所有・失敗の判別例から既存Composition/Build表現の不足を見つける。構成に対応できない場合は`unsupported`を明示する。異なる実装順やPlugin配置でも、独立したMeaning/Expectedが同じなら、同じ実Provider・実出力を確認できる範囲でだけ同値性を認める。

**人間のレビュー**は、まず生成ファイル単位で差分と責務を確認できることを標準とする。一つのファイルに複数の意味役割が混在して担当判断が分かれる場合に限り、OKF等で**要素の識別子・レビュー対象範囲・判断根拠**を対応付ける。レビュー事実と受理済み意味、対象Version、Entry公開、実Grantを一つの承認フラグに畳まない。AIに見せるレビュー範囲はその時点のDisclosureに従い、別Workspace/別Roleの内容を自動送出しない。

#### 最小の判別試験（新Test SSOTではない）

| 候補 | 一つだけ変える条件 | 独立Expected / 委譲先 |
| --- | --- | --- |
| **GC-01** | 標準Generatorで対応できるFunctionに、AI作成の個別Generatorを無条件で差し込む | 既存適合契約を無視した不要な差替えを選択しない。#1016/#951（選択ルールは既存Owner） |
| **GC-02** | 二つのGeneratorが同一Entry/同一成果物Pathを生成 | 出力所有競合を検出し、後勝ちにしない。#1121/#2600 |
| **GC-03** | 依存する生成工程A/Bの順序を入れ替え、結果byteだけ同じ | 選択した入力/依存契約が未解決ならBuild資格を与えない。#2600/#2595 |
| **GC-04** | 生成器Bが失敗した後にAの旧成果物だけが残り、古いEntryが参照 | 部分成功を公開可能な一式と扱わず、必要Artifact memberの欠落/旧版混入を診断。#943/#2502 |
| **GC-05** | 生成したコードは600を返すが、NULL、条件分岐またはRead Footprintが異なる | Value PASSと意味Conformanceを区別し、独立Expectedと既知Mutantで不適合を判別。#2514/#1180 |
| **GC-06** | AI生成ファイルのレビューのみ済ませ、意味採用・Entry公開・Host Grantは未実施 | レビュー済みを実行許可へ自動昇格せず、実Provider Callは0。#2502/#4495 |
| **GC-07** | 案件固有コードを既存の標準Generatorと組み合わせるが、同じFunctionの意味定義を二重に保守 | Canonical意味を一つにし、手書きコードとモデルの不一致を診断。#1121/#2620 |

**後続作業への引渡し**：G1（Generator DefinitionとImplementation Candidateの区別）→G3（独立した意味Conformance）→G2（所有/順序/部分失敗を伴う合成）の順に検証を進める。G5の方式・ABI比較とG7の自己記述Bootstrapは並行研究とし、P0製品起動に必須化しない。G9のLifecycle Guard・G10のAI生成Pluginの信頼境界は、Entryの実行直前の認可・Effect/Read Footprint検査へ接続する。これらは**検討課題の略称**であり、新しいCore機能が採用・実装済みという意味ではない。

**実施状態**：既存Issue/標準契約と別チャットの設計を統合した作業順・受入候補のみ。GC-01〜07の製品Go/CLI/Provider/Host E2E、複数Generatorの実合成・人間レビュー運用実績は **NOT RUN**。初回P0のpure Function実起動は引き続き#4495が担当する。

## 10. Script Launch・標準Generator・TEIセルフビルドの接続点

**番号の区別**：以下のGenerator「G1→G3→G2」は[#4544](https://github.com/hat47x/tei-platform/issues/4544)内の検証順であり、[#1119](https://github.com/hat47x/tei-platform/issues/1119)の製品横断G0〜G4とは別の作業ラベルである。どちらの番号もScript Launchの新しい実行状態や必須Gateではない。

TEI Studioデスクトップ版の構築と、TEI自身によるセルフビルドを製品全体の重要な到達目標とする。一方、**実Go Functionの起動、標準Generatorの適合、セルフビルドの成功は、検収単位も未実証点も異なる**。最初から三つを一つの合格条件に束ねず、各レーンを先行並列で進め、実際の成果物の受渡しを一つの縦断例で確かめる。

| レーン（既存Owner） | 最初に成立させる独立の証拠 | 次のレーンへの引継ぎ物 |
| --- | --- | --- |
| **L：Script Launch #4495** | 現在公開される一Entryから、実Go製品CLIと直接Typed APIが同じ選択済みProviderを実呼出し。非公開・選択誤り・結果未取得を拒否 | 対象Function/EntryのMeaning、Target、実Provider identity、実CLI Artifactと観測Result、独立Expected |
| **G：標準Generator #4544/#1063** | 既存Generatorを優先選択し、Accepted MeaningからGoの一実装候補を生成・独立Conformanceで比較。使用したSource/Generator/出力物・既知Mutantを固定 | 検証済み生成候補と生成Source、実Builderへの入力、必要なRole/Operator Pin、適用可能なTarget範囲 |
| **B：TEIセルフビルド #2831** | 既存標準Build graphとGo adapterから**TEI CLI等の実Artifact**を構築し、宣言Graphと実Command/実消費Source、ArtifactSet・toolchain・stageを照合 | 実ビルドした対象CLIのdigest/Target/実行可能なartifactと、独立のBuild Evidence。Stage1/2収束≠Seed trust |

三つの合流では、**Bで得た実CLIバイナリをLのCLI入口として呼べるか**を一つの公開合成Functionで試す。ただしこれは**各独立検収後の結合試験**であり、初回LのCLIを「TEIセルフビルド済みの成果物だけ」に制限しない。Gで得たFunction実装候補も、意味適合だけでLの公開Entryを自動生成・公開・許可しない。直接APIの試験用GoバイナリとCLI製品バイナリは物理的に別でもよく、同じSource/意味・選択Provider契約・実Callをそれぞれのbuildに対して確認する。

**合流でだけ判別する失敗（新たな独立Expected SSOTは作らない）**：
- **LB-01**：Bが正常ビルドしたCLIと、Lが実行したCLIのartifact digestまたはTargetが異なる。L単独のQ2結果は保留せず対象を区別し、**B→L引継ぎの一致だけ**を不合格にする。
- **LG-01**：Gで独立検証した候補とLが実呼出ししたProviderが違う。数値が600で一致しても**G→L引継ぎは未成立**。実Provider選択と実Callの証拠を再確認する。
- **GB-01**：GのSource/Generator版がBの実消費入力に含まれず、古い生成物でCLIをビルドした。Build/Evidenceの再利用を止め、依存/Source Closureの不足を#2600/#2595へ返す。
- **SL-01**：Studio表示やPinで「実行可能」に見えるが、Hostの公開Entry/現在Grantが不一致。Studio/AIへの結果投影と実起動は別Owner（#4515/#1824）で検収する。

**主線との関係**：Lの最小Q2 → Gの最小Generator→ Bの実CLI全体Buildをすべて完了してから初めて製品を動かす、という直列化は行わない。#4495と#4544/#2831を並列に進め、足場がそろった時点でB→L、G→L、G→Bの順に接続可能なところだけ確認する。B→L統合後にStudio/Desktop（#1824）から同じTyped Operationを起動し、さらにStudio自身のBuild/更新をTEIモデルへ移す。初回のStudio GUI/Wailsや本番DB/外部HostはHard Gateにしない。

**報告**：各レーンの実ソース・Artifact/Producer・Builder/Toolchain・実Consumer・Independent Expected・試験結果/未取得を別欄にする。CI成功や同値Outputを三レーンすべての合格に加算せず、結合テスト未実施なら`NOT RUN`。本節は計画と受入候補であり、L/G/Bの新規実結合試験は**NOT RUN**。

## 11. Script Launchの実装接合：Application APIから実Providerまで（2026-11-14 横断追補）

本節は、既存[#4495](https://github.com/hat47x/tei-platform/issues/4495) PR-Aの実装担当へ渡す**最小差分と検査順の設計**である。新しいEntry正本、Run Engine、Universal Dispatcher、Grant Registry、Expected/Scenario正本を設けない。正式CLI構文・DSL schema・Runtime ABIをこの記述で確定しない。現行mainの個別Go Sourceを静的に確認した結果であり、以下の製品Go/CLI・実Host・Effectの新規試験は**NOT RUN**。

### 11.1 既存の三つの境界は役割が異なる

| 現行Source | 実装されていること | Script Launchへ直接昇格させないこと |
| --- | --- | --- |
| `internal/application/model.go`、`internal/applicationview/command_plan.go` | `InteractionCommand`・`BuildCommandPlan`で対話のCapabilityと入力を解決する。入力は`CommandPlanInput{Value string, Provided bool}` | UI Commandの宣言・`Ready`は公開Entry資格でない。`Provided`だけではexplicit NULLとunfetchedを区別できない |
| `internal/command/invoke.go` | `command.Request{Application,Pattern,Capability,Inputs map[string]string}`を受け、宣言・入力・明示Authorizer・Effect/Outcomeを検査して`Executor`へ渡す。ReferenceはMemoryUnitOfWorkでありCommit≠Persisted | 既存Requestを全Scriptの公開Entry/Target/Provider/Operation identityを備えた万能Invocationと見なさない。CLI/StudioのReference成功だけではProduct Q2でない |
| `internal/servicehost/service_carrier.go`、`internal/plugin/runtime/service_carrier.go` | Hostが保持するgeneration/route、current Service acceptance、実Provider/Artifact/Runtime provenanceの照合を行う。Hostの世代切替中もPinned routeを維持する | Service Carrierは公開Entryを解決せず、業務Request/Result shapeも検証しない。外部Service用の経路をGo静的Functionにも無条件に強制しない |

**接続判断**：公開対象は既存Accepted MeaningとComposition/Contractの**選択済みProjection**から解決する。解決済みEntryと業務Inputを型付き共通Operationで受け渡し、実行形態ごとに既存Host/Providerへ接続する。実Go経路でEntry解決または型付きInputが表現不能なら、その**第一不足辺**を示して最小変更だけを加える。新しい`run`コマンドや共通Envelopeを先に設計しない。既存API方針は[ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)、Product gateは#4495が正本。

### 11.2 PrepareとDispatchは同じ資格ではない

1. **Prepare（副作用のない候補構築）**：Workspace/Qualified Function/公開Entry/Contract版・Target、必要Source/Operatorと読込状態、入力状態、期待対象Revision、選択済みProvider/Artifactを特定。表示名・Role・AI提案・Source Indexは候補であり公開権限ではない。
2. **Admit（現在のHost判断）**：Host自身が確立したPrincipal/Scope/Target/Grant、Entry公開状態、実Artifact/Provider適合、必要な期限・Resource、対象Revisionを検査。外部から受け取ったactor/role/Grant文字列を信頼済みContextへ変換しない。保護されたEffectではCommit直前の条件をそのEffect Ownerが再評価する。
3. **Invoke（実呼出し）**：Go静的合成ではリンクされた実装の**型付きCall Site**、外部Process/動的Pluginでは選択・実Load/実Process・実Invocationを観測。selected B、called Aでも600が返ればFAIL。未知のRequired入力/Target能力があれば勝手に省略せず拒否。
4. **Observe（結果の分類）**：Result本文、Failure、実Providerの識別、取消/timeout、Effect/Commit/Receipt、Consumerへの開示・実受領を必要なClaimごとに記録。pure Q2は戻り値と実Callまででよく、DB書込・外部送達を一律に要求しない。

入力については`value`、`explicit-null`、`missing`、`unfetched`を契約上区別する。とくに既存`map[string]string`の`""`へ意味を畳まない。型付き入力を既存#2056 Query入力や#988のSemantic/Operatorで再利用できるかを先に調べ、**P0では実Fixtureに必要な有限の入力形だけ**を実装する。広範な四状態Schemaの完成はPR-AのHard Gateではない。

同じEntry alias・画面上のPinが残っていても、Source A→B→A、Provider切替、Selection epoch、対象Relation/where変更、Grant失効後には旧Prepared Invocationの資格が自動復活しない。既存#4515のPinは作業対象であり、#2499/#1174のGrantではない。検索・編集中のフォーカス変更はPinを不意に解除しない一方、起動直前に現在性を再検査する。

### 11.3 P0実装のRed→Greenと独立Witness

一つの既存pure Function（例：数量2×単価300＝600、意味・NULL/丸めは#1180/#2514の独立Expectedから確認）を利用する。**API直接呼出し**と**実製品`tei` CLI subprocess**が同じApplication Operation・選択済み実Go Providerへ到達することを確かめる。事前に別の試験用Reference経路を作って同じ値を返しても合格にしない。

| 検査 | Redの変異・失敗注入 | Greenの必要証拠 |
| --- | --- | --- |
| EL-01 | Functionは定義されるがEntry未公開 | Product API/CLIで拒否、Provider Call Counter 0 |
| EL-04 | Provider B選択、Aを実Call、双方600 | Call Site外側で独立Spy/CounterがBのみの実Callを確認。自己申告ID・Output一致では不可 |
| EL-08 | APIは実Provider、CLIはReferenceExecutorで600 | 実製品CLIプロセスのbinary/argv/exit/stdoutと直接APIが同じFunction/Contract/Provider・Failure意味へ接続 |
| EL-12 | CLI exit 0／transport ACKのみ、Result body欠損・不正形 | 実Response bodyを取得・意味値を独立Expectedに照合。欠損時はProduct Q2を認定しない |

Resultの外側JSON全byte一致は要求せず、意味値・Failure・版・実Call先を比較する。生成器（#4544）の選抜、セルフビルド（#2831/#4583）、Studio画面、全Target展開を本PRの前提にしない。Go静的合成では「動的ロードイベント」を必須証拠としない。Hook／子Functionがある場合は、親の認可や単一pure合格を子の実Provider/Effectへ継承しない。

次PRでEL-05（NULL/欠落/未取得）、EL-06/07（Host context/失効）、EL-13/14（Selection/alias drift）、EL-15（子権限）を独立追加。共通Hookの順序・拒否後作用・二重実行は#4198/#1129のGuard/Effect検証に戻す。定時/Event/Batchは#4497/#1130、Commit後ACK喪失・blind retry拒否は#1174、OS/Secret/外部Egressは#2504へ渡す。新しい横断Scenario正本は作らない。

### 11.4 起動のEvidenceと高速性は、実行形態に応じて検査する

同じAttemptに対応付けるのは、`exact HEAD / Source occurrence / Meaning+Entry Contract / selected Target+Provider / actual binary or loaded artifact / actual Call / Result body / independent Expected`である。ただし各項目の**宣言・実選択・実消費・外部観測**を別Claimとして残す。Artifact digestやResult値が等しくても、Generator版・Provider actual call・現在Authority・Disclosureを同じと推定しない。

- **静的Go binary**：実BinaryとCompositionで選んだ実装の区別、型付きCall Siteの独立観測。選択されないPluginが初期化・作用を起こす反例は#1251へ引渡す。
- **解釈Script**：実消費Script bytes、選択Operator/Interpreter、Evaluator到達とSource/意味版。
- **外部Process／Java/.NET/WASM／EKI**：選択した実Artifact/実Process、必須Input/EffectのTarget表現能力、実送達・実Result body。必要フィールドを表せなければ`unsupported/not-representable`。
- **性能**：cold CLI、warm in-process呼出しを分けて、Entry解決・Provider準備・呼出し・結果整形を測る。EL-19へ接続。Plugin総当たりLoadや参照Index全件再構築を起動の既定手順にしない。数値SLOは製品Targetと実測から決める。

### 11.5 Studio・AI・Triggerとセルフビルドの合流条件

**Studio/AI**：固定対象（Pin）と実行資格（Entry＋Host Grant）をUIで別表示する。AIハーネスはTarget/Typed Invocation候補・独立テスト候補を作れるが、公開、受理、Grant発行をしない。送出・履歴表示時には現在Disclosureで再投影し、秘密値をOperation ReceiptやIssueへ保存しない。第三ConsumerとしてのStudio/Wails IPCは同じTyped Operationで、別のショートカットExecutorを持たない（#4515/#1824/#3422）。

**Trigger**：Manual/Schedule/Event/Batchは**同じEntry/Function**に異なる契機を結び、Occurrence→Prepared Invocationを作る。Schedule tick、Event delivery、Queue入場は権限でもBusiness Commitでもない。時刻/重複/再入/取消/リトライの本体は既存#4497/#1130/#1129/#1174へ委譲し、P0のpure直呼出しを遅らせない。

**セルフビルド**：#4583のB0については[Draft #4587](https://github.com/hat47x/tei-platform/pull/4587)に同一HEADの生成Inspector＋実Windows WebView2 ConsumerのCI証拠があるが、Draft未統合・B1 BuildIntentによる多工程駆動、B2 Stage1自身によるStage2 Desktop生成、B3そのStage2 exeの実WebView2は別資格。L/G/Bの合流は既存LB-01（B実CLI→L）、LG-01（G実Provider→L）、GB-01（G生成物→B実入力）に加え、**Stage2内のEntryが同じTyped Operationから実選択Providerへ到達したか**をDesktop Consumerとして後続で照合する。別HEADのGreenや生成物の同値だけを合算しない。Stage1 BuilderとStage2 Runtime Providerは異なるRoleであり、ビルド用GeneratorをStage2へ無条件同梱しない（#4601）。

### 11.6 Issueへの引渡しと停止線

| 既存Owner | 次の変更単位 |
| --- | --- |
| **#4495（P0）** | 現main exact HEADでEntry→型付きOperation→製品Go Provider→CLI subprocessの第一不足辺を示し、EL-01/04/08/12を実Go test/実CLIで閉じる |
| **#4502／#2502** | Function/Entry/Trigger/Invocation/Attemptの製品ライフサイクル、公開・停止・版を追跡する。新Registryは作らない |
| **#4497／#1130** | Trigger候補からPrepared Invocationを作り、start時のGrant/Artifact/時点再検査と二重配送のEffect限界を検証 |
| **#4198／#1129／#1174** | Guard順序・再入・子Functionの拒否、実Effect fence／Commit unknownの判断。pure Q2の合格に転用しない |
| **#4544／#2831／#4583／#1824** | G/L/B/Studio各レーンの実ArtifactとProduct Consumerを、合流時にだけ同じAttemptの証拠で接続 |
| **#1180／#2514／#1163** | 独立ExpectedとDriver Scenario、exact actual Evidence Packetを既存Ownerで管理する |

**状態と停止線**：この追補は実装用の設計整理であり、Go製品Function実起動・CLI/API二入口のProduct Q2・実DB Effect・EKI/外部Host・Stage1→Stage2 Desktopの新実証は**NOT RUN**。型付きOperationの具体的Go API/CLI引数、SourceからEntry公開を投影する構造、正式Trigger DSLは現行CodeのFit/Gapを経て各Ownerが決める。新しいRunner/TEI専用Host/Permission Engine/Scenario SSOTを導入しない。

## 12. 実装接合の再精査：Capability Resultを再利用し、Entry公開・実Call・実行資格を埋める（2026-11-14）

前節§11は現行`command.Request`と`CommandPlan`の不足辺を示した。追加で現行mainの`internal/semantic/model.go`と`internal/semantic/capabilityinvoke/invocation.go`を確認すると、**Capabilityの単一Output/名前付きOutcomeを区別する既存実装**がある。したがって、純粋Function用の値を`command.Result`に無理に追加する案は採らない。以下は既存契約の適合調査を先に行う実装指示であり、新API/Schema/CLI構文の採用を意味しない。

### 12.1 最初に再利用を検査する既存Capability境界

- `semantic.Capability`は`Inputs []Parameter`、`Output core.CanonicalID`、`Outcomes []Outcome`、`Effect *DataEffect`を持ち、単一結果型と名前付き業務結末を意味上で区別する。**Capabilityが存在するだけではどのHost/Consumerへ公開されるかは決まらない**。
- `semantic/capabilityinvoke.BusinessResult`は`Capability`、`Mode=output|outcome`、`Outcome`、`Payload any`を持つ。`Invoke`は`Adapter`呼出し、Capability identityとResult mode／Outcome名を検査する。ただし`ValidateBusinessResult`は**Output Payloadの具体的な型・NULL/丸め・単位を包括検証するものではない**。Provider本人の識別自己申告、`Payload any`、値600だけでProduct Q2としない。
- `command.Invoker`は対話CommandとData Effect/Transactionの既存Ownerであり、`Inputs map[string]string`を現状の形式として尊重する。`BusinessResult`の`Payload`を`command.Result`の`Outcome`へ偽装しない。Effectful Actionは既存Command/Effect Ownerで今後接続し、P0純粋Functionの新規経路を「全てのActionの実行規則」に先行拡大しない。
- `SelectedServiceCarrierInvoker`は、Host generation/current Service acceptanceを固定したService実装の特例的な実呼出し足場。Go静的合成pure FunctionにはCompositionが実選択した実装への直接の型付きCallを認め、**同一Result契約・実Call同一性を形態別に検査**する。

結論：**①Meaning/Result契約、②公開Entry Binding、③Host実行資格、④実Provider選択、⑤Resultの実型値、の五つは独立した根拠を必要とする**。既存の`capabilityinvoke`をProductの公開・選択・認可・実Callのすべてを持つ新Dispatcherへ変えない。

### 12.2 起動可能性は一個のReadyフラグではない

発見・プレビュー・実行可能・実行済みを単一`ready/ok`に畳まず、既存Source/Composition/Host/Runtimeから**必要なときに読取りで導出**する。専用永続Registryは作らない。

| 必要な判定 | 根拠となるOwnerと観測 | 未充足時の表示と処理 |
| --- | --- | --- |
| 定義が解決できる | Workspace/Kind/ID/Source occurrence、曖昧性・Required Source/Operator | missing/ambiguous/partial/unknown、同名fallback禁止 |
| 意味・型が適合する | Accepted Function/Capability Contract、Output type、Input state、Target fit | unsupported/invalid/not-representable、数値一致のみでPASS不可 |
| Entryとして公開されている | 選択済みApplication Composition/Profileと現在の公開版・Consumer surface | discoverableとpublishedを別表示。非公開時にProvider call0 |
| Artifactと実Providerを選べる | Build/Plugin Lock、対象Target、実Binary/Artifact、実Call route | selectedとincluded/loaded/calledの相違を明示。未選択候補は呼ばない |
| 現在のHostが入場を許す | Hostが確立したPrincipal/Scope/Grant、期間・Resource、対象Revision、期限 | authorizedがunknown/失効なら実Call拒否。PreviewやPinはGrantでない |
| 実結果を検収できる | 実Call Witness、Result bytes/typed payload、独立Expected、Failure/Effect別観測 | exit0/ACKのみならresult unverified。純粋計算とHost I/Oを分離 |

**QualifierはClaimごとに付く**。たとえばEntryはpublished、Artifactはincluded、Grantはunknown、実Callはnot-executedでよい。表記上の部分成功を全起動資格へ昇格しない。公開／現在許可／実呼出しと、履歴の保存／現在の開示許可も別。

### 12.3 最小のProduct APIへ渡す情報と、その更新境界

新しい共通Envelopeを固定する前に、既存`internal/operations`と`capabilityinvoke`の可用な値／Ownerを棚卸しする。追加が必要な場合、**一つの公開Function起動専用の型付きOperation**に限定し、Conceptualな次の項目を欠かさず扱う。これはGo構造体・DSL・Wire schemaの正式提案ではない。

- **Callerからの起動意図**：Qualified Entry Ref、Contract expected revision、typed inputs（`value`／`explicit-null`／`missing`／`unfetched`を区別）、Target/Subjectとexpected revision、必要ならoperation identity/deadline。External actor/role/grantはAuthorityとして受け取らない。
- **Hostだけが解決する値**：current Workspace/Environment/Principal/Scope/Grant、現在公開Entry、選択ProviderとArtifact、実行Profile/Resource policy、実行対象の一意性、消費可能なDisclosure。この値を文字列フィールドの申告に任せない。
- **Providerから帰る値とHostの検査**：既存Result Modeと実Payload、実Call Site/Artifactの観測、Contract Output typeに対する入力・出力検査、Failure種別。Output自体は`nil`／明示NULL／未返却の区別と契約上の期待を保持し、`Payload any`のまま無検査合格にしない。
- **履歴上のID**：Trigger occurrence／Operation／Attempt／実外部ExecutionRef／Effect receiptを混同しない。既存#1130/#1174/#4198のOwnerにある再送・実行履歴へ結び、新たな全Function共通Run Storeを作らない。pure P0では観測できないIDを架空に生成して埋めない。

Prepare時に解決できた契約・対象は**許可トークンではなく候補**である。Source A→B→Aやalias更新で同じ表示名・最終byteになっても旧Prepareを自動承認しない。開始時に実Target/Version/Grantと選択Providerを照合する。長時間実行、Commit直前、子Function呼出しの現在性は各Ownerのfence/leaseに委譲し、短命のPrepared Invocationだけで保証しない。

### 12.4 Process境界の独立Call Witness：直接APIと実CLIを同一試験で偽装しない

**同一ResultのA/B対照**が最初の核心。Call SpyをProvider内部の`ProviderID="B"`自己申告にせず、**Composition/Hostが選択した実装を呼ぶ境界の外側**で観測する。プロセス内テストのin-memory counterだけで、別プロセスの実`tei` CLIが同じProviderを呼んだことにはならない。

- 直接API試験：実Provider A/Bを同じMeaning/Result=600で構成し、Bを選択する。Host-owned outer spyでA=0、B=1と契約・typed outputの一致を確認。B選択/A呼出しの故障注入でFAIL。
- CLI試験：実`cmd/tei`製品バイナリを**subprocessとして起動**。binary digest/argv/exit/stdout/stderrを採り、CLIプロセス内の**実Provider境界**で採った観測と照合。単なる親Go testのcounterやCLIが出した`provider=B`文字列、ReferenceExecutorの一致では不合格。観測用ファイル・Traceを使うなら、そのファイル作用をテスト用Host I/Oとして明示し、Provider実計算のpure保証と混同しない。
- **再現性**：実Go binary build/実行と該当Testを同一exact HEAD・Target・Fixtureで報告し、`go test`の対象が0件・skip・mock-onlyなら不合格。独立Expected=600は#1180/#2514から参照し、Resultや生成AIの出力から正解を生成しない。
- **失敗分類**：Entry未公開、Provider選択不一致、Input invalid、Output shape不正、Result本文欠損、cancel-before-call、timeout-after-callを分ける。純粋Functionの出力欠損を「業務否認Outcome」へ変換しない。Effect unknownは#1174の既存契約へ渡す。

この検証で必要なのは**何が選ばれ、どこが実Callされ、何を返したか**である。Go静的合成に動的Module loadのイベントを要求しない。逆に外部TargetのProcess/Worker ACKをGo静的Call Witnessの代用にもしない。

### 12.5 DSL・Trait・Hook・AI・X-TEA・Desktopの統合条件

- **DSL/Role**（#988/#2620/#4359/#4599）：表層構文やGo生成コードで業務意味を二重定義しない。Output型、decimal精度・丸め、NULL、評価順、Operator版を、受理済みCapability意味から実Providerへ写す。部分的な`*.tei.md` Readerや固定OKF IDは意味受理・実Entry公開の代用にならない。
- **Trait/Plugin**（#3278/#951/#1251/#4601）：Atomic Traitのrequired methodが未実装、実Provider未選択、Targetに表現不可なら`unsupported`。Builder/Generator RoleとStage2 Runtime Provider Roleは別。Stage2の起動に不要なGeneratorや未選択Pluginを勝手に同梱/初期化しない。
- **Hook/Effect**（#1129/#1174/#4198）：`before/after validate/transform/commit/notify`の候補順序は既存Lifecycle Ownerで検証し、GuardをGenerator Hookから迂回しない。pure P0はOS出力・ログ書込み等のHost I/Oを別作用として観測。Trusted Developer Scriptのraw SQL/file/network能力とDelegated Macroの公開能力を混同しない。
- **AI/Studio**（#4515/#3422/#2502）：Inspect→Preview→Run→Observeの利用者導線を同じTyped Operationの投影として設計。Pin維持と資格失効を両立し、AI提案・Preview PASS・Generator Reviewから実行Grantを発行しない。現在Disclosureで秘密・別Workspace・未公開Entryを開示しない。
- **X-TEA移植**（#1124/#1129）：Data ScriptはTable/FieldのLoad/Save/Tx phaseのOwnerへBindし、内部Hookが全て公開Entryへ自動昇格する方式にしない。従来のTableEvaluator/Session等の意味をFacade/Pluginで提供しても、その実Host/DB Effectは別検収。
- **Self-Build**（#2831/#4583/#4601）：全体最優先は**TEIがStudio Desktop Stage2を再構築し、その実Windows Consumerを検査すること**。FunctionレーンのL0は独立先行。合流時には、Stage2実binaryに公開Entry/Runtime Providerが含まれ、実Studio IPC→共通Operation→実ProviderのCall Witnessがあることを確かめる。Draft #4587の既存B0（生成Inspector/実WebView2）のGreenをこのFunction起動成功へ流用しない。

### 12.6 既存計画の最小PR分割と、証拠に応じた停止線

| 作業単位・Owner | 実装時の作業範囲 | 初回に要求すること／後続に残すこと |
| --- | --- | --- |
| **L-A #4495 / #3422** | 既存`Capability`/結果modeと公開Entryの解決を接続し、必要最小の型付きOperationを作る。必要なら既存`capabilityinvoke`を値検査の足場とする | P0に必要な数量・単価・Result形を先に通す。すべての入力状態・全CLI ABIの同時刷新はしない |
| **L-B #4495 / #1251** | Go単一Binaryの選択B・実Call Bと、Product CLI subprocessの同一Operationを観測 | EL-01/04/08/12、独立600、実Call Witness。Reference/外部Service/MockはQ2へ昇格しない |
| **L-C #4495 / #2502 / #2514** | NULL/unfetched、型不一致、Source/Entry/Target/Artifact/Grant失効、子権限を局所負例に追加 | 初回Q2のBlockingにせず、既存Scenario SSOT/Driverで対象ごとに資格化 |
| **T-A #4497 / #1130** | TriggerDefinition→Occurrence→Prepared Invocationのread-only投影、入場再検査、重複配送・期限を既存Ownerへ渡す | Scheduler/Brokerを作らない。実Delivery/Commit/ReceiptはG2/Effectで別 |
| **LB/G/B合流 #4544 / #2831 / #4583 / #1824** | G実生成→B実消費→L実Call→Stage2実Desktop Consumerを、同じAccepted Contractと因果的に結ぶ | レーン別PASSを加算せず、実Artifact引継ぎ・実実装使用・独立Consumer検収を個別に記録 |

**変更による再検証**：World Fingerprint／Model Revision／Artifact Revisionを混同しない。Source、Meaning/Role/Operator、Provider Lock/Toolchain、Entry公開、Host Grant、実Call route、Disclosureのどれが変わったかで、そのClaimに必要な資格だけを再検査する。layout-only変更や無関係Plugin追加で全Buildを無条件にやり直さず、必要な否定依存・未読込・外部参照が不明なら`unknown/partial`を維持。A→B→Aでも旧Authorization/Entry資格は自動復活しない（#2600/#3262/#2514）。

**実施状態**：本節は現行mainの個別Sourceと既存Issue/他レーンのDraftを照合した**docs-only実装計画**。新Go Product Function起動、実`tei` subprocess、型付きOutput/Entry受入、Host/DB/EKI Effect、Stage1→Stage2 Function合流の本節による検証は**NOT RUN**。形式の最終採否・Owner Meaning Acceptanceは既存Issue/ADRで判断する。

## 13. P0-Lを実装可能にする最小の具体的変更範囲（2026-11-14）

現行main `e888bb8f21367b721f0984953530da9627e2634d` の個別Sourceをさらに確認した結果、**結果契約、製品CLI入口、最初の業務意味Fixture**の三箇所に、§11〜12では十分に特定できていなかった不足がある。本節は#4495の実装PRへ直接渡すチェックであり、独立のLaunch仕様／新Issueを増やさない。main更新後は、着手PRのexact HEADで再確認する。

### 13.1 参照Workspace内のCapability実数とP0候補の受理境界

main `e888bb8f...` で`reference/workspace/semantic`配下の6つの`*.tei` Sourceを直接読み、明示`capability`は次の3件と確認した。これは**このReference WorkspaceのSource定義の棚卸し**であり、全TEI Workspaceや全PluginのCapability一覧、個々のMeaningのOwner Acceptance、公開Entryの存在証明ではない。

| 参照WorkspaceのCapability | 宣言された結果 | P0 pureの流用判断 |
| --- | --- | --- |
| `sales.order.submit` | `input order sales.order`、`output sales.order` | 受注確定という業務用途。`Effect`未宣言という構文上の事実だけでpure/no-read/no-side-effectと推定しない。既存`capabilityinvoke`のOutput mode局所試験は維持するが、計算Functionへ無条件転用しない |
| `security.authenticate` | `authenticated/denied`の名前付きOutcome | 認証文脈を持つ契約。Result modeの参考例として利用可、公開業務計算の独立Expectedとは別 |
| `security.authorize` | `allowed/denied`の名前付きOutcome | 認可を扱うSemantic契約であり、**Hostの現在Grant決定の代わりに採用しない**。意味の一致・Effect absence・Host admissionは別根拠 |

同じReference Workspace内には`sales.order_line.quantity`・`unit_price`属性があるが、Generatorの`sales.line-amount`は`testdata/line-amount/contract.json`にのみある**`reference-local`規則**であり、上のCanonical Capability一覧には登場しない。従って、**現時点で確認できるこれらのSourceをそのまま使って「Owner受理済み・明示公開済みのpure line-amount Product Entryがある」とは主張できない**。

**A0の分岐を確定**：①別の実Workspaceに既存のOwner受理済みpure Functionが見つかれば、そのSource occurrenceとContract/Effect/Target/公開面を実検査して採用する、または②`line-amount`等の有限規則をOwnerが通常の意味レビューで明示受理し、Canonical Function・Operator/rounding/NULL/単位/Output/Effectの必要条件と独立Expectedを結び、**さらに別途Entry公開を確認**する。どちらも満たさなければA0は未成立、A1/A2のReference実行でP0 Product Q2を代替しない。採用と公開を自動化するための新承認レイヤーや中央Registryは作らない。

**合否に用いる最小対照**：未公開Functionのcall 0（EL-01）、`line-amount`が`reference-local`のままなら`published`に昇格しない、`Effect`フィールドのnilだけでpureとは宣言しない、`security.authorize`の名前付き業務OutcomeとHost Admissionを混同しない。独立Expectedの正本は#1180/#2514、Function/Entry公開のOwnerは#2502/#4495に維持する。

#### D8の実装資産とProduct起動の分界（#1705・#1637）

さらに`reference/derivation-typed-arithmetic`（#1705はclosed）には、型・単位・通貨を照合して既存`internal/semantic/derivationref.Multiply`による厳密10進演算へ接続し、`RoundExact`で最終結果のみhalf-up/half-even・precisionを検査する**合成Reference**がある。既存testには`2×300=600.00`、`1×1.005`のhalf-up/half-even分岐、kg対piece、JPY/USD、NULLと未取得、精度超過が含まれる。新たな算術Engine・通貨Registry・小数点ライブラリをP0で作らないための重要な再利用資産となる。

ただし`reference/derivation-typed-arithmetic/README.md`は「Canonical仕様、受理済Operator、本番通貨処理ではない」と明記している。`RoundExact`等は**referenceパッケージの検証対象**であり、製品のruntimeがreference fixtureをimportして本番Provider資格を得る構成にはしない。Product Providerの実装では、既存D1の意味契約と`derivationref.Multiply`をFit/Gap検討し、decimal scale/通貨・単位・NULL/OutputのルールはOwnerのAccepted Meaning/既存Operator/Target Contractへ束縛する。参照testのPASSは、業務意味の受理・Operator登録・Stage2実Provider/実CLI結果の検収には昇格しない。

**実装に有効な二経路**：A0のOwner受理を進めながら、A1の技術的な配線・Adapterの局所検査は明示的なsynthetic/reference-only Fixtureで並行してよい。ただし前者の受理済みEntryと後者の合成結果を別Subject/Contract/Attemptのまま足し算してProduct Q2としない。Product合格には、受理済み同一Contract・選択Provider・実Go/CLI起動・出力観測を一つに結ぶ必要がある。

### 13.2 実コード・既存テストから確定できる境界

| 実装／Fixture | 現在確認できること | Product Q2に必要な最小delta |
| --- | --- | --- |
| `internal/semantic/capabilityinvoke/invocation.go` | `ValidateBusinessResult`は単一Outputで`Mode=output`と空Outcomeを確認してreturnする。**`result.Payload`の実型、値や欠落はここで確認しない**。名前付きOutcomeの非nilとは分岐が異なる | 実Entry/HostのOutput契約に従う型・presence・NULL/precision・単位の検査。Generic `capabilityinvoke`へドメイン固有money規則をハードコードせず、既存Meaning/Targetの適合検証へ委譲。nilが適法なTargetもあるので「全単一Outputのnil禁止」を無条件導入しない |
| `cmd/tei/cli_commands.go` | `acceptedCommands`には通常の公開Functionを起動する製品Verbがない。Referenceの`view`等はこの不足の代用ではない | **製品Typed Operationが先**。その後、CLIを薄いAdapterとして一入口追加する。CLIの正式名・引数・Wire versionは既存CAPI-4（#3422）とCLI互換Ownerが採用してから確定。未公開Entryを引数で推測して実行しない |
| `cmd/tei/cli_commands_test.go` | `TestAcceptedCommandsMatchDispatch`が実Dispatchとコマンド一覧をASTで比較し、`TestUnknownCommandRejectionIgnoresFlags`が実`tei` subprocessの未知Verbを検査する | 新しいCLI入口を既存一覧・実Dispatch・Help・回帰テストへ**同時に**接続。単なる`acceptedCommands`追加、またはヘルプ表示だけでProduct起動としない |
| `internal/semantic/capabilityinvoke/invocation_test.go` | 既存`sales.order.submit`の単一Output mode検証と、cancel-before-dispatchのAdapter call0、実行失敗をOutcomeへ変換しない局所テストがある | 既存テストの契約は保持。`sales.order.submit`を**pure計算の受理済みFixtureに読み替えない**。Product公開Entry/Host Grant/実Provider/CLI subprocessの試験を別に足す |
| `tools/reference-generator-selection/testdata/line-amount/contract.json`と`fixtures.json` | `sales.line-amount`は**`status=reference-local`**。属性`sales.order_line.quantity`、`unit_price`、出力`std.money`はWorkspace意味に参照するが、数量×単価の**複合規則そのものはCanonical受理済みではない**。正例`2x300`は`600.00 JPY`（DECIMAL(8,2), half-up） | 生成器Referenceの結果をProductのAccepted Meaningへ**自動昇格しない**。最初のP0純粋Functionに適した既存Accepted契約を探すか、通常のOwnerレビューで小さな計算規則を受理してからEntryを公開する。後者のときも元Fixtureは独立比較入力の候補であって意味正本ではない |

### 13.3 最初の実装PRの赤→緑を、三つの責務に絞る

**PR-A0：意味と公開対象の確定（#4495／#2502／Meaning Owner）**。上記13.1の実Capability棚卸しから、**Ownerが受理したpure意味・必要Read/Effectの分類・Output型・NULL/丸め/単位・Target適合**を一件確定する。候補が`reference-local`だけならそれをIssueへ報告し、Meaningの通常レビュー/受理とEntryの明示公開を別々に確認するまで`published`へ進めない。出典Source occurrence／Contract revisionと、選択済みCompositionの明示Entry公開（非公開時call=0）を局所Testで確かめる。UI Function Catalog/静的`command`と混同しない。

**PR-A1：共通Product Operationと実Go Provider（#4495／#951／#1251／#3422）**。既存`Capability`と`capabilityinvoke`のResult modeを利用し、Hostが構成したTrusted Contextと現在Selectionから選択したGo実装へDispatchする。計算を実装する場合は既存D1の`derivationref.Multiply`と#1705の型付きD8 Referenceを再利用可能な足場として評価し、**reference-only実装のimport/テスト成功だけで採用済みOperator・製品Providerだと主張しない**。typed Inputの欠落/明示NULL/未取得を失わず検証し、実Outputは値・型・presenceをMeaningの必要条件に従って照合する。A/Bが同じ`600.00 JPY`を返しても、B選択/A実Callを外側WitnessでFAILにする。全Target共通Runner、第二Provider Registry、汎用`Result any`の無検査透過は採らない。

**PR-A2：実製品CLI二入口（#4495／#3422）**。採用済みの正式CLI起動面を`acceptedCommands`／main Dispatch／Help／既存コマンド回帰と一緒に接続。CLIがProduct Operationへ直接変換し、ReferenceExecutorや別独自計算実装を経由しないことを検証。`go build`した**別プロセスの実`tei`**のbinary/argv/exit/Result bodyと、**そのプロセス内のProvider境界**に由来する実Call Evidenceを確認する。Go API内のcounterやCLIの`provider=B`自己申告だけで入口同値を主張しない。Transport formatと契約上のResultを復号後に比較し、既存CLI JSON v0の無断変更を避ける。

この3分割は**同一#4495の小PR分割案**であって、新しい定常Gateや新規Ownerの発行ではない。PR-A0は公開対象が実際に受理されるまで未完了、PR-A1/A2は別FixtureのReference成功を合算してProduct Q2へ昇格させない。Goテスト／本番CLI未実行の段階で全工程をPASSにしない。

### 13.4 既存Fixtureを使っても誤判定できる反例

| 一因子対照 | 許される意味判定 | 現状の検査を流用する際の注意 |
| --- | --- | --- |
| `2x300` と`half-up-tie` | `600.00 JPY`、`1.01 JPY`を**受理済みの同じ規則**に基づき独立比較 | Generatorの`reference-local` Fixture自体は業務規則受理でない。単なる`600`出力一致も精度・通貨の比較を欠く |
| `missing-quantity`と`null-unit-price` | 元入力は欠落と明示NULLとして区別し、業務規則が両方を`missing`に写すか否かを受理済み契約から判定 | 既存Generator fixtureは**どちらも出力state=`missing`**なので、結果値だけでは入力での区別保持を証明できない。Typed Operationの入口で別途検証する |
| 単一Output modeだが`Payload=nil`／本文欠損 | 明示NULL可能性と未返却を混同せず、対象Output Contractで適合/拒否を決める。Result body未取得でEL-12は不合格 | 既存`ValidateBusinessResult`はOutput branchでPayload presenceを検査しない。いきなり全Capabilityへnil禁止を導入しない |
| `B selected/A invoked`、値・型・Result bodyが同一 | selected/actualの不一致でFAIL | Providerの自己申告、結果の等値、Link済みArtifact名は独立Call Witnessでない |
| 実CLIは未知Verbを正しくexit2で拒否 | 既存CLI文法の局所合格にとどめる | 新しいEntry呼出し/実ProviderのP0証拠に流用しない |

**最小受入票**：`exact HEAD / Accepted Meaning（reference-localなら未受理）/ Workspace・Source occurrence / published Entry version / typed input states / selected Provider＋実Call Site witness / actual Product CLI binary＋argv / actual Result body＋schema＋Failure / 既存Independent Expected参照 / PASS|FAIL|NOT RUN|unsupported`。実Call・Result本文と現在Host権限の実証がない項目を同じ「成功」に束ねない。秘密／Host内パスやPrincipalの詳細をPublic Receiptへ複写しない。

### 13.5 他レーンに追加するのは合流条件だけ

- **Generator #4544**：既存の`reference-local` line-amountを標準Generator比較の入力として保つ。将来同じAccepted Ruleへ接合したときだけMeaning/Output/Target/Actual Providerの一因子照合を行う。今はLの第一Hard Gateにしない。
- **DSL/Trait #988/#3278**：入力型・Output精度・欠落・実Providerの必須Methodを、表層構文や未採用Traitで自動補完しない。Target不対応はunsupported。
- **Trigger #4497**：Manual/Schedule/Event/Batchは公開Entryと必要InputをPrepared Invocationへ写すが、queued時のpreviewやActor文字列がstart時のHost Grantではない。結果本文取得と実Effectは別。
- **Studio Self-Build #2831/#4583**：全体最優先のB1→B2→B3を継続。Stage2実binaryで実Provider Dispatchを観測した時点だけ、LのFunction起動と結合成功を主張する。Build-time Generator RoleとRuntime Provider Roleを混同しない（#4601）。
- **X-TEA/SHO/SUI/AI**：Data Script/Hookの内部実行を公開Entryへ無条件昇格せず、Modeler/Composer/Canvasからの呼出しは現在Disclosure/Host Contextを経た共通Product Operationへ接続する。公開・受理・実行をAIやUI Pinだけで付与しない。

**現時点の資格**：この§13はmain`e888bb8f...`の個別Sourceと既存Reference契約を静的に照合した計画・反例の追補。PR #4618はDraft、§13による新Go Test、Product CLI、Provider/Host/DB/EKI実行、Stage2 Desktop Function起動はすべて**NOT RUN**。正式CLI構文・公開Entry schema・Canonical line-amount意味採用は**未決**。新Run Engine、Permission Issuer、第二正本を追加しない。

## 14. Studio Web/Desktop・Go WASMとの起動境界：共有するのは契約、権限と実CallはHostへ（2026-11-14）

2026-11-14のStudio Web版・Desktop版、Go WASM共通状態管理、YIC Harness/TAI Activity、Plugin/BuildIntentを巡る他レーンの設計を、現行main Sourceの実情に照合した追補。**Web/Desktopを別の業務実行実装に分けない**一方、UI race suppressionと認可・実Runを混同しない。本節は既存#4495/#3422/#4515/#4583/#2502への引渡しであり、Script Launch P0-LにWeb完成・WASM導入・全Harness統合の新Hard Gateを置かない。

### 14.1 実在するStudio境界と公開Webの安全性を区別

- `reference/tei-studio-workbench/main.ts`は共通TypeScript Workbenchを組み、`cmd/tei-studio/assets/client.mjs`の`createReadOnlyClient`というHost-neutralな呼出しPortを利用する。PortがWailsの`main.StudioBridge.*`を呼ぶという事実は、同一のProduct Operation/Current Grantが検証済みであることを意味しない。
- `cmd/tei-studio/main.go`はWails v3 `StudioBridge`を公開し、`ServerOptions.Host="127.0.0.1"`を使う。さらに`WAILS_SERVER_HOST`が未設定または**厳密に`127.0.0.1`**でなければ起動を拒否する。READMEのServer Build手順は**単一利用者・ローカル参照PoC**。一般公開Webに必要な実Session/Workspace分離・AuthN/Z・Origin/CSRF/Disclosureの証拠ではない。
- 現行`StudioBridge`と`assets/client.mjs`には`ExecuteCommand`／`ExecuteCommandWithPolicy`／`ExecuteCommandWithReferenceStore`という参照Commandの実行入口もある。Host実装`internal/studiohost/command.go`の`CommandRunValue`はReference結果で、`ReferenceAuthorizer`および`MemoryUnitOfWork`等による`persisted=false/durability=none`を明示する。**`ReadOnly`というHost型名や`createReadOnlyClient`という名前から「全methodに無作用／本番権限あり」を推論しない**。Caller指定`allowed`をHostの現在Grantに昇格させない。
- Wails v3の公式Server Buildは`server`タグのGo HTTPサーバーとしてService Bindingを使える一方、Desktop固有Window/Tray/Native Dialogは使えない。Web/Nativeで**共有可能なのはService/API契約とWorkbenchのUI Source**、固有なのはProcess/Transport/OS permission/Sessionと判断する（公式: https://v3.wails.io/guides/server-build/）。Server Buildを採る場合も既存ループバックPoCを無検証に`0.0.0.0`で公開しない。

### 14.2 共通にする契約と、共有しない実行状態

| 層／対象 | 共通にできる・既存Owner | 共通化してはいけないもの |
| --- | --- | --- |
| **Workbench UI** | Entry候補、Source/Subject Pin、入力Form、Preview・実行意思・結果/Failureの投影。TypeScriptのPort/Adapter | UI選択や`ready`、過去のPreview、AI提案によるPermission/Meaningの採用 |
| **Pure Model/Projection** | Goの小さな純粋関数の`input/contract/revision/output/failure`、同じFixture/Expected。Go/WASMへの限定コンパイル候補 | Browserに付与するHost Grant、DB/Secret、永続Store、Provider Runtime全体。Go`internal/operations`のTransport-free依存試験に`syscall/js`/Wailsを注入しない |
| **Product Application Operation** | 一件の公開Entryに対する型付きInput、Contract期待版、Source/Target、意味Outcome、Failure。#4495/#3422 | CLI/Studio/Web/WASM別々の意味判定、ReferenceExecutorを無告知Productへfallbackする経路 |
| **Host/Runtime** | 選択済みProvider・Artifact・現在Scope/Grant/Resource・同一Attemptの実Call Evidence。既存Contract/Plugin/Permission owner | JS Callerが申告した`actor/role/allowed`を権限正本にする経路、Browser local cacheのSnapshotをDispatch資格にする経路 |
| **Activity/Session/Run** | Goal/TAI ActivityとProduct Operation/Attemptの相互参照、失敗/不明/取消/観測の判定票 | Harness Session ID、Browser Tab ID、Task ACK、Transport成功をCommit/Result body/Effect観測に昇格させること |

**Go WASMは現段階では候補**。すでにHost側にある型付きOperationや`semantic/capabilityinvoke`をBrowserへ丸ごと移す義務はない。最初はSource未変更のread-only検証／projection／差分計算から、(a) Go native/Server、(b) browser Go/WASM、(c)現TypeScriptという同じ合成Fixtureを比較し、**初期ロードbyte・初回表示・warm再評価・メモリ・結果同値・未知状態・依存サイズ／ビルド再現性**を実測して採否を決める。Go公式WebAssembly案内は`GOOS=js GOARCH=wasm`とRuntime支援JSのGoバージョン整合を必要とする（https://go.dev/wiki/WebAssembly）。パフォーマンス優位を未測定の前提にしない。WebAssembly EngineやWASI外部HostをScript Launchの新しい標準Hostとして追加しない。

### 14.3 応答の世代管理は取消／再送の保証ではない

`reference/tei-studio-workbench/responses.ts`の`createResponseScope`は`context` epoch・lane sequence・disposeで**旧成功／旧失敗を描画しない**。既存`responses.workspace-switch.test.mjs`はWorkspace A→B→A・同Subjectでも旧A応答を描画しない対照を含む。**ここにはHost側Context取消、実Providerの停止、すでに生じたEffectのRollback、OperationIDの冪等制御がない**。UIが`run("inspection")`を無効化してもProductの`Run`を取消したと見なさない。

公開Entryの遷移では、共通APIが以下を区別して返す／再照会可能にすることを既存ownerに要求する。新共通`Run`テーブルを要求する意味ではない。

1. **Preview**：Version/Subject/Capability/Provider候補の検査結果。`executionPermission=false`を基本とし、現在Grant/公開状態はAdmitで再解決。
2. **Admit/Start**：Host実Contextから対象・現在Grant・選択Provider/Artifactを取得／再検査。Workspace/Entry/Source/Grant/Target driftなら実Providerへ0回呼出しの拒否。クライアントのPin/Clock/Role文字列では判断しない。
3. **Dispatched**：実Providerへ渡されたことと処理結果の確定は別。Reader/Callerがcancel・timeout・通信断になった場合、開始済みEffectがないとは断定しない。
4. **Observed/Disclosed**：Result payload、Failure、実Artifact/Provider witness、Commit/Effect（あるときだけ）を既存Observerで確認し、現在のDisclosureを再確認して表示・配信する。Task ACK、CLI exit 0、WebSocket更新だけでBusinessVerifiedにしない。
5. **Resume**：YIC/外部Harness Session/TAI Activityが再開しても、保存Goal・Task Delivery・Product Operationは別Identity。過去のPrepared Invocationや古いGrant、前セッションが作ったProposalを**無審査Dispatchしない**。protected effectが不明なら既存OwnerのReceipt照会／人間判断へ渡す（#1130/#1174）。黙ったlocal fallbackは禁止。

### 14.4 必要な圧力試験は既存Ownerに配分する（新Test SSOTを作らない）

| ID | 独立Expected（実行できたものだけPASS） | 最初のOwner |
| --- | --- | --- |
| **WCL-01** | A→B→A切替の旧Success/FailureはUI描画0。**旧Host処理が取消済みというClaimはしない** | #4515／既存responses tests |
| **WCL-02** | Preview時Grant有効→Dispatch直前失効。Go共通OperationでProvider call0。Desktop/Server/WASMのUIは拒否を同じ意味で投影 | #4495 EL-07／#3422 T08 |
| **WCL-03** | 別Session/別Workspaceの同名Entry／同じWorld FP。Remote Callerの`actor/allowed/workspaceID`で横断不可。未公開・未許可Originで実Host call0 | #3422 T08/T12／#4515 |
| **WCL-04** | StudioのReference `ExecuteCommand`が`committed=true`を返しても`persisted=false/durability=none`のまま。Product/DB writeのPASSへ昇格不可 | #1251／#4495／#1174 |
| **WCL-05** | Go/WASM側Previewが`ready`、Host側Source/Operator/Entry/Artifact版はstale。Hostは再検査し拒否、Browser cache/Previewで昇格しない | #3422／#4495／#2600 |
| **WCL-06** | 実Product CLI→Desktop IPC→Web Serverは同じContract/Owner/Providerを呼ぶ。各入口の実Transport・実Context／Call Siteを個別に採取。HTTP/BrowserやWebView未実行ならNOT RUN | #1158/#3421/#4495 |
| **WCL-07** | Dispatch後にWebSocket/Tab/外部Harness Session切断。UI suppressだけで二重再送せず、Outcome/Effect unknownは既存Receiptを照会 | #1130/#1174/#3422 |
| **WCL-08** | Stage1 BuildIntent選択Builderと実子Digest一致でも、**Stage2 Runtime Provider/Entry収録と実起動は未実証**。Generated Desktopの実Consumerから別Witnessを採る | #4583／#2831／#4495 |

WCL-01は既存UIテストの再利用を優先。WCL-02〜07は、Go直接API／実CLI→Desktop IPC→Web Serverと段階を踏み、WASM導入を前提にしない。既存#1180/#2514で独立Expectedを維持し、製品E2Eとsynthetic Referenceを混ぜない。

### 14.5 BuildIntentの進展をScript Launchへ「原則」としてのみ反映

2026-11-14時点のDraft [#4623](https://github.com/hat47x/tei-platform/pull/4623) HEAD `f1e219a25976946bcc8a19ef57f5490333ec8a84` では、`tei self-build -bind-resolved-builder`が既存`BuildIntent.Resolve`で選んだBuilder digestを、実Child executableの**起動前SHA照合**に結び、Selected B／Actual Aの負例を拒否する限定経路を実装。PR説明では当該HEADのCI 8系統成功と報告されている。ただし**Draft未merge、Plugin主体のBuildPlan、Caller供給CatalogのMeaning/Authorityは未証明**で、OS LoaderのTOCTOUとN0〜N3の実BuildIntent駆動、Stage1→Stage2 Desktopは依然未成立。

**Script Launchに移すのは、Resolve選択→実Caller/Provider→実Resultの同一Attemptでの照合パターンだけ**。BuildIntent Builder DigestをそのままFunction Entryの実行資格やHost Grantへ使い回さない。静的Go Providerには動的Loadのイベントを求めず、Artifact linked memberとHost-owned actual call witnessで独立検査する。Plugin/BuilderとFunction/Entry/Resultの実装を単一万能Runnerに統合しない。

### 14.6 段階採用・検収と現在の証拠上限

- **L0/P0 #4495**：先行§13のA0（意味受理・公開）→A1（typed Operation／実Go Provider）→A2（実CLI subprocess）。Wails/Web/WASMなしで成立可能。Host Current Grant・Effectは別資格を維持。
- **Workbench先行 #4515/#1824**：現行read-only UI/Pin/response epochに、候補Entry/Failure/Resultの**read-only Projection**を必要分だけ追加。保存・承認・実Dispatchボタンを本節だけで増やさない。
- **Desktop/Web接続 #1158/#3421/#3422**：既存Go Product Operationを共通Wails Bridge Portに接続する。Web Serverは当面loopback PoCとし、一般公開・マルチテナントは別AuthN/Z・Origin/Session分離と実Browser実行を検収してから判断。WebとDesktopのUI間で重複したビジネスロジックを置かない。
- **WASM選抜（候補）**：小さなpure Client Projectionの同一Fixture／Target／Operation shape／browser実測を比較して採否を決める。Go WASM clientがHost Runtime/Permissionを代替する案は採らない。
- **B/G/L合流 #4583/#4544**：Stage2に必要なRuntime Providerの包含・実Callを別に検収。Generatorがbuild時に必要なことを理由にStage2へ同梱しない（#4601）。B0／BuilderPin GreenでDesktop Product FunctionをPASSにしない。

**状態**：この§14はmain Source、Issue、Draft #4623と公式公開ドキュメントの静的照合による**設計・検収更新**。新しいGo Product Function/Wails Server public deployment/Go WASM同値・性能/実CLI・Stage2 Functionの実走は**NOT RUN**。本節は正式CLI/Entry JSON/Go WASMモジュール仕様、Wails Server公開認可方式、Owner Meaning Acceptanceの採用ではない。既存PR #4618はDraftのまま。

## 15. 実PostgreSQL Readを再利用した最短Product接合とCLI衝突回避（2026-11-14）

前節§13は最初の**pure** Functionについて、現Reference WorkspaceのCanonical CapabilityとGeneratorのreference-local計算契約を区別した。並行する#2586（単一Function Data Context）では、別の重要な実装が既に**main統合**済みである。ここを「まだ実Providerが存在しない」と扱うと再実装と実装順位の誤りを生む。main `e888bb8f21367b721f0984953530da9627e2634d`で現コードを再確認した。

### 15.1 成立済みのReadと、未成立の公開Entryを分ける

[merged PR #4539](https://github.com/hat47x/tei-platform/pull/4539)は`order_entry.recent_orders`で既存のBrowse Pattern→Query→Environment上の一意なDB instance→実PostgreSQL Executor→Rowset→`functioncontext.Context`→**専用参照CLI**（`tools/reference-browse-read`）を通し、使い捨てPG16で実行した。現mainの主なSourceは次の通り。

| 既存Source／契約 | 実際にあるもの | Productに追加で必要なもの |
| --- | --- | --- |
| `reference/workspace/applications/order-entry/patterns/recent-orders.tei` | `pattern ... browse { data sales.order; query order_entry.recent_orders }` | **Browse Pattern ID≠公開Function Entry ID**。Function/Entryとして公開するならOwner Meaning/Composition/Target/Accessの別判定 |
| `reference/workspace/applications/order-entry/queries/recent_orders.tei` | logical datasource `sales`、PostgreSQL native SQL、5列mapping | `:from`は既存Queryの`input`宣言にない。参照ツールの明示typed flagだけで正式Function input schemaを補完しない |
| `internal/driver/browse_query_environment.go` | Environment/Definition/Provider/Instance/Registryを照合し、欠落・不一致ならExecutor call0。Executorへ渡したQuery.Sourceのdigestを記録 | Hostが選んだ**実Connectionと申告Instanceの同一性はhost-asserted**。Executor自己申告・Query bytes digestだけでTrusted Connection/Grant・全Source Revisionを認定しない |
| `internal/functioncontext/functioncontext.go` | 1実ReadのRowset/Result Contextを一時投影。NULL・mapped column・raw duplicate・time rendering・受領に必要なUnknownを区別 | `sourceRevision=unknown`、`coverage=unestablished`、`emptyJustified=false`、結合Identity推測なし。0行/RLS不可視を「業務集合が空」と断定せず、Outputの開示と鮮度は別 |
| `tools/reference-browse-read/main.go` | `-confirm-isolated`で使い捨てDBを確認、DSNは命名された環境変数から参照、明示`name=type:value`、結果をJSONで取得する参照Consumer | **通常の`cmd/tei`製品CLIでない**。これを`internal/operations`からimportしない（`operations/dependency_test.go`は`tei/tools/`等の逆依存を禁止）。接続やCredentialをCallerの任意申告に依存させない |

**判定を二レーンに固定**：
- **L-P（pure Function Product Entry、#4495）**：§13のA0 Owner受理/明示公開→A1 Product Operation＋実Go Provider→A2通常`tei` subprocess。Generatorの`sales.line-amount`（reference-local）やD8 syntheticだけでProduct合格にしない。L-RのPG read結果でL-Pのpure証明を代替しない。
- **L-R（実Read Function Data Context、#2586）**：すでに成立したPG read／Env binding／Contextへ、必要なInput Meaning/Target/Current Grant、**通常製品Consumer**、独立Native/Studio Consumerを順次足す。DB readという外部作用はpure Functionと別。L-PのA0/A1/A2をL-Rに重複実装しない。Function Context名があっても`Query/Pattern`を未受理の公開Entryへ昇格しない。

### 15.2 L-Rに残る実装を四つの小さな接合に分ける

| 作業単位 | 既存Owner、最小の作業、完了条件 |
| --- | --- |
| **LR-A Meaning/Input** | #2586/#2506/#2387。既存Queryの`:from`の型・必須性・NULL・時点・Targetでの意味を、Owner受理済みContractへ束縛する。参照ツールの`declaredByQuery=false`をOutputから消して適合偽装しない。Source occurrence・実Source byte・Query revisionの現在性が不明ならunknown |
| **LR-B Typed Product Read** | #2586/#3422/#951。現在Host ContextでEnvironment/DB providerと実実行先を選択、実PG rowset→既存`functioncontext.From`へ流す薄いOperation Adapter。Reference CLIで使われる`tools/internal/postgresdb`に逆依存せず既存Runtime ProviderへFit。DB接続同一性がhost-assertedならその資格上限を残す |
| **LR-C 実Consumer** | #2586/#3420/#3421。通常`tei` CLI subprocessと独立Desktop Native/Studio Consumerで、同じQuery/Environment/Subjectと一実ReadのOutput/Failureを受領。**異なる読み取りAttemptはDB Snapshot/visible rowset同値を無条件に期待しない**。独立Consumerへ同じContext/同じfixed fixtureを配信した場合と、両ConsumerがそれぞれDB実Readした場合を別試験として表示 |
| **LR-D Current Authority/Disclosure** | #3422/#1174/#2516/#3421。HostでPrincipal/Workspace/Scope/Grant/Query access、Result column/row disclosureを入場時と送出時に別検証。Origin/Session/ブラウザーevent購読範囲を強制し、Session違いの応答や全接続broadcastによる漏洩を拒否。Read-only＝全行取得/全件可視/公開Web認可済みではない |

LR-A〜Dは全直列Hard Gateではない。LR-Aの受理待ち中は、LR-Bの合成Fixtureで`Environment mismatch call0`等の配線/拒否を検査可能。ただし未受理Contextと実DB read／Owner受理済み公開Entryの結果を違うHEAD/Attemptから足してQ2にしない。Stage2 Studioセルフビルドは最優先で並走させる。

### 15.3 製品CLIの改修は並行Draft #4625と同一変更面を共有する

[Draft #4625](https://github.com/hat47x/tei-platform/pull/4625)はREA Evidenceの**保存済みローカルファイル読取**を、mainの既存`operations.ExternalCandidates`へ薄くつなぐ`tei external-candidates`入口を実装中。現在の差分は`cmd/tei/main.go`、`cli_commands.go`、`cli_contract.go`と専用Go testを変更する。**Script LaunchのA2/LR-Cも同じCLI横断ファイルを変更する**ため、二つのDraftに同じHelp/Catalog/dispatch変更を別々に重複実装しない。

- 適用順は`main最新HEAD→既存PR #4625の適格性・統合状態確認→A2/LR-Cの最新基底で再設計→既存CLIのAST dispatch/help/catalog/subprocess回帰＋各入口の正負テスト`。#4625のmergeをL-P/L-Rの**技術的なHard Gateにしない**。必要なら別Branchで専用Adapter部分のみ先行し、重なるCLIファイルの統合は単一Ownerで実施する。
- #4625の`-evidence-path`は**ローカル・保存済みEvidence専用**。任意PathをRemote Studio/MCP/Webへ運べる先例にしない。L-RのDB接続・DSNもBrowserやCLIの未検証Principalが自由に指定できるProvider/Permissionへ昇格しない。REAファイル読取、PG Query読取、pure FunctionのDomain適合・対象Scopeはそれぞれ異なる。
- CLIが報告する`ok`、exit0、JSON Envelopeだけで選択済みProviderのactual entry、型付きResult body、Host Scope、DB visibility/coverageを証明しない。既存`TestAcceptedCommandsMatchDispatch`・`TestUnknownCommandRejectionIgnoresFlags`を維持し、CLI拡張に必要なHelp/JSON/Failure Code・禁じたFlagを別途検査。

### 15.4 複数Consumerの独立Expected／最初に止める負例

| 受入ID | 一因子の変更と必要判定 | Owner |
| --- | --- | --- |
| **SLR-01** | 同じQuery/Pattern/SourceでもEnvironmentのDB instance/Providerが不一致→**Executor実Call0**。Registry/申告Providerだけで実接続先が証明済みとしない | #2586 |
| **SLR-02** | `:from` typed runtime値はあるがQuery入力宣言が無い→**Function Entry input受理は未成立**。不足宣言を自動推論しない | #2586/#2506 |
| **SLR-03** | 0行／RLSで2/3件だけ可視／mask view NULL／Duplicate Row→結果を取得できても`coverage=unestablished`、`emptyJustified=false`とNullOrigin不明を保持 | #2586/#1127/#2514 |
| **SLR-04** | Product CLIの実ProcessとStudio実IPC。前者がReferenceで直接計算/Read、後者が別Providerを呼ぶ→同一Contract/Selection／Actual Callに不整合ならFAIL。Result同値だけで不可 | #4495/#3421/#1251 |
| **SLR-05** | Local-only `-evidence-path`を別Workspace/別SessionからRemote引数として送信→Hostが任意Pathを読まず拒否。内部Path/DSN/Failure messageの開示0 | #3421/#3394/#2516 |
| **SLR-06** | Web ServerでPrincipal A/Workspace Aの`Rowset/Result`通知が、B/別Tabへbroadcast配信される→秘密Payload受領0。Tab IDは現在Principal/Workspace Grantではない | #3421/#4515 |
| **SLR-07** | Source A→B→Aで同bytesの再読込や、同一Queryの別DB結果がたまたま一致→旧Host Grant/Source Revisionや別AttemptのIdentityを自動再利用しない | #2600/#2586/#3422 |

**再利用する本来の正本**：#1180/#2514の独立Expected、#1158/ADR-0048の共通Application API、#2586のFunction Data Context、#951のProvider Selection、#1174のEffect/Grant、#3421のWeb Host、#4583のStage2 Build。新Reader/SQL Engine/Runner/Provider Registry/Doc Schema/Test SSOT/認可Coreを設けない。

**証拠上限（2026-11-14）**：PR #4539はmain統合済みで既存PG16 readとReference CLIの実験を報告。#4625はDraftで通常`tei`のREAローカルReadのみ候補。新規のL-P公開Function Product CLI、L-Rの通常`tei`製品PG Read、二Consumer/Host Grant/多利用者Web/Stage2実Product Functionは**この追補ではNOT RUN**。A0のOwner Acceptance、LR-Aの入力Contract、LR-DのWeb認可・開示は未受理／未実証のまま残す。

## 16. 起動前Result契約のFail-Closed：実コード差分をP0-A1へ引き渡す（2026-11-14）

前節§13〜15はP0のA0（Meaning/Entry）とA1（型付きOperation/Provider）とA2（通常製品CLI）を並列の検証レーンへ分けた。今回、A1の中で**Ownerの受理待ちなしに変更でき、しかも潜在的なEffect前に必要な境界**を実コードへ実装した。

### 16.1 現行mainで見つかった欠落と最小修正

修正前main `e888bb8f...` の `internal/semantic/capabilityinvoke/invocation.go` は、実Adapterを先に呼び、その後で `ValidateBusinessResult` を実行する。元コードは出力契約のないCapabilityを拒否するが、**拒否前にAdapterへ到達する**。またOutputとnamed Outcomesの矛盾は、Output分岐の優先により結果検査から見逃せる。これは*不正なContractがEffectful Providerへ伝わらない*というP0の前提に反する。公開Entry/現在Grant/Business Meaningの検査をここで実装する必要はない。

[main統合済みPR #4629](https://github.com/hat47x/tei-platform/pull/4629) は既存 `capabilityinvoke.Invoke` に `validateResultContract` を**Adapter実呼出し前**へ配置し、直接 `ValidateBusinessResult` の利用でも同じ検査を行う。拒否するのは空Capability identity、Resultなし、single Output＋named Outcomesの両立、Outcome name/payload型参照欠落、duplicate outcome名。これらを一件ずつ壊したSynthetic testでAdapter call0を検証する。すでに正しいnamed Outcome／single Output／pre-dispatch cancellationは既存testで保護する。

**あえて固定しない条件**：`BusinessResult.Payload==nil`を汎用的に禁止しない（Nullable/未取得／Missingの業務意味はAccepted Type/Target/Adapter側）。Outcome中の`Payload`の値shapeやInputの型／単位・Owner意味、Entry公開、Provider選択、Host Grantを`validateResultContract`が判断したとみなさない。これらはA0/A1後段とEL-01/04/08/12に残す。

### 16.2 出来たことの合否票は「構造検査」と「製品実行」を分ける

| チェック | 新実装で主張できること | 未達のまま残ること |
| --- | --- | --- |
| **RC-01 malformed declaration** | 上記6種類の不正result contractで`Invoke`が`Adapter.Invoke`へ入らないことをGo testで判定可能 | 未公開Entryでもcall0となるEL-01の全体判定 |
| **RC-02 standalone validation** | `ValidateBusinessResult`単独でも矛盾するResult契約を拒否 | Accepted Meaning/Nullable Output/Output値構造の判定 |
| **RC-03 unaffected paths** | Authenticated/Denied、single Output、Context cancelなど既存局所契約の非退行 | 実Go selected Providerのactual linked member、Host Current Grant/Effect |
| **RC-04 build/consumer** | コードは`internal/semantic/capabilityinvoke` 2ファイルだけ。新CLI・新Provider・新Registryはなし | L-P正式Function/実`tei` CLI subprocess／Studio IPC／Web/WASM／Stage2 Product Function |

本実装は**A1内の部分実装**であってA0 Owner受理やEL-01公開Entry資格を代替せず、L-RのPostgreSQL Readや#4623/#4624のBuildIntent Validatorとも結合しない。#4625のCLIファイルとは非重複。実装・試験・統合結果は[merged #4629](https://github.com/hat47x/tei-platform/pull/4629)へ記録し、§16には到達範囲のみ反映する。

### 16.3 BuildIntentの実装と共有するのは三段の検証順序

別レーンの[Draft #4624](https://github.com/hat47x/tei-platform/pull/4624)は、BuildIntent Resolverが宣言と違うSource/Builder/依存物を返す誤受理を、**Resolver受理段階**で拒否するGo実装修正を提出している。一方[Draft #4623](https://github.com/hat47x/tei-platform/pull/4623)は選択Builder digestと実Child imageを**起動前**に照合する。Script Launchで同じ仕組みを新Resolver/Runnerとして取り込むのではなく、次の順序を**独立Owner間の観測様式**として共有する。

1. **構造のpreflight**（#4629）：Result契約の矛盾・欠落があればAdapter call0。これはSourceの受理やEntryの公開を意味しない。
2. **選択・現在資格**（#951/#1016/#3422）：公開Entry、Owner受理、入力版、選択Provider/Artifact、Host Current Grantを実Dispatch直前に固定・照合。B selected→A actualを拒否。#4624のBuilder契約チェックをFunction資格と混同しない。
3. **実Invoke・実Result・開示**（#4495/#1174）：実CallのProvider witness、結果Payload/NULL/型、実Effect（ある場合だけ）、独立Consumerを観測。Providerが不正Resultを返す時点で副作用が起きている可能性があり、結果検証失敗をRollbackと主張しない。

この三段は共通のAPI/Receipt/Independent Expectedの**比較視点**であって、Product Build、Function、DB Providerへ万能実行Engineを要求しない。CLIやStudioの表示だけでどれか一段を省略しない。

**統合実績（2026-11-14）**：[PR #4629](https://github.com/hat47x/tei-platform/pull/4629) のexact HEAD `00ea85234720db01a06279fd87e2c72cf1001605`で、GitHub Actions **9/9 completed/success**（[Repository Health](https://github.com/hat47x/tei-platform/actions/runs/43545545189)を含む）。変更2ファイル、追加Go回帰・既存テスト、最新mainとの競合なしを照合して **squash commit [`76b4d29a`](https://github.com/hat47x/tei-platform/commit/76b4d29a3e482f4f8729344fe423b9eaa9c7b548)でmain統合済み**。§16のRC-01〜03はその限定検査範囲でコード実装／CIの証拠があるが、RC-04の公開Entry・選択済み実Provider・Host Grant・製品CLI・二Consumerは依然NOT RUN。#4618自身はdocs-only Draftのまま変更開始時点の状態を保持する。

## 17. #4629 main統合後のProduct起動最短実装・判定境界（2026-11-14）

**現在得た不変条件**：不正なResult契約→実Adapter呼出し0はmainの`semantic/capabilityinvoke.Invoke`で成立。**必要な追加は同じ契約検査の別写しでなく、実際のProduct EntryをHostの選択Providerへ渡す欠落した辺**である。以下は既存#4495/#2586/#951/#3422/#3421/#1180への作業分配で、新しく独立したリリースGate/実行Engineを作らない。

| 優先・Owner | 実装と独立Expectedの単位 | 限界 |
| --- | --- | --- |
| **L-P0 Owner受理／公開：#4495** | Reference-localのD8/line-amountではなく、Meaning Ownerの通常受理済みpure Capabilityを選び、実際に公開したEntry/Target/Output Contract/Source Revisionの同じ版を固定。選べない間はSynthetic Fixtureで構造/Selected Providerの負例を開発する | Synthetic成功で未受理Entryをpublic化しない。Effect未宣言を自動pure判定しない |
| **L-P1 Go Product binding：#4495/#951/#3422** | 現`capabilityinvoke.Invoke`を再利用し、Hostが解決した**選択Providerと実Go Adapter呼出し**を一つのApplication Operation/Attemptに束縛。Entry不存在／無資格・選択B→実A・選択Providerなし・Input版不一致はAdapter call0。Output値/NULL/欠落はAccepted Typeで別検証 | Product Adapterに新Result Engine/Registry/Authorityを作らない。構造検査だけではProvider Identity/Grantedを証明しない |
| **L-P2 通常製品CLI：#4495/#1158** | 同じProduct Operationを通常`cmd/tei`実subprocess経由で起動し、Process・選択Provider・actual Go call witness・実Output body/Failureを対照する。CLI Help/Catalog/Dispatchは既存`acceptedCommands`等へ統合し、[#4625](https://github.com/hat47x/tei-platform/pull/4625)のREA CLIと重複しない | `exit 0`や同じ値だけで成功を認定しない。CLI/Plugin Test Fixtureからbusiness acceptanceを作らない |
| **L-R（並行）実PG Read：#2586** | merged #4539のEnv→実PG→Function Contextを再利用。`:from`のQuery input不足、Connection host-asserted、Coverage unestablishedを現況として保持し、通常製品Consumer/Grant/Disclosureへ接続 | DB read成功／0行はpure Function完了やClosed-world coverageを意味しない |
| **L-C（後続）Studio/Server/Stage2：#3421/#4583** | 同じApplication OperationをDesktop IPC/Serverで呼ぶ。実Source/Entry/Provider/Current Grant/Resultの同一Attempt比較。WebはPrincipal×Workspace×Tabで開示分離を検査。Stage2 Desktopは実Linked Provider収録・実Callの別資格 | 現Wails localhost Reference Host、旧Browser response suppression、BuildIntent Builder pinのPASSはProduct Entry結果に流用しない |

### 最初にレビュー可能にするべき反例（既存Expectedに追加）

- **EP-01**：実Providerへ到達できる合成Adapterがあっても、公開Entryが未解決→call0（#4629のRC-01とは別）。
- **EP-02**：契約・入力・Resultが全て同一でも、Selected Provider B／actual A→FAILかつB以外のCallは0。静的Go登録経路の場合は実Call witnessを独立に採る。
- **EP-03**：公開Entryは存在するがHost Current Grantが失効、Workspace/Target/Source版が違う→invoke0。Previewの成功を流用しない。
- **EP-04**：実Adapterは呼ばれたがOutput body欠落、nullable Output/NULLとMissingの区別ができない、またはResultは合格でもEffect観測が不明→`BusinessVerified`にはしない。実行後のResult検証失敗はRollbackの証拠でない。
- **EP-05**：CLIとStudioで同じSnapshotや表示値が得られても、片方はReference executor/別Provider→Product二入口資格FAIL。
- **EP-06**：Source/Build/Entryは同bytesへA→B→Aで戻っても、Owner meaning acceptance・現在Grant・Runtime loaded member・Consumer disclosureを旧資格から自動復活させない。

### 17.1 実行前宣言検査をInput/Effectへ拡張（2026-11-14）

[main統合済み #4629](https://github.com/hat47x/tei-platform/pull/4629)の`validateResultContract`はResultの構造不正をAdapter呼出し前に拒否する。一方、`semantic.Capability.Inputs`の同名重複・必須Name/Type参照欠落、`Effect`の不明Kind/対象Data欠落も、**実Adapterへ一切到達させずに検出できる宣言の不備**である。これらは意味・権限・実データへ触れずに検査可能であり、既存APIの負例を増やすのが最短。

[main統合済みPR #4636](https://github.com/hat47x/tei-platform/pull/4636)では、`capabilityinvoke.Invoke`へ`validateInvocationDeclaration`を追加し、既存Result検査＋上記Input/Effectの構造検査をProvider呼出し前にまとめる。nil Contextはpanicでなくfail-closed。新たなEntry、Provider選択、認可、Runner、Result Engineは増やさない。

独立Expectedは **IC-01** Input Name欠落、**IC-02** Type欠落、**IC-03** 同名Input、**IC-04** Unknown Effect Kind、**IC-05** Effect Data欠落、**IC-06** nil Contextの全件でGo Adapter呼出し0。既存`ValidateBusinessResult`の責務はResult Mode契約に限定したまま。型参照の非空を確認しても、現在Sourceで解決したType・単位・NULL・入力値の適合や、Output bodyを保証しない。`Effect == nil`は**安全なpureであることの証明ではなく、Effect意図未宣言**。公開Entry/Meaning Owner/Host Current Grant/Selected B→Actual A/Effect ReceiptはEP-01〜06の既存Ownerに残す。

この作業は#4495の**構造前検査の局所強化**であり、L-P0/L-P1/L-P2の実製品資格と新しいHard Gateを同一視しない。PR #4636はGoコード・回帰試験・本節の3ファイルを変更し、exact HEAD da807abc65d560134e9a6aa4c4f7b8d92d3b2fef のGitHub Actions **9/9成功**を照合して、[squash commit 18470e69](https://github.com/hat47x/tei-platform/commit/18470e69d2755b29ce55285ff847305e2e3e420d)でmainへ統合済み。これは宣言構造と呼出し0回の局所検証であり、意味・公開・実Provider／Host Grantを受理した証拠ではない。

**着手依存**：EP-01/02のSynthetic typed Adapter検証はA0のOwner意味受理と並走可能。正式公開/実GrantのPASSと合算しない。EP-05/Stage2のWebViewは実Go L-P1/P2の確定後に合流するが、TEI Studio自己再構築#4583の最優先実装をブロックしない。**現状**：この節は#4629 merged実績と他レーンの現実装を根拠とした次工程の設計。ProductのEntry/Provider/CLI/Web/Stage2 E2Eは**NOT RUN**。

### 17.2 実Query Read・BuildIntent・Wailsの検証状況をScript Launchへ接続（2026-11-14）

§17.1までに成立したのは、**構造上不正なCapabilityをGo Adapterへ渡さない**という局所的な保証である。他チャットの実装を同じHEADごとに再確認すると、Query Read、Builder選択、Wails Serverでも「宣言→実選択→実呼出し」の照合が進んでいる。ただし、検証が成立する範囲はそれぞれ異なる。

| 並行レーン | 実装・対象HEADの確認結果 | Product資格と次の不足 |
| --- | --- | --- |
| **L-P：Go Function** | [merged #4629](https://github.com/hat47x/tei-platform/pull/4629) と [merged #4636](https://github.com/hat47x/tei-platform/pull/4636)。Result、Input名/型参照、Effect種類/対象Dataの構造不備とnil Contextを呼出し前に拒否。#4636は9/9 CI成功、main 18470e69に統合 | 実入力値の型・NULL／公開Entry／Meaning Ownerのpure受理／現在Host Grant／選択Go Providerのactual call／通常製品CLIは別検収。**Effectが未宣言でもpureとは限らない** |
| **L-R0（RA-0）：Query入力Source** | [Draft #4626](https://github.com/hat47x/tei-platform/pull/4626)の旧HEAD 94876821では16/18成功。Repository Healthの未使用reflect importとBrowser→JSON APIのsqlgen symbol混入を区別。新HEAD [9eecf2b9](https://github.com/hat47x/tei-platform/commit/9eecf2b932345861b1b5d28c22c2191fb164e5eb)では前者を修正し、**新しいCIで再検証中** | 現Source改訂はDraft/main未統合。旧Source/歴史Worldは隔離Fixtureで再現し、最新HEADの実Go testとBrowser実バイナリ依存除外を別に判定。旧HEAD失敗や成功を新HEADへ継承しない |
| **L-R1（RA-1）：実Executor前の型検査** | [積上げDraft #4631](https://github.com/hat47x/tei-platform/pull/4631) は#4626をbaseとし、std.datetimeのGo time.Time値に限定してmissing/extra/NULL/不正型をExecutor呼出し前に拒否。HEAD 02af8339の専用CIは **2/2成功** | RA-0のSource変更と旧Fixture/E1失敗が未受理のため、単独main統合しない。限定Go試験の結果を実PostgreSQLや通常tei CLIの実証へ広げない |
| **L-R2（RA-2）：隔離PostgreSQLの実Read** | [積上げDraft #4638](https://github.com/hat47x/tei-platform/pull/4638)、HEAD 0ce3a52fの[実CI #43553849861](https://github.com/hat47x/tei-platform/actions/runs/43553849861)で **実PostgreSQL 16・親＋7ケースすべて成功**。二つの空DB、別Reader/RLS、手書きExpectedと独立Read、境界・0行・NULL・欠落列・JOIN・Source改版を検査。SKIPを成功と誤認しない | **参照CLI限定**。#4626→#4631に積み上げ、main未統合。正式製品tei CLI、Native二Consumer、Host現在Grant、対象集合の完全性、Owner意味受理はNOT RUN |
| **Builder実選択** | [Draft #4634](https://github.com/hat47x/tei-platform/pull/4634) は宣言対Resolverと選択Builder対実Child Digestを同一main基点HEAD 7d6a1238に統合。対象CI **8/8成功** | まだDraft。非Plugin DesktopのBuildExecution/ArtifactSet、実消費入力の閉包、Stage1がStage2を生成・再入する同一Attemptは未成立 |
| **Wails公開面** | [Draft #4627](https://github.com/hat47x/tei-platform/pull/4627) は実Service登録と15個の公開Go MethodをAST/reflectで棚卸し。HEAD b9cf5447のActions **5/5成功** | Commandや外部Childの入口も含む。127.0.0.1限定Reference Serverを多利用者Webに公開してよい証拠ではなく、Principal／Workspace／Tabごとの認可・結果開示は未検証 |
| **Studio生成Desktopと通常Desktop** | [統合検証用Draft #4587](https://github.com/hat47x/tei-platform/pull/4587) の最新HEAD `9b58533d`はActions **12/12 completed/success**。同じHEADの[Windows WebView2 Run #43572235468](https://github.com/hat47x/tei-platform/actions/runs/43572235468)で、**生成Desktop Job #132378897972と通常Desktop Job #132378898168の両方が成功**。生成Inspector Reader再生成・実Workbench入力照合・Native Wails exe・実WebView2/StudioBridge受領を同一生成Jobで検証 | 旧HEAD `357345d7`の通常Desktop PowerShell 15秒timeoutは**このHEADで再現しなかった**。B0の生成部品＋実Windows Consumerの同一HEAD検証として保持。ただしDraft/main未統合、Stage1→Stage2の再生成・Stage2自身の実WebView2再入、非Plugin BuildIntent N0〜N3実駆動、現在Grantは別検収 |
| **REA Studio HostローカルEvidence** | [積上げDraft #4637](https://github.com/hat47x/tei-platform/pull/4637)はHost起動時のEvidence Selector/Workspace相対Path/Digestでbyte-only R2投影へ渡す。旧HEAD f9e355d5は11/12成功、gofmt不一致でHealth失敗。修正HEAD f38117dcのCIは再実行中 | #4630のbyte-only Operationを先行受理する。Studio Bridge/Web/MCP公開、Current Grant、複数Principal開示、A→B→A現在性は別資格 |
| **Plugin Releaseの独立受領** | [merged #4617](https://github.com/hat47x/tei-platform/pull/4617)、main 37209145は、test-only loopback HTTPで署名済みReleaseを別Node Processが受け取り、署名・2 Memberの実bytesを照合（正常1＋拒否9、専用CI success） | 実GitHub Releasesの配布、実Publisherの現在Trust、Contract/Provider Conformance、実Runtimeロード／Function EntryとHost Grantを保証しない。配布証明を実Go Function Providerの資格へ昇格しない |

**履歴と実行時の照合単位**：旧Sourceの再現、現在Sourceの型付き受理、Hostが選んだProvider/DB/Builder、実際のCall/Read/Child、受け手が観測した結果は同じ一枚の合格票にまとめない。比較の際には既存のAttempt／Source Revision／選択したIdentity・Artifact Digest／Current Authority Revision／独立Expectedを参照し、いずれかの証拠が欠ければそのClaimだけを未成立として残す。この照合項目は検収観点であり、新しい正本Schemaや共通Run Storeを意味しない。

この対応から、次の三原則を既存Owner間の引渡し条件にする。

1. **構造検査の再利用は、意味受理の再利用ではない**。L-PのCapability宣言拒否とL-RのQuery実引数拒否は、同じ失敗を防ぐ考え方を持つが、Source・Input・Provider/Executorが異なる。片方の実行結果を他方の合格票へ加算しない。
2. **選択と実使用を同じAttemptで観測する**。Go Functionでは公開Entry／現在Grant／selected Providerとactual Adapterを、QueryではQuery byte／typed Params／実DBとRowsetを、BuildではBuilder／Child image／生成Artifactを別々に照合する。新しい共通Runner／Resolver／Registryは設けない。
3. **Consumerの受領と開示を独立させる**。通常のtei CLI、Studio、Web/IPCの受領を段階的に検収する。UIで古い応答を隠す操作はHost側の取消・Rollbackではなく、Wailsのallowed配列やPinも現在Grantではない。

**実装順への反映**：#4495はOwnerが純粋と受理したFunctionと明示公開Entryを一件固定し、L-P1の実選択Go Adapter→実Call、L-P2の通常製品CLIへ進む。受理前でも未公開Entry・Selected B／Actual A・失効Grantの呼出し0回は合成負例で先行検証できる。#2586はRA-0の旧Parser・歴史World／Web import graphの失敗を解消し、RA-1の限定Go検査とRA-2の実PG参照証拠を**同じ適格Source／実行Attempt**として再検収する。次に通常tei CLIとNative二Consumer・現在Grantを別検収する。#4583のStudioセルフビルドは最優先を維持し、#4587の生成Desktopと通常Desktopが最新HEADの同一Windows Workflowで再び双方成功したB0証拠を保持し、Stage1→Stage2の同一Build Intentでの実再入を別に検収する。#4634のBuilder限定成功をStage2へ加算しない。

**この節の証拠上限**：#4629/#4636とRegistry E1-C #4617はmain実装済みだが、それぞれ異なる限定Contractの試験である。#4626/#4631/#4638/#4634/#4627/#4587は対象HEADでの結果があってもDraft・未統合。実PostgreSQL参照Readerの7ケース成功、生成Desktop WebView2 Job成功、Plugin Releaseの署名・実Byte一致から、公開Function Product Q2、通常tei CLI／独立二Consumer、現在Host Grant、多利用者Web、Studio Stage2の完成を導かない。

## 18. 製品Function起動の実装接合点と受入順（2026-11-14）

### 18.1 既存Go APIから見える不足

| 既存契約 | 実装済みの役割 | Product Function起動で未接続の役割 |
| --- | --- | --- |
| `internal/semantic/capabilityinvoke.Invoke` | Input/Result/Effectの**宣言構造**を呼出し前に検査し、Adapter呼出し後のResult Mode/Outcomeを照合（#4629/#4636 main） | 意味受理済み公開Entryの選択、実入力値Type/NULL、実Providerの選択・同一性、現在Host Grant、Output Bodyの受理 |
| `internal/command.Invoker.Invoke` | Command Plan、実入力、明示Authorizer/Executor、Effect/Persistence unknownを扱う。Authorizer欠落なら拒否 | Command Patternをpure Function Entryと同一視できない。`ReferenceAuthorizer`は意図的な全許可のReferenceであり、実Host Grantではない。Command Resultは汎用pure Outputの代替ではない |
| `internal/servicehost.SelectedServiceCarrierInvoker` | Host generation leaseとService routeの固定、選択Contract/Artifactと実Plugin Runtime Serviceの結線 | Service CarrierのJSON/Process契約から、pure Go CapabilityのOwner意味/公開Entry/Output型/現在Grantが自動的に得られるわけではない |
| `cmd/tei`／Studio Bridge | 既存のCLI・IPC・Command/Readの入口 | 公開pure Function Entryの同じ型付きOperationを実Go ProviderへDispatchし、通常CLIと独立Consumerで実Resultを確認する経路 |

**実装判断**：この3つのInvokerを統合する新Engineは作らない。既存Composition/Hostが現在資格で選択した公開EntryとGo Adapterを、現行`capabilityinvoke.Invoke`へ渡す**一辺**を実装する。正式Entryの型・公開表現は#951/#3422のOwnerが受理するまで定義しない。

### 18.2 レビュー可能な最小実装・独立Expected

| 段階 | 実装担当と停止条件 | 必須の実観測 |
| --- | --- | --- |
| **A0 Entry受理** | #4495/#951。pure FunctionのSource occurrence、Ownerが受理したMeaning・Contract/Output Typeと公開Target/Entryが不明なら**Product実行を許さない** | 受理版と公開Entryが一致。未受理中のSynthetic Fixtureは参考構造試験に限定 |
| **A1 Host Admission** | #3422/#1016。Entry非公開、現在Grant失効、Workspace/Target/Source版違い、Inputのmissing/NULL/type不適合は**Adapter呼出し0** | HostがPrincipal/Scope/selected Provider/Artifactを現在時点で確立。外部Requestのrole/allowed文字列はGrantではない |
| **A2 selected Go Provider** | #4495/#1251。Selected Bと実Aの取り違え（結果bytes同値でも）を**呼出し前**に拒否 | Selected Bの実ロードmember・digestとactual BのCall Witnessを同一Attemptに固定。A呼出し0・B呼出し1の正負対照を別取得 |
| **A3 実Result／通常CLI** | #4495/#1158。exit 0、応答Body欠落、通信切断、Effect unknownをBusinessVerifiedに昇格しない | 型付きAPIと**通常製品`tei` subprocess**の各実行で、同じ正式Entry/Providerと実Result Body/NULL/Failureを独立検証。Studioは別Consumer |
| **A4 Desktop／外部Host** | #4583/#2390。Builder Pin／署名付き配布／生成WebView2局所成功は製品Entry受理ではない | Stage1→Stage2の実生成・自己再入、外部Hostのloaded member・Target・Disclosureをそれぞれ実証 |

**直近のGo差分**：A0の受理を待つ間はA1/A2の未公開Entry・Selected B→Actual A・失効Grantを合成fixtureで**実呼出し0**として先行実装できる。ただしsynthetic Hostの成功を正式Entry/Grantに流用せず、新たなRegistry/Permission Engine/Runnerは追加しない。入力値とResultの正式受入もA0で採択された型を用いる。

### 18.3 QueryとStudioの並行検証（別Contract）

- **RA-0 → RA-1 → RA-2R → RA-2P → RA-3**：RA-2Rは[実PostgreSQL16の7ケースCI](https://github.com/hat47x/tei-platform/actions/runs/43553849861)でReference Readerが成功。RA-2Pは**製品の同一Operation**から、実選択Provider/SQL/Rowset/Function Contextを同じAttemptで照合する未成立の工程。RA-3は通常`tei` CLIと独立Consumer、現在Grant/開示の受入。Source/歴史Fixture/E1が残るRA-0の新HEADを再資格せず、旧RA-1/RA-2成功を現在Sourceへ合算しない。
- **Builder／Windows**：[#4634](https://github.com/hat47x/tei-platform/pull/4634)の同一HEAD 8/8成功は選択Builder/実Childの限定検査。[#4587](https://github.com/hat47x/tei-platform/pull/4587)の最新HEAD `9b58533d`では[Windows WebView2 Run #43572235468](https://github.com/hat47x/tei-platform/actions/runs/43572235468)の生成Desktop Job・通常Desktop Jobがともにsuccess（12/12 Workflow成功）。旧HEADのPowerShell失敗は同一新HEADで解消を確認。これらをStage1→Stage2完全自己再構築へ合算しない。
- **REA／配布**：#4637はローカルHost Reader、merged #4617は署名付きHTTP ReleaseとMember byteの独立Node検証。どちらも公開FunctionのOwner意味・Host Grant・外部Runtimeでの実Callを証明しない。

**現状**：A0の正式公開Entry、A1の実Host現在Grant、A2の選択済みGo Providerの製品実呼出し、A3通常CLIと独立Consumer、A4 Stage1→Stage2の製品検収は**NOT RUN**。§17の局所Go前検査・実PG Reference・生成WebView2はそれぞれの限定資格として維持する。

## 19. 型付き実Read・生成Function・自己再構築の証拠を接続する（2026-11-14）

### 19.1 現在の実装に基づく判断

Script LaunchのA0〜A4と実ReadのRA-0〜RA-3の間には、新しいEngineではなく**製品Operationに渡す入力・取得条件・生成実体・実際の使用先の証拠**が不足している。他チャットで進んだ次のPRを、現在の実行範囲ごとに照合した。

| 実装候補と対象HEAD | 確認できた成果 | その成果で認定できないこと |
| --- | --- | --- |
| [RA-0 #4626](https://github.com/hat47x/tei-platform/pull/4626) `9eecf2b9`、[同一SourceでのRA-0/1/2再検収 #4644](https://github.com/hat47x/tei-platform/pull/4644) `b5c23044` | RA-0はActions **17/18成功**（Healthと歴史Self-buildはPASS、Browser→JSON APIの`sqlgen`混入検査のみFAIL）。#4644は仮統合HEADの**専用3/3成功**、うち実PostgreSQL16親＋7ケース非SKIP・全PASS。typed `std.datetime`に対する`time.Time`、不正入力のExecutor呼出し0を再試験 | RA-0はmain未統合・E1失敗あり。#4644はRA-0 branchをbaseとした統合検証用Draftであり、通常製品`tei` CLI／正式Product Provider／独立二Consumer／現在Grantを検査していない |
| [Function Data Contextの取得観測 #4647](https://github.com/hat47x/tei-platform/pull/4647) `a962a3f6` | Go CI **7/7成功**。既存の取得Contextに、宣言関係のロック、実SQL plan・RLS・LIMIT・JOIN等の観測を加える。観測された制限は`partial`、未確認の完全性は`unestablished`。ローカルの隔離PG16試験でも両者を対照 | Native SQLは述語が閉じないため**`complete`と`emptyJustified=true`を出さない**。実列の出典（W4）、NULLの保存元、業務実体単位、正式HostのDB Instanceと接続の同一性、Source現在性、現在Grantは未実証 |
| [Source束縛のRead-only Function生成 #4559](https://github.com/hat47x/tei-platform/pull/4559) `e328f223` | CI **3/3成功**。既存Workspace Loader/Resolverから`recent_orders`のGo CLIを生成し、Source SQL・生成Manifest・Binary SHAを結ぶ。対象外Pattern等の省略を記載、QueryのTarget方言違い・古いBinaryを拒否。ローカルの隔離PG16で3/2/0行等を確認 | 起点の古いSourceでは`:from`が**未宣言**で、GeneratorがSQL placeholderを発見して`inputDeclaration=undeclared`のまま実行可能にする。生成CLIの入力は`--from=<文字列>`で、RA-1の`time.Time`型付き境界とは異なる。**製品型付きEntry／通常`tei` CLI／Host Grant／READ ONLY実拒否試験**ではない |
| [自己再構築のToolchain観測 #4648](https://github.com/hat47x/tei-platform/pull/4648) `64fb0f9a` | CI **8/8成功**。同じBuild計画をgo1.26.11/1.27.0でコンパイルし、結果のBinary byteが異なることを実測。実行ファイルの申告DigestとEntry自身の再読取を`matched/mismatched/unreported`で区別 | Build計画はGo toolchainをまだ入力として名指さない。`matched`はファイルのbyte照合であり、**そのGoを実Childが起動した証拠ではない**。同じPlan hashによる成果物再利用・Seed Trust/Stage2資格は未成立 |
| [自己再構築のState観測 #4537](https://github.com/hat47x/tei-platform/pull/4537) `cb7faf8d` | CI **8/8成功**。二つのStateディレクトリに実際のファイルが作られたかと、ChildのProcess ImageをEntryが観測。空ディレクトリだけの偽分離を`declared-only`に分類 | 観測だけではStateのコピー・外部読取りを排除できず、`effect-observed`もOS隔離の証明ではない。現行`l2b.claimed`の判定は変わらず、Stage1→Stage2の自己再構築も別 |

**共通の原則**：Sourceに型付き入力があること、SQLが実行できること、Rowsetが最後まで読めたこと、生成ArtifactのDigestが一致すること、Entryの入力先ディレクトリにファイルが存在することを、互いの資格に読み替えない。これらは別々の事実であり、同じAttemptのSource版・Host選択・実使用・Consumer受領がつながって初めて上位のClaimを検収する。

### 19.2 製品へ取り込む順序と責務

1. **Sourceを最初にそろえる（#2586/#1182）**：RA-0の明示`input from std.datetime`、旧Frozen Sourceの独立再現、`sqlgen`の実APIバイナリ混入を別々に検収する。#4644の仮統合結果が3/3でもE1失敗を無視してmainへ単独採用しない。生成器#4559をこのCurrent Sourceへ合わせた後、`inputDeclaration=declared`とSQL placeholder集合が一致しない限り**製品Functionを公開しない**。
2. **値をProviderに渡す直前の型境界を統一する（#3422/#2586）**：RA-1の`time.Time`を受けるGo Executorと、#4559で生成したCLIの文字列引数を別契約として扱う。型変換をどの入口で行うかを既存Typed Operation側で決め、実値・明示NULL・missing・unknown fieldの違いを保持し、Host/DB呼出し前の負例にする。生成CLIに独自のBusiness Grant/新Dispatcherを追加しない。
3. **実Readの不完全さを受領先まで残す（#2586/#2514）**：#4647の`coverage.status`、`reasons`、`open`、`rowset.fullyRead`、`nullOrigin`を、RA-2P Product Operation/RA-3 CLI・独立Consumerが欠損なく受け取る。行が0、カーソルを最後まで読んだ、RLSがinactive、宣言済み主キーが観測行内で一意のいずれも、全件取得・不存在・Entity粒度・保存NULLの証明にしない。W4の列由来観測は別Ownerの未実装課題に残す。
4. **実生成物の同一性とBuild入力を閉じる（#2831/#4544）**：#4648の別Toolchain同一Plan→異Binaryを、World/Model/Artifactの各Revisionと区別する。計画でGo Toolchainを名指すかは任意で（[所有者の判断](https://github.com/hat47x/tei-platform/issues/6059#issuecomment-7642487902)）、名指すなら選択した実Go実行ファイルのDigest・実Child起動・生成物を同一Attemptで照合する。#4537のState観測は弱い証拠として保持し、OS分離・再入・実Stage2実行を別に検査する。**#4648と#4537はともに`cmd/tei/cli_self_build.go`・`cli_self_build_outer.go`を変更**しており、別HEADでそれぞれ8/8 CI成功しただけでは両方を同時に適用できる証拠にならない。統合するときは競合を解決した一つのHEADで全体Health・Self-buildと、二つの観測が同じ実Attemptで報告されることを再確認する。
5. **最終的に製品Entryで接続する（#4495）**：選択されOwnerが受理したpure Function Entryと、Sourceから生成したread-only Query Functionは同一概念ではない。両方ともHostが選択した実Provider／Artifact、現在Grant、契約Input/Result、通常製品`tei` CLIの実Callと独立Consumerを必要とする。どちらの参照CLIの成功も製品Entry公開の代用にしない。

### 19.3 新しい失敗注入・受入条件（既存Scenario/独立Expectedへ渡す）

| Case | 故障の入れ方 | 必須の拒否・観測 |
| --- | --- | --- |
| **FH-01** | `recent_orders`のSQLに`:from`があるが、QueryでInput未宣言 | Reference Generatorは`undeclared`を明示。製品公開は拒否。SQL placeholderから型を推測して通さない |
| **FH-02** | `std.datetime`に文字列・明示NULL・未知Inputを渡す | Host実Executor呼出し0。CLI文字列の受信成功をGo型適合と見なさない |
| **FH-03** | RLS・LIMIT・JOINで同じQueryが0行／部分行を返す | 実観測があるときは`partial`と理由を維持。独立Consumerが0行を不存在・全件取得と表示しない |
| **FH-04** | Plan上の関係・RLS・Limitが正常でも、Native SQL関数が行を絞る | `unestablished`と`native-sql-predicate-not-closed`を残し、`complete`を拒否 |
| **FH-05** | FunctionのOutputにNULLがあるが実列由来は未観測 | `nullOrigin=unestablished`。masking view等の可能性を保存NULLへ置き換えない |
| **FH-06** | 同じBuild計画を別Go Toolchainで再実行し異なるArtifact byteを得る | 事実上の入力差とArtifact Revisionの違いを開示。Plan Digest一致を生成物再利用資格にしない |
| **FH-07** | ChildがStateディレクトリを作るだけで他の場所を利用する | `declared-only`と未観測範囲を報告。バイト一致やexit 0から隔離・セルフビルド合格を推論しない |
| **FH-08** | 生成BinaryのDigest一致、だがHost選択Provider=B／実Call=A | 実Call前に拒否。Binary照合・署名・モデル構造の成功をProvider同一性や現在Grantに代えない |

**採否と現在の状態**：§19は他チャットの限定Go/DB/CLI/Build試験を正確に引き継ぐ作業計画であり、各PRは指定HEADでのCIが成功していてもDraft・未統合。A0〜A4、RA-2P/RA-3、完全性`complete`、実Stage2、公開Host Grantは、**この追補によって実装・受理されたことにはならない**。既存#4495/#2586/#2831/#1182/#2514へ返し、新しい検査正本や汎用Runnerを作らない。


<!-- tei-20261114-authoring-runtime-capability-preflight-parity -->
## 20. DSL Authoring診断と実行前宣言検査を、一つの不正定義で照合する（2026-11-14）

### 20.1 位置づけと実装上の出発点

[main統合済み #4629](https://github.com/hat47x/tei-platform/pull/4629)と[main統合済み #4636](https://github.com/hat47x/tei-platform/pull/4636)により、`internal/semantic/capabilityinvoke.Invoke`はCapabilityのResult、Input、DataEffectの**構造不正をAdapter呼出し前に拒否**する。これは実装・既存Go回帰で確認した限定事実であり、DSLから同じ不正をSource位置付きで説明できること、公開Entryの資格、Input実値・TypeRef解決、選択Provider/Current Grantを検証済みという意味ではない。

既存`internal/syntax/parser.go:parseSemanticCapability`は`effect`の重複・未知Kind、`input`の名前と型の字句構造等をParse段階で検査する。一方、**同名Input、OutputとOutcomesの混在、同名Outcome**はその関数内で蓄積され、ここでは一意性・Resultモードの整合を判定しない。これらが**Workspace全体の既存Validatorで拒否されるか**は、実Sourceを使った検証で確認する。見つからなければSource診断の欠落として既存Validator/Workspace Ownerに返し、RuntimeチェックをDSLの意味正本に格上げしない。

同じSourceからの検証でも次の四層を分ける。**(A) Source字句・構文／byte span、(B) Workspace全体のCanonical参照・重複・型整合、(C) Runtime構造preflightとAdapter call=0、(D) Owner受理・Entry公開・Host選択Provider/Grant**。AとBでの拒否理由はCのGoエラー文面と文字列一致を要しない。対応づけるのは*不正理由の種類・対象Subject・条件付きSource位置・拒否位相*であって、実行時から存在しないSource座標を作らない。

### 20.2 最小の対照ケース（#4359／#4495／#1180／#2514の既存Expectedへ参照）

| Case | 一因子の差分 | Authoring/Workspace側に期待すること | Runtime/公開側で必須のこと |
| --- | --- | --- | --- |
| **ACD-01** | `effect`のKindを未定義語へ変える | Parserの`unsupported data effect kind`を原Source位置付きで拒否 | 外部から構成した同じ不正Canonical CapabilityもAdapter call=0。Parserで拒否したSourceからはInvokable Subjectを作らない |
| **ACD-02** | `input token std.text`を二行宣言する | Parserが読み取れたことを成功と数えず、全Worldで同名Inputを診断できるか調査。既存Validatorで不明なら未接続と記録 | #4636の重複Input拒否でcall=0。正しい一行に修復した正例も通す |
| **ACD-03** | 同じCapabilityに`output std.text`と`outcome ok std.text`を併記 | 宣言の相互矛盾をSource上で指摘できるか照合。構文Parse成功と意味受理を分離 | #4629の混在Result拒否でcall=0。どちらか一方式に直した正例を対照 |
| **ACD-04** | 同名`outcome`を二回定義 | RuntimeエラーをSource診断へ後付けで写さず、既存全World検証で二重宣言を検出できるか照合 | #4629のduplicate Outcome拒否でcall=0 |
| **ACD-05** | `input`型参照を文法上のCanonical IDだがWorldに無いTypeへ変更 | ParseできてもType解決済みとはしない。Required Sourceが不足している場合は未確定のまま | #4636はTypeRef非空までしか検査しない。**実行前の型解決/Entry公開資格は別**。型解決未実証のままcall=0まで確認できなければProduct拒否資格はNOT PROVEN |
| **ACD-06** | Effect宣言を削除する | 原SourceにEffect句が無い事実を記録（ゼロのEffectとは区別） | `Effect == nil`は構造上許されてもpure受理・Host Grantを意味しない。権限/Effectを暗黙補完しない |
| **ACD-07** | Sourceを持たない不正CanonicalをAPIへ直接与える | 対応するSource occurrenceが無ければspanを`unavailable`。架空の位置へ結びつけない | preflightのcall=0を独立確認。Source診断・Studioジャンプの成功へ流用しない |
| **ACD-08** | R0のSourceとR1の同ID・別宣言を入れ替える | Workspace/Source occurrence/raw digestとLanguage Pinを再束縛し、旧アンカー・診断を流用しない | R0のEntry/Provider/Actual AttemptをR1へ引継がない。Source状態と現在Grantを別確認 |

ACD-02〜04については、**ParseできることをもってValidatorも受理したと判定しない**。まず現行`validation.Validate`等に対応する検査があるかを実Go Testで判別し、不足がある場合のみ既存Ownerに最小差分を切り出す。ACD-05はRuntime構造検査へ型・Grant・Provider権限を詰め込む要求ではない。

### 20.3 実装時の最小テスト手順と判定票

1. **A/B Authoring**：`reference/workspace`の使い捨てコピー、または同等に隔離した既存Workspaceで一件ずつSourceを変え、現行Parser→既存Workspace Load/Validationを通す。診断有無、Subject ID、Original Source byte range、負例が完全Worldとして公開されないこと、修正後の正例を記録する。新`rule`構文や`*.tei.md` Readerを本試験の前提にしない。
2. **C Runtime**：同じ問題を持つ`semantic.Capability`をGo側の固定Fixtureとして渡し、現行`capabilityinvoke.Invoke`でAdapter呼出数が0、BusinessResultが作られないことを確認。A/Bの失敗でCをスキップせず、防御層として独立に判定する。Contextの事前取消とAdapter後の取消・Effect不明を混同しない。
3. **D Product接合（後続）**：Owner受理済みSubject/Entryが実在する場合だけ、通常製品CLIとTyped APIが同一Contract/選択Providerを通って起動するかを#4495へ引き渡す。Invalid Source、未選択Plugin、部分Load、未公開Entryは実Providerを呼ばない。実Product接合を未実施ならDをNOT RUNとする。
4. **報告**：`case / Source path+raw digest+Revision / Parser result+span / World Validation result+diagnostic / Runtime refusal+adapter calls / Accepted Meaning+Entry / actual Provider / observed Consumer / PASS・FAIL・NOT RUN・unsupported`。同一版でないSource・Expected・Build/Consumerの成功は足さない。

**最初に閉じる辺**はACD-02/03の「Source→既存Workspace Validatorに具体的な診断があるか」というFit/Gapと、その修理後正例。ACD-01/04/05で境界を拡張する。#4359のS0〜S6はValidationの新`rule`表層、#4495は起動／Entry、#988/#1018はLanguage/Operator、#1180/#2514は独立Expected、#1124はSource位置・Studio Consumerを引き続き所有する。別Validator、第四のMeaning正本、実行Engine、全面DSL刷新、セルフビルドの新Hard Gateは導入しない。

**現在の資格**：#4629/#4636の実行前構造拒否はmainにある。ACD-01〜08の**一つのSourceからの横断実テスト、Validator Gap実測、製品CLI/Studio Consumer、Owner意味受理は今回NOT RUN**。同じ拒否に見えるというだけで全層同一の製品検収PASSとしない。


<!-- tei-20261114-acd-source-preflight-go-pr4654 -->
### 20.4 ACD-02〜04のSource→実行前境界をGoテストへ移した（Draft #4654）

[Draft PR #4654](https://github.com/hat47x/tei-platform/pull/4654)は**この節のA層とC層の最小接続**として、現行`syntax.NewParser(...).ParseSemanticFile()`が実Sourceから返す`semantic.Capability`を、既存`capabilityinvoke.Invoke`へ渡すテストファイルだけを追加する。比較するのは同名Input（ACD-02）、Output/Outcome混在（ACD-03）、同名Outcome（ACD-04）の3負例と各一因子修復の正例。実行時の不正宣言ではAdapter実呼出し数0・BusinessResultなし、修復後は1回呼び出す。未知Effect（ACD-01）はParser側で元Source行番号付き拒否を独立に確認する。

重要なのは、**AのParse成功をBのWorkspace意味検証済みとしない**こと。新Goテストは`validation.Validate`や通常`workspace.Load`のSource位置付き診断をまだ実行しない。Bの最初の着手は、ACD-02/03が既存Workspace Validatorでどの診断を出すかの実測と、修理後のWorkspace正例である。Dの公開Entry・実Provider/Host Grant/Consumerも未接続。Staticなpreflightは、他チャットで整理した**Preview→Resolve→Admit→Commit→Observe**のうち実行前の拒否にしか相当せず、実Dispatch/Commit/外部Outcome・現在Disclosureを証明しない。

**状態**：PR #4654のGoテストSource追加を確認。CIの結果・main統合・B/D層の実証は本節更新時点で未確認。実行結果はPRのexact HEADとActions IDを確認してからこの記述を更新する。

### 20.5 Workspace入力診断の実装候補と、Consumer受領までの差分（2026-11-14）

[DSL Source→Runtime境界のDraft #4654](https://github.com/hat47x/tei-platform/pull/4654)は、実SourceをParseしたCapabilityで同名Input・混在Result・重複OutcomeをAdapter前に拒否するGoテストを追加した。ただし、HEAD `a7a9aec8`のActionsは**7/8成功・Health失敗**で、実ログの原因は`internal/syntax/capability_authoring_preflight_boundary_test.go`の`gofmt`不一致。Workspace Validationを試験したものではない。

[Workspace入力診断のDraft #4655](https://github.com/hat47x/tei-platform/pull/4655)は、既存`validation.Validate`に同名Capability Input／名前欠落の診断を接続し、実Source→Parser→Canonical World→Validator→実Adapter呼出し前拒否を1つの固定Sourceから対照した。HEAD `3261d172`のActionsは**7/8成功・Health失敗**。実ログに`internal/validation/capability_input_parity_test.go`の`gofmt`不一致と、#4653で追加した[Consumer横断受入設計](CONSUMER_QUALIFIED_CROSS_LANE_ACCEPTANCE_2026-11-14.md)を`plan/design/README.md`が索引化していない問題が出た。**いずれもmainへの実コード統合・Go全体Health合格には未達**。

| 検収層 | 独立に必要な証拠 | Owner／現在の状態 |
| --- | --- | --- |
| **A：Source** | 実Parserの字句位置と受理・拒否。未知Effectは原Source位置から拒否、同名InputはParseできても意味受理へ進まない | #4359／#4654（Draft、整形修正とHealth再試験が必要） |
| **B：Workspace** | Source由来のCapability Subjectと既存Validation Diagnostic。名前重複の診断を修正後正例と比較。Source位置がなければ座標を捏造しない | #4359／#4655（Draft、整形と計画索引の修正後、同一HEADでGo Health再試験） |
| **C：実行前** | 無効なCanonicalのAdapter call=0、修正後call=1。ただしInput実値Type/NULLと現在Grantは別 | #4495（#4629/#4636の限定実装はmain） |
| **D：製品EntryとConsumer** | Ownerが受理し公開したEntry、Host-selected actual Provider/Artifact、Current Grant、通常`tei` CLI／別Consumerの実Result受領とDisclosure | #4495/#3422、[Consumer横断受入設計](CONSUMER_QUALIFIED_CROSS_LANE_ACCEPTANCE_2026-11-14.md)；**NOT RUN** |

**実装引渡し**：まず索引と2つの`gofmt`失敗を修正し、各Go PRのexact HEADでRepository Healthを再実行する。A/B/Cを同一Sourceで追う試験が成功しても、Dを自動PASSにしない。#4653のConsumer設計は**Delivery/Acceptanceの判定を横断して読むための設計**であり、新しいAuthority、Meaning Owner、Runner、Conformance採否の正本ではない。次に公開EntryとHost-selected実Go Providerを結び、通常製品`tei` CLIで結果を受領する不足辺を実装する。

<!-- tei-scriptlaunch-crosslane-binding-20261114 -->
## 21. 起動時のBindingと利用者への結果到達を一つの契約として検証する（2026-11-14 横断統合）

### 21.1 今回確定する設計上の整理

スクリプトを起動するとは、単にSourceやFunction名を指定することではない。受理された業務Functionを公開Entryへ結び、そのEntryを起動契機、対象、実行環境、現在の権限、結果の受領先に適合させることである。

この関係は、自己記述DSL、標準データ構造、Target Generator、横断Plugin、Studio、AI Harnessに共通する。ただし**新たな万能Invocation Envelope、Script Runner、Scheduler、認可エンジン、状態保存テーブルを作る根拠にはしない**。既存Application API（ADR-0048）、Capability/Provider、Composition/Lock、Build、実Host、Effect Ownerの契約を接合する。

以下の三つの役割は混ぜない。

| 役割 | 何を定義するか | それだけでは保証しないこと |
| --- | --- | --- |
| Function / Accepted Meaning | 入出力の意味、必要なData Context、業務規則、許容するEffect、Owner | 公開Entry・実行場所・現在の実行許可 |
| Entry / Trigger Binding | 何を誰に公開し、どの契機をどの入力へ写すか。Source/意味/契約の対象版 | 実Hostが受け付けたこと、実Provider呼出し、Commit |
| Execution Binding / Result Projection | 対象Targetで選択されたProvider/Artifact、現在のHost条件、結果の返却・開示方法 | 処理の意味の第二正本、他Targetでの自動的な適合 |

EntryはFunctionの一覧をそのまま公開したものではない。Table lifecycle hook、内部Script、AI候補Macro、未受理のGraph Patchは、参照可能であっても公開Entryではない。Script/DSLの糖衣構文、GraphのLayout、生成されたGo関数名から業務上の公開範囲を逆算しない。

### 21.2 起動時に固定するもの、開始直前に再評価するもの

Prepared Invocationでは、少なくともEntryと契約の版、Qualified Subject、実行対象と版、入力値と欠損状態、Source/意味の参照、Trigger occurrence（該当時）、Operation identity、期限と業務期間、選択Target・Provider/Artifactへの必要な参照を照合する。正確な保存形は既存のTyped OperationとTarget Adapterを先に棚卸しして決める。

一方、実Hostが確認したPrincipal、現在のScope/Grant、実ロード済みArtifactのバイト列、Resource admission、Disclosure policyを、外部のactor/role/scope文字列、Sourceの宣言、生成AIの提案から作り出してはならない。

| 判断時点 | 確認すること | 失敗時の扱い |
| --- | --- | --- |
| Authoring | Parserの構文位置、Workspace参照、意味型、Input/Result/Effect宣言 | A/B層の診断。補完で有効な公開Entryにしない |
| Prepare | Accepted MeaningとEntry、Contract/Source/Target revision、必要Inputの形、選択Composition | stale、unresolved、unsupportedを区別。別名・最新バージョンへの無断再束縛をしない |
| Admit | Hostの現在Grant、対象の現在性、Provider/Artifact実在、Deadline、必要な入力閉包 | Provider call 0で拒否または明示Policyに従う保留。Ready表示は権限ではない |
| Invoke / Commit | Hostが実選択したProviderを呼ぶ。書込み直前の資格とEffect fenceは既存Ownerが検査 | 選択B・実呼出AならResult一致でもFAIL。ACK不明はEffect unknown |
| Observe / Deliver | 実Result、DB/外部Receipt、独立再読取、応答、開示、外部Consumerの受領 | 取得・表示・通知の部分成功をBusiness Verifiedへ昇格しない |

Source→Workspace→Runtime preflight→製品Entry/Host/Providerという§20のA/B/C/D層は維持する。これはProcess LifecycleのBootstrap/Readyとは別の軸であり、D層はA/B/Cの成功だけでは合格にならない。

### 21.3 起動方法と実行場所は独立した選択軸

Manual、UI、CLI、API/MCP、AI Harness、Schedule、Event、Data Hookは**起動の契機**である。一方、one-shot、既存Hostのevent-serving、外部へのdelegated executionは**処理の配置・受付方法**である。両者を一対一の種類として定義しない。CLIから既存Remote Hostへ委譲する場合も、Timerがone-shot Jobを起動する場合もある。

Host/TargetごとのFitでは、型付きInput（missing／明示NULL／unfetchedを含む）、Result/Outcome、期限、対象版、現在のGrant、取消、再送、必要なEffect/Receipt/Disclosureの表現可否を、必須と任意に分ける。必要能力を運べなければunsupported / not-representableとし、引数の省略、別Providerや別Hostへの黙ったfallback、意味を変える同期化・非同期化をしない。

DSLが自己記述されても、このTarget適合とRuntime実能力は別の検収である。Goのmain、Wails IPC、Java/.NET Host固有の構文やScheduler設定は、業務専門家向けDSLの必須記述へ露出させず、選択済みTarget Generator／Host Adapterで実現する。Graph/Markdownは意味Role付きの標準データ構造からの用途別Projectionとする。

### 21.4 時間、入力の完備性、再開の同一性

予定された発火、実配送、起動入場、業務上の基準日時、データが揃った時点、Commit、結果を閲覧した時点は異なる。同じUTCでも組織の有効期間、営業日締め、Time Zone/DST、RLSやAudienceが異なれば、許される処理は変わる。

ScheduleやEventの発火だけで入力集合の完備性を確定しない。必要Partition/Watermark、Snapshot、Readerの取得範囲、未取得／権限制限／部分取得は、対象Functionの契約とData Ownerの独立根拠で評価する。Closure不明なら明示Trigger Policyに従って保留・再検査・拒否を選び、空集合や0行を「全件存在しない」と扱わない。

再開も同一ではない。旧Snapshotに対する同一Runの継続、訂正差分の新Run、既公開結果の再確定を分ける。RunKeyやCheckpointの存在だけで、外部Effectの再実行資格を得られるわけではない。Commit後のACK喪失時は、既存Provider/DB Receiptや独立Readで同一Operationを照合し、証明できなければ再送を停止する。

### 21.5 ResultとConsumer受領を分離する

結果は一つの成功フラグにまとめない。少なくとも transport/起動の受付、実Attempt、業務上のOutcome、永続的Effect、応答や成果物の到達、現在のDisclosureを別のClaimとして検収する。OS exit 0、HTTP 200/202、Job ticket、画面への描画、外部Toolの呼出し完了は、それぞれ別段階の事実である。

特にB2Cでは、Guest／本人／運用者／分析用途で同じFunctionやQueryを再利用しても、Row/Columnの開示、Cache、対象の版、本人性は共通にしない。AI Harnessへの結果送出では、Toolの完全受領、Source固定、用途別の開示、実Hostの権限を確認し、Raw Secretや未開示行をEvidenceへ転記しない。Studioは固定Selection／版／未保存Bufferを持ち、非同期の旧応答が現行対象の結果として表示されることを拒否する。

SHOやSUIの図・文書、StudioのLifecycle図、外部Reportは同じOperation/SourceへのProjectionを持てるが、表示用の結合やAIによる意味候補がDB更新対象、公開Entry、Grantを決定してはならない。

### 21.6 既存Scenarioへ渡す一因子負例

ここに新しいScenario正本を設けず、#4495 EL、#4497 TR、#4198 R、#2514の独立Expected、およびConsumer横断設計のCLケースへ次の変形を引き渡す。

| 変形 | 独立に観測する不合格条件 | Owner |
| --- | --- | --- |
| pure FunctionのAPI/CLI同値 | 値は600で一致しても、選択Provider Bに対して実Aを呼ぶ／実CLIはReferenceだけを返す | #4495、#3422 |
| Source/言語/Operatorの版変更 | Source A→B→AやPlugin改版の後に旧Entry/Artifact/Grantを現在資格として使用 | #988、#943、#1251、#4495 |
| ReadyとEntryの違い | Wails/Web HostがReadyでも、非公開Functionや失効Grantから実Providerへ到達 | #4495、#1824 |
| TriggerとInput Closureの違い | 定時発火は成立するが必要Partitionが未取得なのに業務結果を確定 | #4497、#1130、#2586 |
| 同じOperationの再送 | Commit直後ACK喪失→プロセス再起動→旧Checkpointから二重更新 | #1174、#1129、#4411 |
| 同じRowset・異Audience | 会員Aに公開したデータまたはCacheを会員Bへそのまま開示 | #3509、#2586 |
| AI/Studioの旧応答 | 編集Buffer・Source・Selectionの版が変わった後、過去の結果を現在の検証成功として表示 | #1124、#3422 |
| Buildと実Consumerの差 | Stage1が新Artifactを生成しても、Stage2は旧Bundleや別Providerを実使用 | #4583、#2831、#1251 |

各ケースは対象Source/Subject/Meaning・実Provider・実Loaded bytes・入力・実Host資格・独立Expected・実Consumer結果を別欄で照合する。再送、書込み、B2C開示をpure read-onlyのP0へ一度に持ち込まない。

### 21.7 最短実装順と担当

**全体P0はStudioセルフビルドを維持する。** #4583/#2831は非Plugin StudioのBuild Subject、実Builder/Toolchain/Artifact、Stage1→Stage2による再構築、Windows WebView2/IPCでの実受領を同じ世代で照合する。Script Launchの新GraphやExecution Profileを、この検収の追加Hard Gateにしない。

**並行P0は#4495の公開pure Entryである。** 既存Capability/Typed Application APIを棚卸しし、Owner受理済み一FunctionをEntryへ公開する。Host-selected actual Go Providerを直接APIから呼び、通常tei CLI実プロセスでも同じEntry・対象・版・意味結果を確認する。構造上は正常でも実Providerの選択と呼出しが異なる負例を先に用意する。#4654/#4655のA/B/C構造検査が資格を得ても、D層の製品実Callの代わりにはならない。

**後続P1は一つの実Readから実Consumerへ到達する。** #2586のRA-2P/RA-3、Audience別の開示・部分取得、#3422の別入口、#4198のread-only Graph/Traceへ拡張する。図解は正本Sourceへの位置とRepresentation Lossを保持し、書込み編集機能は後回しとする。

**後続P2はTrigger・復旧・外部委譲である。** #4497/#1130の時刻・Event・Input Closure、#1129/#1174のEffect/Receipt、#4194のEKI能力Fitを各Ownerで検証する。新しいHost、Scheduler、Registry、独自ハーネスを採用する判断はこの段階から自動導出しない。

今回の内容は**設計の成熟差分を実装・検収計画へ接続したもの**であり、正式DSL/API Schema、実Provider D層、Stage2、実Scheduler、実DB Commit、外部Harness、Owner意味受理の達成を宣言しない。個々のPASSはexact Source・Artifact・Toolchain・Consumerと、対応する実試行に限定する。

<!-- tei-scriptlaunch-qualification-fit-20261114 -->
## 22. Execution Bindingの解決順序と不適合の扱いを固定する（2026-11-14）

### 22.1 共通実行モデルとの関係

本節は、§21で整理した起動資格を実装可能な検査順序と引渡し条件に落とす。共通Application API、既存Capability/Provider/Composition、Source/Buildの固定、Hostが所有する権限、実EffectのOwnerを結び、未接続の「公開Entry→Host-selected actual Go Provider→通常製品CLI」を優先する。

main統合済みの[共通実行モデル #4665](https://github.com/hat47x/tei-platform/pull/4665)と[Lifecycle設計 #4666](https://github.com/hat47x/tei-platform/pull/4666)、[Process Lifecycle設計](PROCESS_LIFECYCLE_TRIGGER_OPERATION_SEMANTICS_2026-11.md)はイベント・処理・応答の意味の対応を説明している。本節はそれを再定義せず、**あるHostとTargetで具体的に呼び出せるか**を判定する接合点に限定する。新しい中央Binding Registry、Launcher、Request Envelope、許可機関、業務状態表を導入しない。

### 22.2 Bindingを解決する八つの検査

以下は検査順を説明するもので、すべてを一つの関数に集約する要求ではない。各既存Componentが何を拒否し、どこへ引き渡すかを明らかにする。

| 検査 | 確認する対象 | 停止線 |
| --- | --- | --- |
| **1. Meaning** | Ownerが受理したFunction/Action、意味版、入出力・Effect契約 | SourceのParse、Graph表示、Script保存だけでは意味受理としない |
| **2. Publication** | 対象Consumer/Profileに公開されたEntry、契約版、Scope | 内部Function、Table Hook、個人Macro、旧公開版は暗黙にEntryへ昇格させない |
| **3. Input Binding** | 意味型、実入力、missing／明示NULL／未取得・秘匿／未知欄、単位・精度 | 欠損を空文字やゼロに吸収しない。旧文字列Mapへの変換で差が消えるなら不適合 |
| **4. Data Context** | Source Snapshot、Reader取得範囲、Scope、Partition/Watermark、更新対象の期待版 | SQL/NoSQLの部分取得やRLS制限を全件取得・入力完備と推測しない |
| **5. Provider Fit** | Target、選択Provider、必要Capability/Effect/期限・取消、Artifact/Toolchain | 未選択Plugin、必須能力の省略、別Hostへの暗黙の代替を禁止 |
| **6. Current Admission** | Hostが確立したPrincipal・Grant・Scope、実ロード成果物、現在の期限・対象 | 外部要求のactor/role/grant、過去の許可、Process Readyは権限にならない |
| **7. Actual Invoke** | 同一Attemptの選択Providerと実Handler/実Process、入出力の実体 | Provider B選択・A呼出しは結果が一致しても不合格。Mockの成功は実Providerの成功ではない |
| **8. Observe/Deliver** | Result/Outcome、Effect Receipt、独立Read、応答・成果物・Consumer受領/開示 | exit0、HTTP202、Queue ACK、表示成功だけでCommit/Business Verifiedとしない |

順番を固定しても、TEIが認可を一括発行するわけではない。開始直前やCommit直前の現在性検査、冪等性の保証は既存Host／Effect Ownerの境界に残す。入場後にGrantや対象版が失効しても、先に得たResultやTokenを現在の許可として再利用しない。

### 22.3 不適合の理由と回復責任を明示する

一つの成否フラグでは原因を隠してしまう。診断と受入票には、何が不明で、誰が判断できるかを記す。次の語彙は概念上の分類であり、正式なError Enumの追加ではない。

| 観測した状況 | 扱い | 判断するOwner |
| --- | --- | --- |
| Entry非公開、意味未受理、契約版不一致 | unpublished／not-accepted／staleを区別して拒否 | Function/Entry |
| 必須Input欠落、NULL非許容、Source未取得、入力完備性不明 | invalid／incomplete／unknownを分け、入力を作り足さない | Source/Data/Function |
| 選択Targetで必須Effect/Consistency/Deadline非対応 | unsupported／not-representable。意味を変える縮退禁止 | Target/Provider |
| Host Grant失効、Resource未認可、Artifact不一致 | 現在資格で拒否・保留。LaunchがGrantを発行しない | Host/Authority |
| 実Providerの不一致、Result本文欠落、Consumer未受領 | 不一致・未観測のまま記録し、成功としない | Runtime/Consumer |
| Commit後ACK不明、外部Effect Receipt不明 | effect unknown。再送せず照合・回復判断へ引き渡す | DB/Effect/Recovery |

unknownは曖昧な成功ではなく「観測できていない」を表す。必要Capabilityを持たないunsupportedや明示的な拒否とは区別する。SourceがA→B→Aへ戻っても、原Byteの一致だけで中間の改訂やOperatorの履歴を消さない。

### 22.4 DB/NoSQLとTriggerを一つの実行規約に押し込まない

QueryやData Scriptの入力完備性と更新の確定はProviderごとに異なる。RDBでもTransaction分離水準、Snapshot、RLS、Cursor、Paginationに違いがある。NoSQLではPartition/Collection、整合性水準、条件付き書込み、変更Feed、Query能力、反映遅延などが異なる。**一つのRead成功を全件性・最新性・権限の証明として共有しない。**

Target/ProviderのFitでは、少なくとも（a）実際に読んだ範囲、（b）必要な入力集合の確定方法、（c）条件付き更新、（d）Operation重複防止の有効範囲、（e）更新・外部送信のReceipt/独立照合を、Functionが必要とする範囲で比較する。必要としない能力を全Providerへ一律に課さず、必要能力を実現できないTargetを実行可能と判定しない。

DB移行時には旧・新ProviderのOperation適合を、Expand/Backfill/Validate/Cutover/Contractの各段階で再評価する（#4125）。Schedule/EventはこのFitを満たすFunctionへの**起動要求を作る側**であり、入力完備や実Schedulerの資格を与えない。旧Snapshotへの再開、遅着データの差分Run、既公開結果の再確定は別のOperation/Publication判断として#4497/#1130へ渡す。

### 22.5 最初の一件と独立した呼出し証拠

最初のP0は、Ownerが受理・公開し、副作用がないと認定された一Functionを型付きApplication APIと通常のtei CLIから呼ぶ。数量2、単価300、結果600の既存固定Scenarioは利用候補だが、そのScenarioが正式公開済みとは仮定しない。**Effectの宣言がないことを純粋性の証明に使わない。**

実装前に既存のinternal/semantic/capabilityinvoke.Invoke、internal/command.Invoker.Invoke、internal/servicehost.SelectedServiceCarrierInvokerの適用範囲を棚卸しする。前者の宣言構造検査は実装済みだがEntry公開・現在Grantを担わず、後者二つもそれぞれCommand/Host固有の契約である。いずれか一つを万能のLaunch Engineに拡大しない。

同じ意味契約と入力を、（i）Go Application APIの実Provider call、（ii）別OS Processで起動した通常tei CLIの実Provider call、という独立の二試行で観測する。選択先と実呼出し先、Source/Meaning/Entry revision、実ロードArtifact、入出力の意味を照合する。最初に落とす負例は、Entry未公開、必須Input欠落/NULL、現在Grant失効、Provider B選択・A実呼出し、Result本文欠落である。既存#4495 EL-01/04/05/06/08/12と#2514の独立Expectedへ割り当て、第二Fixture正本を作らない。

Evidenceは既存Trace/Build Receipt/Driver Evidenceを参照し、Source occurrenceとrevision、Accepted MeaningとEntry、Targetとselected Provider、actual loaded bytesとactual call、Host current Grant、Operation/Attempt、observed output、Consumer deliveryとdisclosureを、**同じ試行で実際に照合できた範囲**で記録する。SecretやRaw InputをEvidenceへ複写しない。異なるHEAD・Artifact・Consumerの局所PASSを合算しない。

### 22.6 優先順位を変えず、未成立の接合だけを閉じる

- **全体P0**：#4583/#2831のStage1→Stage2実セルフビルド。保存Source、Build Intent/Toolchain、生成Bundle、Windows WebView2の実Consumerを同一世代で検査する。
- **並行P0**：#4495の公開Entry→Host-selected Go Provider→直接API/通常tei CLI。§20のA/B/C層Go Draftの成功をD層の実呼出しへ昇格しない。
- **後続P1**：#2586 RA-2P/RA-3の実ReadとAudience別Consumer、#4198のread-only Lifecycle/Trace図、#1124のSource位置と固定Selection。
- **後続P2**：#4497/#1130のSchedule/Event/Input Closure、#1129/#1174のCommit/Outbox/Recovery、#4194/#4384の外部EKI能力FitをそれぞれOwnerの実試験として接続。

現時点で証明済みなのはCapability宣言の構造に関するpreflightなど限定された範囲であり、D層の製品実Callは未確認である。本節は**設計・実装引渡しのみ**。新Go/CLI/DB/Host/EKI/Studio E2E、正式Schema採用、Owner意味受理はNOT RUN / NOT ACCEPTED。Mock Simulationや局所テストの成功をProduct Q2へ移転しない。

<!-- tei-launch-cutpoint-effect-result-20261114 -->
## 23. Provider呼出し前後の失敗と業務作用の帰属を切り分ける（2026-11-14 実コード再確認）

### 23.1 結論：Resultの不正は「未実行」を意味しない

現行mainの internal/semantic/capabilityinvoke/invocation.go は、Context事前取消とCapabilityのInput/Result/Effect**宣言構造**を確認した後にAdapter.Invokeを呼び、その戻り値をValidateBusinessResultで検査する。これは適切な防御層だが、**Adapterの前と後で拒否の意味が異なる**。Providerを呼んだ後に不正なOutcomeやCapability IDを発見しても、すでに外部Effectが起きた可能性は残る。

特に、BusinessResultにはCapability/Mode/Outcome/Payloadがあり、AdapterのInputとResult Payloadはどちらもanyである。generic層の構造検査に入力値の意味型・NULL許容・単位・出力Payloadの正当性を期待してはならない。既存TestSingleOutputPayloadPresenceIsNotInferredFromResultModeは、単一OutputのPayload未指定を、genericなResultMode検査だけでは誤って拒否しないことを確認している。値の検証は、Ownerが受理したMeaningに結びつく実Provider/境界で別に満たす。

これにより、起動前検査の成功、実Adapter呼出しの成功、Result契約の適格性、Business Outcome、外部Effect Receiptを**独立したClaim**として扱う。Result契約違反後に新しいOperation IDで再試行することは、既存Effect Ownerによる照合なしには許可しない。

### 23.2 実行の中断位置ごとに判定する

| Cut point | 観測と期待する扱い | その場では宣言できないこと |
| --- | --- | --- |
| **C0 事前拒否** | Context事前取消、宣言構造不正、Entry非公開、Input型不適合、Host現在Grant拒否。Adapter call=0を確認 | 未実行はこのAttemptの当該経路に限定。他経路や先行AttemptのEffect不在までは保証しない |
| **C1 Dispatch境界** | Host選択Provider/実ロードArtifact・実呼出し先を同じAttemptで固定。Adapterへ到達したかを観測 | selected ProviderとCapability IDが一致するだけでactual実装が一致したとは言えない |
| **C2 Adapter中の障害** | AdapterがError/取消/Timeoutを返す。BusinessResult成功を作らず、必要ならEffectをunknownとして保持 | Errorや取消をRollback、未Commit、安全な再送と見なさない |
| **C3 Adapter後のResult拒否** | 呼出し後にundefined Outcome、Mode不一致、別Capability ID、必要Payload欠落を検出。Result不適格としてConsumerへ正常成功を渡さない | Provider/DB/外部通知が未実行だったとは言えない。Effect OwnerのReceipt照会を優先 |
| **C4 Result形の適格** | BusinessResultの宣言上の形が適格であることを確認。Input/Output値の意味・業務不変条件は別の契約で判定 | Result shape合格から実DB Commit・開示・Consumer受領を推測しない |
| **C5 Effect/Delivery観測** | Commit、Outbox、通知ACK、独立Read、Consumer受領を各Ownerの観測と結ぶ | Commit成功と通知成功、送信と開示可能、旧版の受領と現在資格を同一視しない |

この表は全Target共通の新しい固定状態機械ではない。すでにあるCommand/Effect/Recovery契約に、事故が起きた地点を記録するための試験観点として適用する。純粋Functionは再評価可能な場合があるが、Effect宣言がnilという理由だけでpureと認定しない。

### 23.3 コード責務の最小分離

- **capabilityinvoke.Invoke**：宣言構造の事前拒否とBusinessResultの形の検査を担当。現行InterfaceはProvider選択の正本、Host Grant、実DB Receiptを持たず、これらを生成しない。
- **command.Invokerの既存境界**：CommandのAuthorization、Lifecycle、Effect等の担当範囲を棚卸しする。ReferenceAuthorizerの許可を本番Host Grantとみなさない。ここへ一律のScript公開機能を押し込まない。
- **servicehost.SelectedServiceCarrierInvoker**：Host generationと実Service Provider route/Artifactを固定する既存実装として参照する。ただしService Carrierの契約であり、業務FunctionのEntry公開やResult意味検証を済ませたものではない。
- **#4495 Product接合**：公開pure EntryとHost-selected actual Go Adapterの同一性を、既存Composition/Provider側の実Call証拠により照合する。BusinessResultの値が同じという理由だけで実Providerを同定しない。

Adapterの戻り値を巨大なTrace Envelopeへ拡張したり、genericなResult検査に全てのData型/Authority/Receiptを集約したりする前に、既存Host/DriverのEvidenceが同一Attemptを結べるか棚卸しする。

### 23.4 実行する最小の一因子反例（独立Expectedは既存Owner）

| 既存Caseへの追加検査 | 故障注入 | 期待する観測 |
| --- | --- | --- |
| EL-05 / ACD系 | 誤ったInput宣言と事前取消 | Adapter call=0、BusinessResultなし |
| EL-04 | Provider B選択、Provider A実呼出し、Resultはどちらも同値 | 実Provider不一致を拒否。C1でactual Call Witnessを要求 |
| EL-12 | Adapter呼出後に別Capability/未定義Outcomeを返す | Result契約違反、Adapter call=1。業務Effectの不在は推定しない |
| EL-09 / TR-17 | Adapter中にCancel/Timeout、または結果返却後にDeadline超過 | Operationの実行・作用・取消のそれぞれを別に扱う |
| EL-10 / TR-22 | Commit直後にACK喪失、Result拒否を契機に再送しそうになる | 同一OperationのReceipt照合。証明できなければ再送停止 |
| CL-10 | Valid Resultだが実Output値のMeaning/型や開示先Audienceが不適合 | generic Result形と業務意味／Consumer受領を別判定 |

最初は既存のTestUndefinedOutcomeIsExecutionContractError、TestAdapterCancellationErrorDoesNotBecomeBusinessOutcome、TestSingleOutputPayloadPresenceIsNotInferredFromResultMode、TestMalformedInputOrEffectDeclarationNeverDispatchesAdapterをInventoryとして利用する。必要な独立Witness/負例を#4495のGo focused testと通常tei CLI実プロセスに追加し、実DB・通知・Process killは#1174/#1129/#4497の別Gateへ委ねる。Source/Meaning/Entry/selected Provider/loaded Artifact/actual Call/Attempt/Result/Effect/Consumerの同一世代を確認できたところだけPASSとする。

**状態と停止線**：本節は現行Goコードに基づく検査・引渡し設計。新しいGo試験や製品CLI起動、実Provider／DBのEffect検証、正式Schema採用、Owner意味受理は本節の追記ではNOT RUN / NOT ACCEPTED。全体P0のStudio Stage1→Stage2と、並行P0の公開pure Entry→実Go Provider→通常tei CLIを変更しない。

<!-- tei-scriptlaunch-cli-selfbuild-plugin-contract-20261114 -->
## 24. CLI起動からTEI主導のプラグイン自己構築へ接続する（2026-11-14）

### 24.1 目的と受入の分離

[セルフビルド #2831](https://github.com/hat47x/tei-platform/issues/2831)の11月14日更新と[CLI先行の製品計画 Draft #4676](https://github.com/hat47x/tei-platform/pull/4676)に従い、**初期の実質的なセルフビルドはTEI CLIを入口にしてよい**。MCPは同じ型付きApplication Operationを使う任意の別入口とし、GUI・Wails・WebView2を初回検証の必須条件にはしない。Studio Desktop Stage1→Stage2→Windows Consumerは引き続き最終的な独立製品受入である。

Script Launchの役割は、受理されたFunctionの定義変更、TEIによるコード生成、実Builder、実ロードArtifact、Host-selected actual Provider呼出し、独立Consumerの結果受領を、同じSourceと意味の版に関連付けて検証すること。*.tei.md が固定Go Functionをdelegateするだけ、図表が実装に寄与しない、Stage0 ShellがGo Buildを二度行った、という結果を実質的なTEIセルフビルドの証拠にしない。#4495の公開pure Entry検収と#2831/#4675の自己構築検収は独立して保持する。

### 24.2 起動契約から再帰的な生成へ至る最小経路

| 段階 | 実際に確認すること | それだけでは証明しないこと |
| --- | --- | --- |
| L0 Source/Meaning | *.tei.mdの図・表・Ruleを実Readerが読んだByte/Revision、意味IDと契約、Source位置。未対応Readerはunsupported | ファイル名、Previewや構文強調だけでMeaning受理 |
| L1 TEI Codegen | Rule/型/Graph関係の意味変更が、生成Go等の実装と独立Expectedによる実行結果を変える。Layout-onlyは意味不変 | 固定Go delegateの薄いWrapperをTEI生成実装と数える |
| L2 Build/Plugin選択 | 実Stage1 Processと選択Builder、実消費したSource/Toolchain、生成PluginのArtifact member/Digest、親子Attemptの接続 | Stage0の二度Build、宣言上のDigestだけで再入を証明 |
| L3 Entry/Actual Call | 生成された公開pure Entryを通常製品tei CLIから起動し、Hostが選んだ実Provider/Artifact、Result本文を観測 | 宣言・収録・Mock・Load成功だけで実Callに合格 |
| L4 再帰的な自己構築 | 前Stageが生成した実CLI/Pluginの一部が次Stageの生成・実行を担い、実Childと独立Expectedを比較 | Plugin一部品の再生成を全Studio/全TEI自己構築に加算 |
| L5 異質Consumer | 後続Studio/Windows、MCP、外部HostではEntry/実Call/現在Grant/受領・開示を独立確認 | CLI成功を別Targetの製品成功へ自動移転 |

最初は副作用のないRuleまたはGraphを利用した小Functionを選ぶ。定義の一か所を変える→実生成コードが変わる→通常CLIで独立Expectedのとおり動作が変わることを確認し、次に同じ意味契約を持つPluginの実選択/実呼出し、さらに生成Pluginの次Stageでの実利用へ進む。新Graph Compiler・Runner・Hostは前提にしない。

### 24.3 上位Pluginの公開図解を契約に従って再利用する

下位Pluginが、上位Pluginから**契約により公開された**図・モデル参照・説明・制約を継承的に利用できることを要件とする。継承するのは利用を許された意味と表示情報であり、上位の非公開Source・内部Hook・実行権限・現在Grantではない。

利用時には上位Contract/VersionとDisclosure Scope、元Subject/Relation/Edgeの安定ID、Source/Projectionの由来、Representation Loss、意味上の不変条件、選択Provider/Targetの適合範囲を追えるようにする。下位は公開された図解を参照・拡張できるが、表示用Layout変更だけで上位Accepted Meaningを改訂しない。公開撤回、上位Contract改版、関連SourceやProviderの変更では必要な依存部分のみ失効・再検証する。A→B→Aで同じByteに戻っても旧Grantや実Callの合格を自動復活させない。

上位の図がread-onlyなら、下位Pluginの画面操作やAIが元Sourceへの編集権限を獲得しない。書込み可能な場合もSource span/Revision/Scopeを固定したChange Proposalと既存Preview→Resolve→Admit→Commit→Observeを通す。図を参照できること、Meaningを受理できること、Providerを実行できること、Consumerに開示できることは別の資格として#951/#2497/#4198/#1124へ引き渡す。第二の図解Registry・Authorityは追加しない。

### 24.4 Plugin自己構築と定義簡素化を別指標で測る

[Plugin自己構築計画 Draft #4675](https://github.com/hat47x/tei-platform/pull/4675)にある評価分母を再利用し、Script Launchは**実呼出しのEvidence**を提供する。Function/Rule/Plugin ContributionをTEI意味定義が動作を決める対象、Go/外部Providerへ委譲した対象、未対応対象に区分する。生成Goの行数、ファイル数、成果物DigestだけからTEI自己構築率を計算しない。

定義の簡素化は同じ独立Expectedを保った上で、手書きGo/TS・重複設定・変更箇所・手修正・読み戻しやすさを二つ以上の改訂で比較する。NULL、単位、Effect、Audience、版の意味が失われた短縮は改善とは呼ばない。上位公開情報の参照により複製を減らした場合も、出典版の追跡と失効条件を満たして初めて成果とする。

### 24.5 実装順と独立反例

最初の製品起動実装は、#4495の受理済みpure Entry→Host-selected actual Go Provider→通常tei CLIである。*.tei.md実Reader/Role/CodegenのOwnerは#2621/#2620/#4359/#1121、Builder再入は#2831、Plugin構成と指標は#951/#4675、Desktop Stage2は#4583に残す。MCP/Studio/外部Hostは同じApplication APIの別入口として後続で独立検収する。

| 反例（既存#1180/#2514のScenarioへ引渡し） | 不合格と判定すること |
| --- | --- |
| 未対応Reader | *.tei.mdの存在だけで実Loader/Meaning受理をPASS |
| Wrapper-only | 図表・Ruleの意味を変えても生成Goの振る舞いが変わらないのにTEI-nativeと採点 |
| 偽の再入 | Stage0の外部Shellだけが二度Buildし、Stage1から実Builderへの呼出しがない |
| Provider不一致 | Plugin B選択・実Call A、結果が同じため見逃す |
| 公開情報の越境 | 上位の非公開図・Source・Scopeを下位へ継承したと称して開示 |
| 局所失効不良 | Layout-onlyで意味再Build、上位Contract改版で旧実行資格を維持 |
| 失敗位置の混同 | Adapter後Result違反を未実行とみなし、Effect確認なしに再送 |
| 偽の簡素化 | Go側へ意味を移し、試験の分母を減らし、NULL/Effectを弱めて改善と採点 |

**状態**：本節は設計・実装/検収への引渡しのみ。正式*.tei.md Reader、TEI-native Codegen、実CLI E2E、CLI Stage1→Stage2、Plugin図解継承、MCP/Windows Consumerの新しい実試験、Owner意味受理はNOT RUN / NOT ACCEPTED。CLI-firstとDesktop自己再構築は互いの成果を代用しない。

<!-- tei-scriptlaunch-actual-entry-implementation-ticket-20261114 -->
## 25. 最初の製品Entry実装をGoの接合箇所と受入試験へ分解する（2026-11-14）

### 25.1 静的に確認した既存実装と未接続箇所

前節までの設計を増やすのではなく、現行mainの実コードを起点に最初のImplementation PRを小さく切る。

| 既存入口／Go実装 | 使える範囲 | Product実行の不足 |
| --- | --- | --- |
| cmd/tei/main.go と cli_contract.go | 通常tei実Processのコマンド分岐。commands Discoveryはselected-read-only-commands限定 | 新しい製品Entryを既存のread-only一覧や参照CLIと偽装しない |
| cmd/tei/cli_view.go | -command/-execute はapplicationview.CommandPlan→command.Invokerへ接続。ReferenceExecutor、ReferenceAuthorizer、MemoryUnitOfWorkが基本 | Refの結果をHostが公開したpure Entry／Host-selected actual Go Providerの証拠にできない |
| internal/semantic/capabilityinvoke/invocation.go | 宣言の形を事前検査してAdapter.Invokeを呼び、返却後のBusinessResult形を検査 | Adapterの選択・実ロード・Entry公開・入力実値・現在Grantは外側で必要 |
| internal/servicehost/service_carrier.go と application_route_source.go | Host generation、既存選択済みRoute、物理Service Providerを実Invokerへ束縛 | Service CarrierのJSON/process契約を業務pure FunctionのEntryと無断で同一視しない |
| cmd/tei/cli_self_build.go と cli_self_build_outer.go | 子Process、Build Intent、子の読み込み宣言、Artifact byte照合などの独立観測。Outerのqualifiedは明示false | Stage1実Processが意味に基づいてStage2を再生成した証拠ではない。子を起動した事実とBuild合格は別 |
| internal/buildintent/intent.go | go-command/go-packageのRecipe定義とBuild Intent検査 | Subject.Kindの現行Plugin制約と実Builder/ArtifactSetの対応を解消するのは#2831/#1080であってLaunch側で偽装しない |
| internal/workspace/loader.go | 現行*.teiの実Parser・Workspace Load、管理対象ファイルとReadByLoaderを区別 | *.tei.mdが管理されていても実Language/Role Readerで解釈済みとは限らない。#2621/#1018のGap |

**最初の純粋なProduct Entryの選定**は、現行Reference WorkspaceのCapabilityをInventoryし、(a) Owner受理、(b) 公開許可、(c) Effectを含む実依存の検査済み純粋性、(d) 対象Go Provider/Host/Target、(e)独立ExpectedとInput Typeが揃う一Functionを指定するところから始める。数量2×単価300→600はPressureとして使えるが、例示値やEffect nilだけで選定完了とは扱わない。適格な候補が存在しない場合はEntry未受理と記録し、純粋性・公開契約の受理を先行させる。

### 25.2 最初の二つの差分を分離する

**実装A：型付きApplication APIからProduct pure Go Providerを実呼出し**（#4495/#3422/#951）。既存Compositionが選択したProvider/Artifactの現在版を固定し、Host-owned Admissionで公開Entry/Grant/Inputを検査する。Adapterの選択とactual callを同一Attemptで観測し、既存capabilityinvoke.Invokeの事前宣言/事後Result検査へ渡す。選択B・実呼出A、Entry非公開、失効Grant、誤ったInput実値がProvider call0で拒否される場合と、実呼出し後のResult不正がcall1で拒否される場合を分ける。意味型の判定やCurrent Grant発行をgeneric Adapterへ追加しない。

**実装B：同じ公開Entryを通常製品tei CLIから実呼出し**（#4495/#1158）。Go APIが合格した後に、通常製品バイナリの別OS Processから同じApplication Operationへ到達させる。現行tei view -executeはreference実行のまま保ち、Product実行をReferenceモードへ黙って混ぜない。CLIの正式なコマンド名、入力表現、Discovery範囲は#1158/#4495の実Contractとレビューで採否判断し、未採用の仮コマンド構文を文書から仕様に昇格させない。CLI stdoutのJSON一部一致だけでなく、実Host/Provider/Source/Artifact/Attempt/typed Result Bodyと独立Expectedを確認する。read-onlyのcommands Discoveryに、実行可能な製品Operationを無断追加しない。

両差分は同じContract/Fixtureを使うが、実Go APIと別OS ProcessのCLIで**異なるAttempt**を取得する。両方が同じMeaningを実装したと検査し、同じAttempt IDだと偽って統合しない。暫定Reference CLIが600を返したことを、Product Entry D層の成功とみなさない。

### 25.3 受入票を最初に確定する

#4495 ELと#1180/#2514の既存Expectedに、以下を具体的な一因子試験として割り当てる。

| 試験 | 故障注入・実入力 | 判定条件 |
| --- | --- | --- |
| A-01 / EL-01 | Function存在、Entryを公開しない | Provider call0。Discoveryで見えることと実行可能性を分離 |
| A-02 / EL-05 | required missing／明示NULL／0／未取得を各々別Inputとする | Inputの意味と拒否を区別。generic宣言検査だけで通さない |
| A-03 / EL-04 | selected B、actual A。両者のResultは同じ600 | 実Provider/Artifact不一致なら必ずFAIL |
| A-04 / EL-07 | PrepareでGrant有効、Invoke前に失効 | Host現在Grantで拒否。外部入力のrole文字列は信用しない |
| A-05 / EL-12 | Adapterがcall1後に別Capability／未宣言Outcome | Result契約エラー。Effectなし／安全Retryと主張しない |
| B-01 / EL-02 | Go API正常、製品CLIがReference/Mockへ誤接続 | CLIの実Provider/Bodyが一致しないのでFAIL |
| B-02 / EL-03 | Source/Contract/Artifactの一つだけ改版、旧CLIを実行 | 旧資格を自動再利用せずstale/unsupportedを明示 |
| B-03 / EL-06 | CLIからHost actor/Grant/Providerを注入 | Hostが承認していない値をAuthority/Selectionへ昇格しない |
| B-04 / EL-08 | CLIはExit0だがBodyなし／型が不正 | Product Consumer資格はFAIL |

技術Failureが呼出し後に発生したときは、既存internal/failureのKind、Retryable、EffectUnknownをConsumerに伝える。特にLookupFirstやEffectUnknownをGo error一つへ潰さない。初回pure Functionでは実Effect Receiptの証明を要求しないが、Effectを持つFunctionへの拡大時は#1129/#1174のReceiptと再送Policyを別に受理する。既存Failure Contractを二重定義しない。

### 25.4 セルフビルドへの接続は、製品起動A/Bとは別票にする

[実行図・継承・自己構築のmain設計§24〜27](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)と#4675/#4676を再利用する。最初のB0は現行Readerで解釈できるSource/Contractから開始し、*.tei.md Readerは独立のL0未完として明示する。生成部品の意味変更→実Target動作変更を確かめた後、既存tei self-buildのChild/Builder/Artifact照合を利用してCLI Stage1→Stage2を実現する。

- **Sourceの意味が動作を支配**：Graph/Ruleの意味に関わるEdgeや条件を変更すると生成コード・結果が変わり、Layout-onlyなら意味が変わらない。固定GoラッパーのResult変化なしはFAIL（#2831/#2514）。
- **Builderの実再入**：Stage1実Processが選択Builderと入力を実消費し、生成したStage2 CLI/Pluginが実際に次の検査を行う。tei self-buildの子Process起動/qualified=falseだけでは成立しない。
- **Plugin由来の意味**：上位が公開したFacet/図面を下位が適合Scopeで使い、実Targetで必要なObligationとVersionを保つ。ただしFacetの参照可能性はProduct Entryの公開/実Grant/実Callを許可しない（#4198/#951）。
- **TEI由来の実装割合**：処理・RuleごとにTEI生成／外部Go委譲／未実装を分け、２改訂で定義の短縮と実独立Expectedを比較する（#4675）。

### 25.5 最小PR/Owner割当と終了条件

| 順序 | 担当と変更候補 | PR単位で確認すること |
| --- | --- | --- |
| 0 | #4495/#951：公開pure EntryのOwner選定、既存Selection/Host/Adapterのコード棚卸し | 固定Subject/Source/Contract/Providerの一致した設計票。採用前なら実装BLOCKED |
| 1 | #4495：型付きApplication API→actual Go Providerの小差分。internal/semantic/capabilityinvokeは既存検査を再利用 | A-01〜05のGo focused testと独立Call Witness。新Runner/Registry不要 |
| 2 | #4495/#1158：cmd/tei/main.goの既存CLI入口を適切に拡張し、通常tei CLI実Processへ結線 | B-01〜04、実Input/Output/Failure、Mock・Referenceの偽PASSなし |
| 3 | #2831/#2621/#1121：現行Sourceによる意味あるCodegen→Builder/CLI Child→Stage2 Pluginの最小再入 | Source変更の実動作差、Stage1実Child、Artifact/実Consumer、委譲のみを除外 |
| 4 | #4583/#1824：非Plugin Studio Build Intent→Stage2 Windows Wails/WebView2 | #2831のCLI局所成功と別の受入。実Windows Consumerを観測 |

完了とするのは、一つの受理済みpure FunctionについてA/Bの両入口を実行し、selected Providerとactual Providerが同じであること、入力・出力の意味とSource/Artifactが一致すること、独立Expectedの正負例が判別できることが**同一HEADの実試験**で確認された範囲だけである。初期CLI先行の意味実装とDesktop製品Stage2は別成果を保持する。

**状態**：本節は現行mainの静的コードInventoryと最小実装引渡し。新Product CLI ABI、公開Entry、実Codegen、実Provider、*.tei.md Reader、Stage2、Windows、実DB Effect、Ownerの意味受理は今回の文書変更ではNOT RUN / NOT ACCEPTED。実コードPRに着手したとき、選択した具体的なMeaningと正負Fixtureを改めて検収する。

<!-- tei-launch-placement-local-server-20261114 -->
## 26. CLI・Studio従属Server・Pluginの実行配置とSession世代を接続する（2026-11-14）

### 26.1 意味の共通化と配置の選択は別契約とする

2026-11-14のユーザー方針を受け、**ローカルStudio DesktopはClientが従属Serverを子Processとして起動し、IPCで操作する構成を製品設計の基本経路**とする。一方、実装・運用上の採用資格、単一実行ファイルWorker/別Server成果物、IPC方式の選定は実試験で確定する。[ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)と[Studio配置比較 #4635](https://github.com/hat47x/tei-platform/issues/4635)の実測を経て採否を確定する。Script Launchでは、**共通のOperation/Entry/Provider契約を使うことと、Client/Serverを必ず同一Processまたは別Processにすることを分離**する。

CLIの実行をWailsに依存させない。現行Goの共通Application OperationはTransport-neutralのままとし、Goパッケージの依存はAdapter→Operation→既存Ownerへ向ける。プロセス選択はHostの構成条件であり、業務Function DSLにGo main、子Process、HTTP、IPCを露出しない。TEIの共通Execution Serverを独立した業務Hostとして新設せず、Studio子ServerはStudioのSource/Build/Modelサービスの配置形態、外部Targetは既存.NET/Java/Go/WASM等Hostに責務を残す。

| 利用入口 | 起動・配置の原則 | 証明する対象 |
| --- | --- | --- |
| ローカルtei CLI | 原則プロセス内で共通Application APIを呼ぶ。軽量読取り・pure評価に常駐Serverを要求しない | 実Provider選択、Source/Contract/Artifact、typed Result、現在の操作資格 |
| CLIの隔離/共有処理 | 必要なOperationに限り、明示したローカル子Worker/Serverまたは既存接続先へ委譲可能とする。黙ったAuto Spawn/Remote切替をしない | Peer実体、Endpoint専有、Protocol/Plugin世代、委譲先の実Call/Failure |
| Studio Desktop | ローカル時はWails Native Client→薄いGo IPC Client→従属子Serverを基本経路とする。ClientはWindow/未保存Buffer/Pin/描画即応を保持 | Studio ServerとWindowの独立Process・実IPC・Source/Artifact・対象の資格 |
| Studio接続型/Web/MCP | 明示TargetのHTTP/IPC/stdio等Adapterから同じApplication API。接続先ごとに権限・開示・現在世代を検査 | 同じ意味結果が同じ受領資格を意味するわけではない |

Studioの既存Wails Native同一Process実装は性能と障害時の対照であり、ローカルDesktopの子Server設計方針を初期値として残す。#4635の配置候補はA（Native一体）、B0（同じDesktop実行ファイルからself-spawn Worker）、B1（別Server Artifact/loopback HTTP）、B2（別Server Artifact/Named PipeまたはUDS）。**配置B0/B1/B2は#4583のセルフビルドB0/B1/B2/B3と別の番号体系**であり、受入票で混同しない。Loopback HTTPとOS IPCの優劣は測定前に決定しない。

### 26.2 子Processを選ぶときに実際に固定する情報

次の情報は既存Host/Build/Plugin/Operationの証拠に対応付け、第二の万能EnvelopeやRegistryを増設しない。

| 時点 | 必要な照合 | 不一致時の扱い |
| --- | --- | --- |
| **Spawn** | 起動元Process/実Child image・Digest・argv・Owner、作業ディレクトリと隔離、Endpointの新規生成・専有 | 見つかったポートや同名Processを自分の子と推定せず拒否 |
| **Handshake** | Client/ServiceのProtocol適合、Application Operation契約版、Server generation/Build Artifact、Host設定したWorkspace/Target | 古いService・互換外Protocolを拒否。UpdateやIn-processへの黙ったfallback禁止 |
| **Plugin Resolve** | 既存Plugin Lock、Dependency/Contribution、Target/Scope、Server側がロードできたPackage/実Provider Member | Client側にあるManifestや選択名をServerで実Load済みと扱わない |
| **Prepare/Admit** | 公開Entryと意味版、Source/Subject/expected revision、入力missing/NULL、現在Host Grant、Operation identity/Deadline | Protocol接続済み・Server ReadyでもProvider call0が必要な拒否は残る |
| **Invoke/Observe** | 実Attempt、selected Providerとactual loaded Provider/bytes、BusinessResult、Effect Receipt、Consumer受領 | ACK/Exit0/HTTP200、PID生存、同値Resultだけで業務成功にしない |
| **Restart/Upgrade** | 旧世代の処理・Source/Artifact/Plugin lock・Operation/Attempt/Receipt・Client Pinの再照合 | 旧Replyの現在採用、未知Effectの自動再送、旧Grantの復活を禁止 |

Studioの子Serverを再起動するとき、Clientの未保存Buffer・Source Selection・PinはClientに保持してよいが、古いServer Generationの返信を現行Workspaceへ投影しない。進行中のBuildやDB処理は、終了通知と実Effect確定を区別して既存Receipt/独立Readへ渡す。Workerの自動再起動が必要でも、業務Operationの再送Policyとは別である。

### 26.3 Plugin Managerを共有しても、Process内の実在庫は共有しない

共通化するのはPluginのContract、選択規則、依存、Version/Lock、公開Contribution/文書、Target Fitと診断である。同じGoライブラリをCLIとStudio子Serverに組み込むことはできるが、**実ロード済みObject、インメモリCache、認証済みContext、現在Grant、Process固有のProvider実体はProcess間で共有されない**。

Pluginの段階も区別する：Packageの発見・インストール、Contract/Dependencyの解決、Buildへの包含、Server起動時/Operation時のLoad、実Provider Call、Effect/Consumer観測。PluginがEditorに存在するだけではServer Runtimeに搭載済みではない。上位Pluginの公開図解/Skill説明も実行能力や権限ではない。Plugin文書は人間とAIが共に読める共通の短い入口と、依存する上位Contract/公開Manualへの版付き参照を持つが、非公開Sourceや内部Grantは展開しない（#951/#4198）。

同一Build内への静的合成を選ぶPluginは、Packageを変えると実行ファイルを更新する必要がある場合がある。Child方式を選んでも、PluginのHot Reloadや独立Updateが自動で成立するわけではない。初期は選択Lock/実Build ImageとServer Generationの一致を優先し、UpdaterやHot ReloadはVersion互換・Rolling/Drain・Rollback・Artifact署名を独立実証してから採否を決める。旧Plugin世代に紐付く実Attemptを、更新後の新Provider呼出しと混同しない。

### 26.4 敵対的レビュー：便利な構成を既定にしない

| 候補 | 利点 | 棄却または保留すべき条件 |
| --- | --- | --- |
| CLIも毎回StudioのWails Serverを起動 | GUIと同じProcess boundaryを使える | CLIにWailsが混入、Cold Start/Memory/配布・更新が重く、Reference用途でも必須なら棄却 |
| 全CLIが一つの常駐Daemonを共有 | Cold Startを削減し得る | Workspace/Principal/Plugin Lockの衝突、古いServer/Artifact、孤児Process・誤った実行権限の混線を防げないなら採用しない |
| CLIは常にin-process | 単純・高速・単一Go Binary | 不信任PluginのCrash隔離、長時間Jobの切断・資源回収、別Hostへの委譲が必要なOperationには不足 |
| Studioの子Serverを基本経路とする | Clientと業務Serviceを分離し、Provider更新や障害の影響を局所化し得る | 実Child IPC・Peer/Version/復旧とNative対照の性能・総Memory・配布を検証するまでは製品実装の合格を宣言しない |
| 通信失敗時に別経路へ自動切替 | 一見利用継続できる | 対象・Source・Scope・Effectが変わり、二重実行や権限越境が生じ得るため原則禁止 |

Child方式のEndpointはLoopbackに置くだけで安全としない。OS Pipe/UDSでは実Peer/ACL、HTTPではBind Address/Origin/許可範囲・CSRF、共通にChild Image/一回限りの接続情報・世代/Versionを確認する。具体的なIPC形式は実測による#4635の判断とし、Script Launchで新しいwire schemaを確定しない。Wails Rendererから任意のOS PipeやサービスMethodへ直接接続させない。

### 26.5 最小の横断E2Eと優先順位

**全体P0は#2831/#4583のCLI先行TEI意味実装と最終Desktop Stage1→Stage2を維持**し、並行起動P0は#4495のpure公開Entry→Host-selected actual Go Provider→型付きAPIと通常tei CLIである。ローカルChild構成の全面採用やUpdaterをこれらの新しいHard Gateにしない。

最初の配置比較は#4635のRead-only ListWorkspaces/InspectSubject/ValidateWorkspaceを、同じWorkspace/Source/Subject Revisionで直接Go APIと実Child IPCから呼び、成功/失敗・実Content/Source/Provider、子ProcessとClientの対象固定を比べる。次に公開pure Entry一件をIn-process CLIと子Serverで比較し、実Provider/Contract/Resultを一致させ、異なるAttempt/Processとして記録する。MCP/Remoteは別Consumerとして後段へ残す。

既存#4495 EL、#4635のA/B0/B1/B2、#1180/#2514の独立Expectedへ次の反例を引き渡す。新しいScenario正本を作らない。

| 対照 | 不合格条件 |
| --- | --- |
| CLIのWails独立 | cmd/teiまたはinternal/operationsのGo依存にWails/HTTP Serverの必須実装が混入 |
| 古いChild接続 | ChildのPID再利用・Endpoint乗取り・Protocol/Plugin Lock不一致をReadyだけで採用 |
| Actor/Workspace越境 | CLI引数・Wails JS値がServer側のWorkspace/Grant/Provider選択を決定 |
| Plugin更新 | Package更新後も旧Image/Load済みProviderを新Versionとして実呼出し |
| Client復元 | Server再起動後、旧Pin/旧Replyを現在の選択へ結び、古いOutputを採用 |
| Effect不明 | ChildがCommit後にCrash、Ackなし。新Attemptで無条件再送 |
| Source-only成功 | *.tei.mdの説明文だけReadし、実Reader/意味生成/Provider実Callを済ませたと表示 |
| 通信同値の誤判定 | 同じ値を返したがactual Provider BではなくA、Artifact版・Disclosure/Receiptも不一致 |

**Owner**：#1158/ADR-0048が共通APIと入口、#4635/#1824がStudio Child/IPC、#951/#1251がPlugin選択・Load/配布、#4495/#4502がEntry/Provider実呼出し、#2831/#4583がBuilderとセルフビルド、#1129/#1174がEffect/Recovery、#1180/#2514が独立Expectedを所有する。Studio子ServerはTEIの全Targetへ強制しない。ここでの結果は現状確認に基づく実装引渡し案であり、新Child IPC E2E、CLI連携、Performance、Plugin Hot Reload、Server公開安全性、実Provider/DB作用の受理はNOT RUN / NOT ACCEPTED。

## 27. 起動と継続実行を、版・権限・観測の異なる寿命に分ける（2026-11-15）

### 27.1 起動要求の形成は、業務実行の許可ではない

前節までのFunction／Entry／Trigger／Invocationという区分を維持し、起動を「準備」「入場」「実呼出し」「結果の利用」の四つの確認に分ける。これは新しいLaunch Engineや四状態の共通Runtimeを設ける提案ではなく、既存Application API、Capability Invocation、Host Authority、Run/Effect、Consumerへの**検収の切り口**である。

| 確認する境界 | 必要な根拠 | 成立しても言えないこと |
| --- | --- | --- |
| **Prepare**：起動候補を構成 | Owner受理済みFunction/Contract、公開Entry、具体的な対象と型付き入力、Source/Meaning revision、選択されたComposition | 現在Grantがある、Providerを呼んだ |
| **Admit**：実行直前に許可を判定 | 実Hostによる現在Principal/Scope/Grant、Targetとexpected revision、期限・取消、実行先で利用可能なArtifact/Resource | Effectが起きた、Resultが正しい |
| **Invoke**：選択実装へ到達 | selected Providerとactual loaded/linked Provider/Artifactの一致、実Call Witness、Attemptの識別 | Output Bodyの完全性、Commitの確定 |
| **Observe/Disclose**：結果を検証・開示 | typed Outcomeと実Body、必要なら独立Receipt/Read、現在Audience、固定したWorkspace/Subject/Window世代 | 他Target・別Attemptでも同じ資格がある |

不在・明示NULL・0・未取得・非開示の違いは、入力の準備から実Result確認まで失わない。Previewで「実行できる可能性がある」と分かっても、Admitは実呼出し直前に行う。公開Entryの有無、Host Grant、Effect可否の判定をUI、AI、Pluginの自己申告だけへ委ねない。実Adapter呼出し前の拒否はcall=0として記録し、call=1の後に不正Outcomeや通信断が生じても「未実行」「安全な再試行」とは断定しない。

### 27.2 一つの起動には、異なる時点の版が関与する

全要素を巨大なExecution Contextへ複製したり、単一のWorld Fingerprintだけで現在資格を代表させたりしない。既存Ownerが保持する識別子・Evidenceを照合する。

| 寿命の異なる対象 | 起動で固定・再照合すること | 主担当 |
| --- | --- | --- |
| **業務のSourceと意味** | 実読取Source byte/occurrence、Accepted Meaning/Contract版、Entry公開版、対象ID・期待版。A→B→Aでも過去の受理を無条件復活させない | #2621／#4502／#4495 |
| **配備した実装** | Composition/Lock、選択Provider、Build Artifact member byte、実LoadしたImage/Provider。契約版一致と物理同一性は別 | #951／#943／#1251 |
| **現在の実行資格** | Host側Principal、Target/Scope/Grant、必要Resource、期限、Effect入場とCommit直前の資格 | #1118／#1129／#1174 |
| **利用者側の表示・開示** | Workspace/Subject/Selection epoch、Server generation、Consumer Audienceと開示時点。旧Replyを現在の操作結果へ採用しない | #1824／#4515／#2516 |
| **再送・復旧** | Trigger occurrence、Operation ID、Attempt、実Effect Receipt、外部Task/Delivery IDを別々に記録 | #4497／#1130／#1174 |

特にStudioでWorkspace Aの読み取り中にWorkspace Bへ切り替えた場合、後着のAの応答はBの画面へ反映しない。ただし、表示を破棄することは既に開始した業務Operationの取消でもCommitの巻戻しでもない。逆に、プロセス再起動で同じ画面を復元できても、古いSource/Grant/Plugin Lockによる実行資格は復活しない。

### 27.3 プロセスを再起動できることと、Invocationを再実行できることを区別する

CLI直接呼出し、Studio Native、必要時のChild Backendは同じ業務契約の異なる物理経路である。#4635における従属Childは比較・将来の選択肢であり、現行P0のWails Native同一ProcessとCLI Directを置き換えたわけではない。§26の「子Serverを基本経路とする」は目標構成の検討として読み、実測・Owner採否まで製品の標準配置を変更しない。

実Childを使う場合、親が監視するのはProcessの生成・生存・停止・孤児化であり、子または選択Hostが検証するのはProvider実行とEffectである。HandshakeでProtocolやPlugin Lockの互換が分かっても、個別Entryの現在Grantや対象の現在性は保証されない。再接続後に旧Replyを表示するかどうか、失敗したOperationを再送してよいかどうかは別の判断となる。

故障後の扱いは既存Failure/Receiptに従う。実Call前の確実な拒否、Call後のResult不正、Commit後ACK喪失、通知のみ失敗、Effect不明を区別し、unknownなら照会を先行して無条件再送しない。再試行可能性はOperation IDだけでなく、同じTarget/Subject/Meaning/Artifact/Effect契約の下で既存Ownerが保証する範囲を条件とする。単なるtimeoutやOS exit codeから重複実行の安全性を推測しない。

### 27.4 Triggerを追加しても、起動の保証を作り直さない

Manual/UI/CLI/MCP/AI、Schedule、Event、Batch/EKIは、同じ公開Entryに対して具体的なInvocationを準備する**別の契機**として扱う。Trigger occurrence、要求配送、Admission、Run開始、業務Effect、Consumer受領は別事実である。定時発火しただけで以前のGrantを使わず、Eventが届いただけでTx後の通知を送らず、外部Taskが完了しただけでBody/Receiptを確認済みにしない。

ScheduleのTZ/DST・missed-run、Eventのbefore/within/post-commit、Batchの入力配送やResource/Effectの表現可否は、それぞれ#4497/#1129/#1130の専門契約を参照する。Target側で表現できない引数、Scope、期限、Effectはnot-representable/unsupportedとして止める。Triggerを実装するために新Scheduler、Broker、Job Registry、TEI共通Hostを加えない。AI提案、Macro公開、MCP tool発見も権限の発行ではない。

### 27.5 次の最小差分と独立検証

既存#4495のEL-01〜12、#4497のTR-01〜12、#4635の配置比較、#1180/#2514の独立Expectedを使う。新しいScenario IDや第二Test Runnerを追加せず、**各受入を同じ具体的Source・契約・実Build・実Call位置でつなぐ**。

1. **最初の一機能を受理する**。現行Workspaceのpure Functionを棚卸し、Ownerが受理した入力型・Effect範囲・Entry公開・選択Go Providerを固定する。Referenceの「2×300=600」やEffect未宣言をpure認定に転用しない。適格な公開Entryが無ければその不足を先にOwnerへ返す。
2. **Product typed APIで実Go Providerを一度呼ぶ**。Prepare/Admitの失敗はcall=0、selected B→actual Aは値が同じでもFAIL、呼出し後Result不正はcall=1とし、actual Provider/ArtifactのWitnessを残す。既存capabilityinvokeの宣言前後検査を利用し、Grant IssuerをAdapterへ移さない。
3. **通常tei CLIを別OS Processとして呼ぶ**。同じFunction契約と独立Expectedを用いるが、Direct APIとは別Attemptとして識別する。参照Command/MemoryUnitOfWorkやCLI exit 0だけではProduct実行成功としない。製品CLIの新コマンド名は発見・契約検収後に採用する。
4. **read-onlyで配置・画面時点を比較する**。実Windows Native/ChildのA/B比較は#4635が担当し、Source/Subject/Result、実Peer/Artifact、古いReply/Selection epochを確認する。子Backend採用やMCP/Web公開をStudio Stage1→Stage2のHard Gateにしない。
5. **Trigger・Effectを後段で接続する**。TR-03/04/05/07/11のGrant失効、改版、重複配送、ACK喪失、Target表現不足を専門Ownerの実Evidenceで検収する。初回pure FunctionのPASSを実DB Commitやexactly-once保証へ拡張しない。

**計画への接続**：全体P0は#2831/#4583の非Plugin Studio Stage1→Stage2、並行P0は#4495の公開Entry→実Provider→通常tei CLI。正式Markdown Reader、Graph/Ruleの実生成、Builderへの入力、実Consumerはそれぞれ#2621/#1121/#2831が別に受理する。今回は既存契約の引渡しと失敗時の主張範囲を収束させたもので、新Go実装、実Windows Child、業務Meaning受理、実外部Effect E2EはNOT RUN。

## 28. 起動前の評価と契約付きMockを、実Providerの資格と混同しない（2026-11-15）

### 28.1 同じ業務契約から三つの実現を比較する

TEIの業務DSLには、業務担当者が読む順序で、対象・入力・前提・Rule／判断・例外・結果・外部Effectを記す。その意味モデルから、説明文、図、テストパターン、TEI内評価、生成Targetへの引渡しを導く。業務説明はできるだけ元の意味記述から直接表現し、Go関数・IPC・子Processの構成を業務DSLへ露出しない。**説明文・図・Mock応答を独立した業務意味の正本へ昇格させない**。

| 経路 | 適格な最小成果 | 証明できないこと |
| --- | --- | --- |
| **TEI内評価** | 受理されたFunction/Rule・型付きInputに対し、独立Expectedで判断・計算と拒否を照合 | 実Target ProviderのLoad/Call、Host現在Grant、外部Effect |
| **契約付きMock** | 未実装の外部依存をTODOとして明示し、入力・結果・Failure・Effect宣言に適合する模擬応答で全体手順を検証 | 実Provider可用性、実DB/Network Commit、Consumerの実受領 |
| **実Provider** | 公開Entry→Hostによる現在Admission→実選択Artifact/Provider→typed API・通常製品`tei` CLIの実呼出しと独立Result検証 | 他Targetや他時点でも同じ資格が成り立つこと |

契約付きMockは**明示されたシミュレーション経路でのみ**選択できるようにする。実Provider不在、Grant失効、Load失敗、Target非対応を理由に、本番Invocationを無断でMockへfallbackさせない。契約への適合をMockと実Providerで比較しても、各Invocation/Attempt/Source/Artifactは別の観測として記録する。TEI内評価やMockのPASSを本番Execution／外部Effect／Current AuthorityのPASSへ移すことはできない。

### 28.2 TODOの存在と業務シミュレーションの成立を別の判断にする

未実装の外部部品には、呼び出し前提、要求Input、応答・Failure/unknown、Effectと必要な権限／Resource、未確認の外部依存を記録する。その部品をMockで代用した場合には、どの仮定に依存して業務手順が先へ進んだかを説明できるようにする。実Targetで同じ入力を表現できなければnot-representable/unsupportedとして止め、入力を省略・固定値に書き換えて通さない。

決定表や組織・REA・SQL/NoSQLによるInputの取得がpartialである場合、十分な証拠を伴う二行競合の存在は確定できても、唯一の一致や不存在は全件取得なしに断定しない。未取得／明示NULL／非開示／0件／Rule非一致を、説明・Mock・独立テストのどれでも混同しない。表示上の「実行できそう」という判断をHostのAdmitへ昇格させない。

### 28.3 既存Ownerへ返す実装順

1. **意味と検証基準を固定**：#4495でOwner受理済みの公開pure Function一件を選び、既存#1180/#2514の独立Expectedと固定Source/Meaning/Contract/Inputを確定する。未受理の数量×単価例は製品Entryとして仮採用しない。
2. **TEI内評価と必要なMockを限定比較**：同じ意味契約の正常・missing／NULL／unfetched・partial／unknown・不正Resultを比較し、実未実装部品のTODOとMock使用を必ず出力に残す。Mock/TEI内評価を新しい共通Runnerに集約せず、既存Test/Scenarioと対象Contractを再利用する。
3. **Product実Go Providerで別Attemptを取得**：既存§25／#4495のSL-1a→1b→1cを優先。宣言・Grant不正は実Adapter call=0、呼出し後Result不正はcall=1、selected B／actual Aは値が同じでもFAIL。通常`tei view -execute`のReference結果やexit 0を実Providerの証拠にしない。
4. **外部作用はOwnerの証拠へ戻す**：書込み・通知・Batch／Event等は#1129/#1174/#4497で現在Grant、Provider/Effect、Receipt/独立Read、ACK喪失後の再送条件を別に検証する。結果の説明はSHOへ派生できるが、業務意味受理や外部実行許可をSHOへ移さない。

**責務と優先順位**：同一モデルからの説明・図・Mock・テスト・生成Targetの関係は[実行モデル図解](PROGRAM_EXECUTION_MODEL_PROJECTIONS_2026-11.md)§49〜56を参照し、正本を複製しない。業務意味と標準DSLは#988/#2621、Rule/決定表はBRMS統合設計、Source/Consumerは#2586、実起動は#4495/#4502、独立Expectedは#1180/#2514を利用する。全体P0は#2831/#4583のStudio Stage1→Stage2、並行P0は公開pure Entryの実Provider→通常製品CLIであり、Mockの製品化や新Engineを先行Hard Gateにしない。

本節は設計と引渡しである。TEI内Evaluator・契約付きMockの製品採用、実Provider CLI/外部DB/Windows E2Eの新規合格、Ownerの正式な意味受理は主張しない。

## 29. 最初の実Go Entryを、既存の二つのInvoke境界から組み立てる（2026-11-15）

### 29.1 実コードの責務を見極め、薄い接合箇所だけを新しくする

最初のProduct Entryは「公開Functionを見つけたら、任意のAdapterへIDと入力を流す」実装にしてはならない。現在のGoコードには、再利用できる二つの独立した足場がある。ただし、**両者の契約は異なる**。

| 現行Go接点 | mainで実際に持つ能力 | 業務pure FunctionのProduct起動として不足するもの |
| --- | --- | --- |
| `internal/semantic/capabilityinvoke.Invoke` | CapabilityのInput/Result/Effect**宣言の形状**を事前検査し、`Adapter.Invoke(ctx, capability.ID, input)`を呼び、`BusinessResult`のCapability・Mode・Outcomeを検査。事前取消ならcall=0、呼出し後の契約違反ならcall=1 | 公開Entryの有効性、実入力値の意味型／欠損／NULL、現在Host Grant、Provider・Artifactの実選択。 `Payload any`の形状検査から業務型適合を推論しない |
| `internal/servicehost.SelectedServiceCarrierInvoker` → `internal/plugin/runtime.Registry.InvokeSelectedServiceCarrier` | Host CoordinatorのGeneration Lease、RouteSource、選択ServiceのContract／Provider／Artifact照合、Hostの現在Service Acceptance、Process Runtimeへの実委譲と来歴。結果はService Carrierの選択・受理・Runtimeを分ける | 公開業務EntryをこのService Contractと同一視できる根拠。Domain Input/Result/Outcomeの意味型、Goプロセス内のpure Providerへの直接経路。既存RuntimeはJSON/Process Service Carrierであり、業務Functionの汎用Hostではない |
| `cmd/tei/main.go`／`cli_view.go` | 通常製品のコマンド分岐とReference実行。現行`view -execute`はReferenceExecutor／MemoryUnitOfWorkで動く | Product Entryの公開・Discovery・型付きInvocation、実Go Provider実Call、実Bodyの独立検証。新しいCLI名やFlagはOwner受理前に仕様として約束しない |

既存Service CarrierのSource／Artifact／Providerの照合と、CapabilityのResult契約検査は、**参考にできるが互換APIとは限らない**。新しいProduct実装が必要とするのは、既存Composition／Hostが既に選択した一つの公開Entryを、既存型付きApplication Operationの具体的なProvider呼出しへつなぐ小さな接合である。AdapterにContract発行、Provider再解決、Grant判定、Source意味受理を兼務させず、第二Registry／第二Hostを増やさない。

### 29.2 最初の一件で決める入力・Provider・返却の対応

実装の最初に、既存WorkspaceからOwnerが受理した**pure Function一件**を選ぶ。その対象についてFunction ID、公開Entry、Meaning／Contract Revision、Target、実選択Go Provider、必要な型付きInputと独立Expectedを一票に固定する。適格なFunctionがまだ公開されていなければ「公開Entry未受理」として停止し、参照ワークスペースの数量×単価の例や合成Fixtureを本番公開の代理にしない。

**Prepare**では公開EntryとInputの受理済み意味型、Source／対象Revision、Provider選択とArtifactの所在を確定する。missing・明示NULL・0・未取得・非開示を同一の値に畳まない。Pluginの`documentReadPreflight`が上位Pluginの厳密Version／Lockまで表示しても（#4800／#4826）、それは文書参照用の選択証拠であって、実ProviderのLoad、現在Grant、業務Entryの公開証拠ではない。

**Admit**ではHostが現在のPrincipal／Target／Scope／Grantを、Provider実呼出し前に判定する。GUIの選択、MCPのTool記述、CLIのrole／provider／actor引数は候補であり、Host権限ではない。権限が失効した場合、実Adapterの呼出しはゼロとする。長時間処理やEffectを持つ後続Functionは、Owner側の開始直前・Commit直前検査を別に要する。

**Invoke**ではHostが選んだ実Go Provider／Artifactへ到達した事実を、元のEntry/Contract/Meaningと同じAttemptで照合する。selected Bとactual Aが同じ値を返しても不合格とする。契約不正や取消の前に実Callしない場合と、実Call後にResult/通信が不正な場合を区別し、call=1後のFailureを「Effectなし」「自動再試行可」に変換しない。

**Observe**では実Body、型付きOutcome／Failure、独立Expectedとの照合、Consumer／Audienceへの開示を別に確認する。初回pure Functionに実DB Receiptを偽装せず、書込みへの拡張では既存#1129/#1174の実Receipt・独立Readと照合する。必要な証拠が欠けた欄を空文字・成功として補完しない。

### 29.3 実装PRを三つに分ける（新しいEngineは設けない）

| 既存Ownerへ渡す最小PR | 実際に動かすもの | 最小の反例と停止条件 |
| --- | --- | --- |
| **A：Entry選択・Host Admit**（#4495/#951/#1158） | 受理済みFunctionと公開Entryを既存Composition／Hostの現在選択に結び、Application API側で実Inputを検証 | Entry非公開、Source A→B→A、Plugin Lock不一致、missing／NULL、Prepare後Grant失効。Call=0と理由を残す |
| **B：実Go Provider呼出し**（#4495/#1251） | Aで確定した実Provider／ArtifactにだけDispatchし、実Call Witnessと`BusinessResult`を照合 | selected B・actual A、同値Result、呼出し後の未定義Outcome、取消・期限切れ。Call=1後に安全な未実行と表示しない |
| **C：通常`tei` CLIの別OSプロセス**（#4495/#1158/#1180） | 同じ業務Meaningと独立Expectedを、製品バイナリから別Attemptで実行。Payload／Failureと実Consumer受領を観測 | `view -execute`への誤接続、Mockの黙った代用、exit0・HTTP200・Result数字だけの見せかけ合格、古いSource/Artifactの再利用 |

同一Contract／Fixtureを再利用するが、A/B/Cの受入を混ぜない。AのRead-only判定からMockを選ぶ操作も、実Go Providerへ黙って切り替える操作も禁止する。CLIのDiscoveryは現行の限定read-only仕様を保ち、製品Operationの正式公開範囲は#1158/#4495で決める。

### 29.4 横断設計との接続と今回の停止線

#4824のdogfoodingのD-A〜D-E（正式Reader→実Go処理→実Plugin/通常CLI→Stage1再構築→Windows Consumer）は**同じ意味Sourceを最後まで追う別の縦断**である。最初の公開pure Entryの実Provider呼出しは、その完了まで待たせない。現在の製品Loaderは、Manifestで`tei.rule-authoring/v0`を明示選択した`semantic` Rootの`*.tei.md`を、内蔵Rule Readerで既存`semantic.Validation`へ読み込める。ただし、この限定Readerを公開Function Entryや汎用Graph／外部Language Readerの完成とみなさず、最初のpure Function起動は受理済みEntryと実Go Providerの別資格で検収する。Graph/Rule参照GoやMockの成功をProduct Entryの実Callへ転用しない。

Studio Inspectorの参照制限表示（#4806）も、製品Build／実Wails埋込資産／現在Host実行許可とは別資格。Source・Provider・Target・Resultを同じ欄に並べて表示する場合も、各欄の取得時点・資格とunknownを維持する。#4821の実行モデル図解、#4827の横断Plugin計画、#1180/#2514の独立Expectedを共用し、別のTrace StoreやScenario正本を追加しない。

**本章の成果はGoコードの実在箇所に基づく実装引渡しであり、A/B/Cの実Product Go/CLI E2E、実Windows／DB作用、Owner意味受理は今回新たに確認していない。** 全体P0は#2831/#4583のDesktop Stage1→Stage2、並行P0は#4495の最初の実Go Entryで変更しない。

### 29.5 宣言した入力が、実際のProvider引数に届くまでを検査する

現行mainへ統合された[組織Queryの修正 #4847](https://github.com/hat47x/tei-platform/pull/4847)は、設計だけでなくNative Query、GoのProduct Binder／Result Mapping試験、隔離PostgreSQL用試験の入力名を揃えた。原問題は、宣言が`valid_at/known_at`を要求するのに、SQL Placeholderと実Binder試験が`valid_from/known_from`を与えていたことにある。**物理列の期間開始と、要求の評価時点は別の意味**であり、SQL実行が偶然成功しても入力契約の一致を証明できない。

同じ破綻を最初のpure Functionで繰り返さないため、#4495のA→B→Cの各境界では、受理済みFunctionのInput名／意味型／必須性／NULL許容と、実際のtyped Request、選択済みProviderに渡る実引数の対応を検査する。Input定義の形だけを検査する`capabilityinvoke.Invoke`は、この実値照合を代行しない。Targetごとに表現不能な値があればunsupportedで停止し、未宣言の別名や既定値に読み替えて先へ進めない。

最小の対照は、正しい名前と値の正常例、未宣言の旧名、必須入力の欠落、明示NULLと未取得の混同、0と欠損の混同、Sourceの同名別版、**実Binderだけ旧名を使い結果値は一致する例**である。名前・意味・Source／Contract Revisionの不一致は実Provider Callの前に拒否し、call=0を観測する。実呼出し後の不正Resultはcall=1のまま扱い、入力拒否へ偽装しない。実Providerへ届いた引数のWitnessと独立Expectedは#1180/#2514を再利用し、新しいAlias自動補正層や第二Binder正本を設けない。

#4847は組織Queryの修正実装であり、pure Function Entryの製品起動やHost現在Grantが成立したことは示さない。二時点のRead Cohort・Person Link・実DB接続と外部Effectは#2586の専門Ownerで検収する。

### 29.6 Sourceを特定できることと、公開Entryへ入場できることを分離する

[製品InspectorのGo回帰 #4853](https://github.com/hat47x/tei-platform/pull/4853)は、実`reference/workspace`の`semantic-capability:sales.order.submit`を`InspectSubject`で特定し、Source IndexのArtifact Fingerprint、`semantic/sales/order.tei`の元UTF-8 byte Rangeと識別子、`TraceSubjectSources`の結果が対応することを検査する。また、存在しないCapabilityのSource Trace空集合と、Canonical Inspectorの`SUBJECT_NOT_FOUND`を区別している。**これは実在するread-only Source照合であり、Entryの公開・現在Grant・実Provider Callを実証するテストではない**。

最初のProduct Entryの準備では、この既存`semantic-capability` Inspectorを用いて、実際に読んだWorkspace、Canonical ID、Source Fingerprint／元byte位置、実行対象となる受理済みMeaning／Contractの対応を確認する。Source Referenceを見つけたことだけで、Function IDや公開Entryを生成・推定しない。Inspectorの`worldFingerprint`は内容説明であり、現在Grantや受理Revisionの代用ではない。Source Open／編集と実行は別の権限である。

その後、既存Hostで公開Entry・Current Grant・exact Provider/Artifactを照合してから実Callへ進む。読み取り時点と実行時点のSource／Selection／権限が異なる場合は停止・再評価する。A→B→Aで同じbyteへ戻っても、過去の受理とGrantを自動復活させない。結果画面には、Source確認・Owner意味受理・Entry公開・Host Admit・actual Provider Call・Consumer受領を、**取得時点が異なる別資格**として表示し、未確認をPASSへ変換しない。

製品の最短順は、(a) 正式に受理されたpure EntryのSourceとtyped Input、(b) Hostの現在入場資格と実Provider、(c) 通常`tei` CLIの別OS Processと独立Consumerである。#4853のHeadless回帰を再実装したり、汎用Entry InspectorやSource Readerを新設したりしない。正式`*.tei.md` ReaderのA0〜A3とStudioのWindows Stage1→Stage2は別のP0であり、いずれの局所成功も相互に代替しない。本節は実装引渡しであって、Product pure Entryの実Go／CLI E2E、外部Effect、Owner意味受理を新たに合格と判定しない。

### 29.7 内蔵Rule Markdown Readerの実装を、公開Function起動の資格に読み替えない

2026-11-15時点の製品`Workspace.Load`には、内蔵`tei.rule-authoring/v0` Readerが実装されている（[実装統合コミット 7921b005](https://github.com/hat47x/tei-platform/commit/7921b005a44d325983d24ca2b8b58b0737dd778d)）。`tei.workspace.yaml`の`languages: tei.rule-authoring/v0`を、ビルド済み`tei`に組み込まれた`tei.builtin.rule-authoring-markdown`と厳密に照合する。対象は`semantic` Rootの`*.tei.md`で、文書中の`tei` fenced code blockだけを規則定義として解釈し、本文や`text` fenced blockから実規則を生成しない。

選択された原文の同一Load byteを`ParseRuleAuthoringMarkdown`へ渡し、受理候補を既存`semantic.Validation`とSource Indexの原byte anchorへ結び付ける。未選択、実装欠落、複数実装、重複Rule ID、読み取れない定義は停止する。これは**製品Source Readerの一つの実装例**であり、外部Language Pluginの実Resolver/Lock、汎用Graph表／Mermaid Reader、Authoring文書の自動的な意味受理、Functionの公開Entry、Host現在Grant、Go Provider実Call、Studio Stage2を証明しない。

同一LoadでのRule／Capabilityの対照は、[製品Rule検証 #4890](https://github.com/hat47x/tei-platform/pull/4890)と[Inspector元位置検証 #4891](https://github.com/hat47x/tei-platform/pull/4891)の既存テストを拡張して行い、同じSourceの確認を別テストに複製しない。

さらに、[意味同値回帰 #4900](https://github.com/hat47x/tei-platform/pull/4900)は従来の`validation`と選択済みMarkdown Ruleが、Rule ID／Kind／Attribute／Relationを含む同じ型付き`semantic.Validation`へ合流することと、同一Rule IDの二重宣言拒否を検査する。[実Evaluator回帰 #4901](https://github.com/hat47x/tei-platform/pull/4901)は同じ製品Ruleから既存`validationeval.Evaluate`へ進み、数量・明細番号の正負八例と実際に要求したAttribute／RelationのRead Footprintを照合する。これは**製品Reader→型付きMeaning→既存EvaluatorのGo経路**が実在する証拠である。ただし、Evaluatorへ渡す数値と関係の集合はテスト用の合成`Source`が返したものであり、実DB・Providerの取得完了やScopeの全件性、Hostの現在Grantを証明しない。

最初の公開Function Entryへの接続では、この先行実績から「Rule ID＝Entry ID」「Evaluator結果＝実Provider結果」を推測しない。必要なら別途Ownerが受理したFunction契約にRuleを結び、実TargetのReader／Providerがどの行・属性・関係・時点を取得したかを、Evaluatorが要求したRead Footprintと比較する。未取得と空集合、NULLと0を区別できない場合は実Call前に停止またはunknownとして扱う。固定Expectedを既存#1180/#2514から参照し、合成Evaluatorと実Target双方の成功を一つのPASSへ合算しない。

最初のScript Launchでは、`semantic-validation`のSourceが読めることと、`semantic-capability`の公開実行資格を混同しない。実Fixture`internal/workspace/testdata/tei-md-rule`は`sales.order_line.quantity_positive`等のRuleを持つが、RuleのCanonical IDをそのまま起動可能FunctionのEntry IDへ昇格させない。既存の`workspace.Load`／`BuildSourceIndexFromLoad`／`operations.InspectionFromLoad`でRuleのCanonical IDと元Markdown byte位置を同一Snapshotから検査し、同じIDのCapabilityが公開されたと推論しないというHeadless負例を、#4495のPrepare段階へ追加する。確認後も、Ownerが別途受理したpure FunctionのInput/Output/Effectと現在Entry/Providerを検証して初めてA→B→Cへ進む。

[Source改版回帰 #4870](https://github.com/hat47x/tei-platform/pull/4870)では、Canonicalが同じでも改行のみの編集でSource／Index／Artifact Fingerprintが変わり、A→B→Aで見かけのFingerprintが戻る反例がmainへ入った。将来Ruleを含む文書を生成や起動へ渡す場合も、Canonical同値や再計算したbyte一致だけで旧Meaning受理／実行Grantを復活させない。Rule Readerが同じLoadで得た`AuthoringSources`の言語・定義件数は**読取り観測**であり、Provider呼出しやConsumer受領のReceiptではない。

今回の限定Go回帰は、選択済みRule Markdownの`semantic-validation`→実Source anchorと、同名`semantic-capability`不存在を確認する。独立ExpectedやOwner受理は#1180/#2514、Reader拡張は#2621、生成Plugin・Function実起動は#1121/#1251/#4495、非Plugin Studio Stage1→Stage2は#2831/#4583が担当する。新しいLanguage Registry、Script Runner、Function合成規則は追加しない。

### 29.8 Ruleから生成したGoを、製品Entryの実Providerとして受け入れるまで

[Go生成の実装 #4911](https://github.com/hat47x/tei-platform/pull/4911)は、製品`Workspace.Load`で選択された`sales.order_line.quantity_positive`と、解決済みの`std.decimal`型を`validationgen.GeneratePositive`へ渡し、`source.Number("sales.order_line.quantity")`の実読取と`value.Sign() > 0`の判断を含むGoを生成する。テストでは生成したソースを別OSプロセスの`go run .`で動かし、正値・0・負値・NULL・未取得の固定Expectedを照合する。生成Goが既存`validationeval.Evaluate`を単に呼び出して済ませていないことも検査する。**これはR1の局所的なGo Loweringであり、製品Builderの採用、生成Pluginの選択、公開Function Entry、実Providerの起動ではない。**

[Rule変更の実Evaluator回帰 #4913](https://github.com/hat47x/tei-platform/pull/4913)は、同じRule IDと合成入力を維持して参照先を`quantity`から`line_number`へ変更したとき、既存Evaluatorの実Read先・判断・Source／World版が変化することを示した。その後mainに入った[原文再Loadと生成Go実行の回帰 #4932](https://github.com/hat47x/tei-platform/pull/4932)と[別バイナリでの対照 #4930](https://github.com/hat47x/tei-platform/pull/4930)では、Rule IDと型付き入力の前提をそろえたうえで、`*.tei.md`の参照Attributeを変え、前後の製品`Workspace.Load`→Source Index→型解決→`GeneratePositive`→別Goプロセス／実バイナリの判断とRead先まで照合する試験が追加された。**R1の原文改版追随は実Goテストが存在する段階へ進んだ**が、参照Builder／正式製品Builderによる採用や実Provider Callは別である。RuleのIDが同じでも、参照先・型・Source Revisionが変われば旧生成物を黙って再利用しない。単なる説明文変更は意味と生成Goの不必要な変更を起こさず、Sourceの現在性だけを別に再確認する。

次の製品接続は、既存[Plugin Rule縦断計画](PLUGIN_RULE_PRODUCT_VERTICAL_SLICE_2026-11.md)のR2／R3と、公開pure Functionの#4495のA／B／Cを**同じ受入票で照合するが、同一の実装とはみなさない**。

| 対象 | 次の実装・検査 | 通してはならない対照 |
| --- | --- | --- |
| R1：Sourceから再生成 | 同一Loadの型付きRule・型・Source Rangeを実生成Goへ渡し、正値判断とRead要求が原文変更に追随することを確認 | Rule ID／結果が同じだからSource再読取や型解決を省略 |
| R2：実Builderの消費 | 実Builderが生成Goのbyte列と生成器版をBuild入力として取り込み、Artifact・Bundle／Evidenceの同一性を残す | 手元の`go run`が成功しただけで製品Artifactと認める。旧Source／旧GeneratorのGoを再利用 |
| A／B：公開EntryとProvider | Ownerが受理したFunction／Entry、現在Host Grant、typed Request→実Binder引数、selected／actual Go Providerを同じAttemptで照合して実Callする | Rule IDをFunction Entry IDとして自動公開。Mock／別Providerの同値結果へフォールバック |
| C：通常CLIと受領 | ビルド済み製品`tei`の別OSプロセスでEntryを呼び、独立Expected／Consumerで結果を照合する | 生成Goを別プロセスで実行しただけで製品CLIのEntry実行成功とする |

初回pure Functionの起動は、Ruleを公開可能なCapabilityへ自動変換することを前提にせず、既存`semantic-capability`／Function Contractの受理済み一件を使って並行に進める。Rule生成のR2完了を待つ必要はない。逆にR1の局所Generatorへ未整備のHostやRegistryを付け足して起動成功を作らない。生成器・Provider・Targetの境界は#1121/#1251/#4495、独立Expectedは#1180/#2514、Studio Stage1→Stage2は#2831/#4583の既存Ownerに残す。

**実証の上限**：ここで確認したのはmainの製品Reader、型付きRule、Evaluatorの合成Read、限定的な生成Goと別プロセス実行のコード・試験の存在であり、R1再Load縦断／R2実Builder／R3公開Provider・通常製品CLI／Windows実Consumerの新しいPASSではない。

### 29.9 参照Builderの実消費と製品Build Intentの未接続

現在のmainには、[参照Builderの実Go回帰](../../tools/reference-go-build-from-plan/validationgen_build_binding_test.go)が存在する。製品`Workspace.Load`の選択Ruleから`validationgen.GeneratePositive`でGoを生成し、既存の`DirSourceResolver`で生成ファイル・依存Goパッケージ・`go.mod`／`go.sum`のDigestを組み立て、既存`reference-go-build-from-plan`の`-isolate`でコンパイルする。BuildPlan確定後の生成Go byte差替えを拒否し、実際に生成されたバイナリ、Artifact Digest、BuildArtifactLock、依存閉包、五つの固定Expectedを対照する。旧[PR #4934](https://github.com/hat47x/tei-platform/pull/4934)は未マージでクローズされたが、同ファイルと同一Blobがmainに存在することを確認した。#4934のRepository Healthでは`tei/tools/reference-go-build-from-plan`パッケージが成功した一方、リポジトリ全体は別のOperations等の失敗で不合格だった。PRの統合履歴とmain上の実コード・実行結果を取り違えない。

これは**参照Builderが計画した生成Goを実際に読み、コンパイルした**というR2の局所的な先行証拠である。ただし、このテストで組み立てるBuildPlanのSourcesは、生成Go・必要なGoパッケージ・Goモジュール文脈が中心であり、元の`*.tei.md`、生成時のSource Index、選択したLanguage／Generatorの実装版、Ownerが受理した意味を**製品の同一Build Intentの入力として結び切った証拠ではない**。生成GoのDigestとArtifact Lockだけで「このRule版からこのGeneratorが生成し、現在のOwnerが実行を認めた」と推論しない。見た目の同じGoへ戻るA→B→Aや、条件変更後に古い生成Goを再使用する負例を別資格として保持する。

次に必要なのは参照Builderの複製ではない。#4544／#2595の既存製品Build経路で、受理されたSource／型付きRule／Generator選択と版／生成Goの実byte／Builderが実読取したbyte／Target／Toolchain／出力Artifactを、各境界で照合可能にする。原文の説明だけが変わった場合はSourceの現在性を再確認しつつ、業務意味と生成Goが不変であることを区別する。Ruleの条件・型が変わった場合は、生成とBuildの再適格化を要求する。SourceやBuilderの申告Digestだけでは十分とせず、actual Source byteと実Builder入力を照合する。既存のWorld／Model／Artifact RevisionとBuild Evidenceを再利用し、新しいArtifact正本や独立Runnerを作らない。

FunctionはDataと独立した公開契約である。[Data／Functionの分担整理 #4937](https://github.com/hat47x/tei-platform/pull/4937)に従い、Data RuleとField拡張／Table Scriptの意味は公開Function Entryと混同しない。Ruleから生成したGoを公開する必要がある場合も、#4495でOwnerが受理したFunction契約・入力Context・現在Host Grant・実Provider選択に**明示的に結合**して初めて起動対象とする。型付きNode／Flowとして表示する場合は[UI／Flow設計 #4924](https://github.com/hat47x/tei-platform/pull/4924)の標準Operator／Port／Occurrenceへ投影するだけで、Node表示やグラフのLayoutから実行許可を発行しない。NodeのN2実CallとStudioのW0〜W4／Stage1→Stage2は独立したConsumer受領である。

次の受入差分は、①製品Build IntentのSource・Generator provenanceを伴う生成Go受領、②同一Rule／Generatorの版変更・旧Go／別Builderによる誤使用を拒否、③受理済みpure Functionからselected／actual Providerの実Call、④通常製品`tei` CLIの別OSプロセスと独立Expected、と分割する。未実装の外部Hostや汎用Flow実行機構を導入して最初の一件を代用しない。

### 29.10 製品CLIのread-only Rule検査を、Entry起動と混同しない

現行`cmd/tei/main.go`の正式`inspect -workspace -subject-kind -subject-id`は、`cliInspectionReport`（`tei.cli.inspect/v0`）を返す製品CLIのread-only入口である。`internal/operations`側の同一Load回帰[#4902](https://github.com/hat47x/tei-platform/pull/4902)に加え、**実ビルドした通常`tei`を別OSプロセスで起動する正負対照**を受入条件に加える。内蔵`tei.rule-authoring/v0`が選択された既存Workspaceを指定し、`semantic-validation:sales.order_line.quantity_positive`はexit 0と同一Rule ID／Attribute／原MarkdownのArtifact Fingerprint／元byte位置が一致する。一方、同じIDを`semantic-capability`で指定した場合と、本文の`text` fenced blockにだけ現れる別Ruleを指定した場合は、exit 1の`SUBJECT_NOT_FOUND`で停止する。

この正負対照は、**「Sourceを読めるRule」と「公開されているFunction Entry」の資格差を製品CLIの境界で保持できるか**を問う。CLIからInspectorを呼べたことは、選択済み実Providerの`Service.Invoke`、Hostの現在Grant、実Binder入力、Effect／Receipt、Independent Consumer受領を何一つ実証しない。取得したSource位置やFingerprintを公開Entryの証拠に流用しない。

**独立した実行証拠の入口**：既存`.github/workflows/action-surface-real-cli.yml`はPRのexact HEADをCheckout・照合し、通常製品CLIをBuildしている。この同じWorkflowに既存`TestProductInspectCLISelectedMarkdownRuleIsNotCapability`を`-run`で単独実行するStepを設ける。元テストのファイルBlob、`gofmt`、実CLI別OSプロセスの正負例とsource byte対照、試験前後のcleanを同一Attemptの証拠として残す。これによりRepository Healthの独立したREA／CLI Catalog等の失敗と、この製品CLI Subject Kind負例の実行結果を切り分ける。**この試験のPASSは読み取り専用の境界だけ**に適用し、Function Entry公開・現在Grant・selected／actual Provider実Call・Effect／Receipt・独立Consumer受領には拡張しない。

次の実装は、このread-only入口をFunction起動用に改造することではない。#4495／#1158で別途Owner受理済みのpure Functionを選び、Function契約→typed Request→現在公開Entry／Host Grant→選択Providerとactual Provider→通常製品`tei`からの**実Invocation**を、同じ対象の独立Expectedと受領結果で照合する。R2-Pの生成Go実Builder消費は#4544／#2595で並行検収する。Node／StudioのInspector可視化、Source Open、Windows Stage1→Stage2は別のConsumer／権限境界として扱う。

### 29.11 生成Rule Goの通常self-build実消費と、Operator選択の再資格化

[PR #5009](https://github.com/hat47x/tei-platform/pull/5009)で、選択済み`tei.rule-authoring/v0`の正値Ruleを製品`Workspace.Load`から取得し、`validationgen.GeneratePositive`で生成したGoを、既存`buildintent.Resolve`と通常製品`tei self-build`から`reference-go-build-from-plan`へ渡すGoテストがmainに入った。Goの依存閉包、実Entrypointの`definitionSource`、Plan Cross-check、Artifact Binding、再現性、L2-b、隔離Build、完成Binaryの正値／ゼロ／負値／NULL／未取得という五つの固定期待値を照合する。**参照Builderを直接呼んだだけの§29.9から、通常製品CLIが生成Goをビルド対象として実際に消費する段階へ前進した。** ただし、テストコードが存在することと単独CIが成功したことは別に記録する。

この成果を製品R2-P全体の完了へ読み替えない。現行の`writeFullChainDeclaration`はGoのEntrypointと依存Package、`go.mod`／`go.sum`を列挙する一方、元`*.tei.md`の実byte、同じLoadのSource Index／World Revision、Reader／Generator実装版、業務意味の受理を**選択済みBuild IntentのSource／Generator資格として束縛していない**。テスト用の生成Goと実バイナリが一致しても、Source A→B→AやGeneratorの変更後に旧Goを使用できないとは証明できない。初回の追加Product試験は、新しいBuilderを作らず、この具体的なSource/Generator→生成Attempt→実Builder読取byteの連鎖を既存#4544／#2595の入口で閉じる。

一方、[PR #5007](https://github.com/hat47x/tei-platform/pull/5007)では、文書内に宣言したOperatorをWorkspace Manifestの`implementations: operator/use`で明示選択し、Scenarioの`evaluate-validations`で組込みの実装を呼んで実装名を記録できるようになった。選択`tei.number.non-negative`と`tei.number.non-zero`は入力0に対して異なる判断を返す。ここでは**Ruleの宣言＝意味、Manifestの実装選択＝Composition、実Callした実装＝実行証拠**として区別する。現在の制限として、生成済みScenario Commandが実装選択だけの変更で失効する保証と、外部Plugin Lock／実Providerとの結合、Scenario CLI全体の実Call試験はまだ成立していない。

| 次の一件 | 追加の実検査 | 不合格とする反例 |
| --- | --- | --- |
| R2-Pの出典閉包 | Rule元byte／Source Index／World／選択Language・Generator版／生成Go digest／Builder実入力／Artifactを同じAttemptで照合 | Rule条件だけ更新して旧GoをBuild、A→B→Aで旧受理復活、Generator B選択／実Aを使用 |
| Operator選択とScenario資格 | Manifest上の選択を変更したとき、生成済みScenario Command・実装選択証拠を再資格化し、実Callした実装名と結果を独立Expectedで比較 | World／Rule IDが不変だから旧選択を使う、同じ値を返す別実装を実選択とみなす |
| 公開pure EntryのR3 | Owner受理済み別Functionを、公開Entry→Host現在Grant→typed Input→selected/actual Provider実Call→通常製品CLIの別Processと実Consumerへ通す | RuleやOperatorが読めたこと、Scenarioの合成評価、CLI self-buildの成功を実Function Invokeに流用 |

継続検査は既存`.github/workflows/tei-self-build-qualification.yml`のLinux/amd64実Go環境に`TestSelectedRuleGoThroughRealCLISelfBuild`の単独Stepを追加し、Goテストが`testing.Short()`やTarget不一致でSkipしていないことも`-v`ログで確認する。Rule生成Goが`tei/internal`を参照するため、別module Targetへ同じArtifactを配布できるという一般化を避ける。公開FunctionのProvider／現在Grant、Owner意味受理、Stage1→Stage2 Windowsの新しいPASSとはしない。
