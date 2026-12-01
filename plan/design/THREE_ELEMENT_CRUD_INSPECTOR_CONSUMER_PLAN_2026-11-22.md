# 三要素CRUD：SnapshotからStudio Inspectorまでの実装・検収計画（2026-11-22）

> **位置づけ：実装計画。** #5310、#5323、#5356で実装済みのread-only Producerを基線とする。通常CLIの`crud-snapshot`公開は#5698で**実装済み**。さらに#5783でモデルSnapshotに基づく一セルCLI再照合が実装済み。Studio・Source Reader接続、Windows Stage2、Owner受理は**未検証**。

## 目的と既存成果

一つのFunction×DataのCRUDセルから、その表示に寄与した個々の宣言を確かめ、必要に応じて正しいSourceへ移動できるようにする。三要素Methodのレビュー体験を、Studio Desktopのセルフビルドへつながる小さな縦断として実装する。

| 既存の成果 | 役割 | まだ保証しないこと |
| --- | --- | --- |
| #5310 | 同一Function×Dataの複数操作を一セルに集約 | 実DBの更新回数、Action単位のEffect |
| #5323 | 元のFunctionOperation／CRUDDefinitionを個別に列挙 | Source Span、永続的な宣言ID |
| #5356 | 一つのモデル入力からCRUD表・Origins・ModelFingerprintを生成 | Source Revision、別要求間のSnapshot一致、編集資格 |
| #5698 | `three-element crud-snapshot -model`を既存CLIに追加。JSONでRows・Origins・ModelFingerprint・診断を返す | 実Studio Consumer、Source Navigate、Owner受理 |
| #5783 | `three-element crud-cell`で期待するModelFingerprintとFunction／Data IDを再照合し、対象セルと元宣言を読み取り専用で返す | World／Source Indexの現在性、Source位置、Writer Grant、Studio操作 |

これらは既存の`internal/threeelement`の補助Projectionであり、第二の意味正本ではない。

## DT-02B：最小のConsumer縦断

1. **CLI Producer（#5698で実装済み）**：既存の`runThreeElementCommand`に`crud-snapshot`を登録し、`loadThreeElementModel`から`GenerateCRUDSnapshotProjection`を呼ぶ。`tei.cli.three-element.crud-snapshot/v0`のJSON応答に`Rows`、`Origins`、`ModelFingerprint`、`structuralOk`、`crudConflictStatus`を含む。`ok: true`は`okScope: projection-produced-only`の範囲に限る。従来の`crud`応答は別に維持する。**通常製品CLIの実行結果はこの文書では確認していない**。
2. **Studio Inspector**：一つの応答に含まれる`Rows`と`Origins`を同じSnapshotの情報として扱う。セルの局所キーはFunction ID×Data ID。再ロード後は旧Snapshotの選択・Originsを無効にし、同じ表示名だけで再結合しない。
3. **Source Navigate**：#3788の既存qualified Selection契約を通し、Source identity・Revision・対象Kind・一意な出現位置が確認できた場合に限り移動する。モデル内の配列位置を原文の行番号として使わない。
4. **編集境界**：この縦断はread-only。Sourceへの変更は別のPreview→Save→Re-read→Re-projectの検収を通す。非一意、Source未取得、古い版、部分開示のときは編集を許可しない。

## 独立Expectedと負例

| ケース | 独立した期待 |
| --- | --- |
| E1：同一モデル内のRとUの別宣言 | 一つのRUセルから二つの元宣言を確認できる |
| E2：同じIDのまま操作内容が変わる | 別SnapshotのOriginsを再利用しない |
| E3：同じIDを異なるScopeで使用 | Sourceを誤って開かない |
| E4：矛盾する明示CRUDが二件 | 両方を保持し、Conflictを消さない |
| E5：Source unavailable／partial | ローカルのInspect成功をSource Locate成功と扱わない |
| E6：Functionを使わないBusiness Action | Function-level CRUDをActionの実Effectとして表示しない |

Expectedは実装出力から逆算せず、Sourceの固定版と対象範囲を明記する。宣言されたCRUD、派生したCRUD、Providerで観測されたEffectは別々の資格として扱う。

## 実装順と担当境界

| 順序 | 既存の担当 | 完了条件 |
| --- | --- | --- |
| 1 | #5698／#5783／#1124／#4472 | `crud-snapshot`と`crud-cell`のCLI配線・Goテストは実装済み。**従来`crud`出力との互換性は確認済み**（PR #6491: `crud-snapshot` の `rows` が `crud` の `rows` と同じであること、`crud-cell` の `row` が同じスナップショットの行と一致すること、3コマンドの指紋が一致することを出荷Fixture 2件で固定）。実バイナリの独立Consumer試行は引き続き未確認 |
| 2 | #2514 | E1〜E6を独立Expectedと比較し、失敗・未取得を隠さない |
| 3 | #3788 | qualified Source解決の正例・曖昧・stale・unavailableを確認 |
| 4 | #1824／#2831 | 実Wails Inspectorでセル→Originsを操作し、Windows Stage2で再現 |
| 5 | #3250 | qualifiedな受理済み関係だけをSubsystem評価に渡し、宣言の重複を更新責任の重複と数えない |

DesktopセルフビルドのP0を維持する。CLIだけの成功でStage2の実証を代替しない。StudioがSourceを編集する機能やSHOへの保存は、別の受入条件に置く。

## 実施状態

この文書は実装済みのSnapshot Producer・モデル内CLI Consumerから、未検証のStudio／Qualified Source Consumerへ渡すための実装計画である。#5698と#5783のGoコード・テストはmainに存在し、#5783は対象HEADの11系統CIが成功している。この文書更新に伴う新たなGoテストや通常CLIの別OSプロセス実行は行っていない。Windows Studio、Source Writer、DB Effect、Owner意味受理も未検証。

## DT-02C：一セルを再照合するCLI Consumer（#5783で実装済み）

`crud-snapshot`が返す`Rows`・`Origins`・`ModelFingerprint`を受け、**以前表示した一セルを再ロード後のモデルで照合する**read-only Consumerが#5783でmainへ統合された。CLIで成立したのはモデル内の選択と出典保持までである。

```sh
tei three-element crud-snapshot -model order-model.json
tei three-element crud-cell -model order-model.json \
  -expected-fingerprint sha256:<先ほど取得したモデル指紋> \
  -function submit -data order
```

実装済みの`crud-cell`は既存のJSON読込を利用し、入力ファイルを再読込してから現在の`ModelFingerprint`を照合する。応答は対象セル一件と元宣言すべてを含む。`okScope`は`model-snapshot-cell-inspected-only`、出典の資格は`model-local-only`と明示する。Sourceの移動、Source Revision、World Fingerprint、Provider Effect、Owner受理を主張しない。

**失敗時のふるまい**：指紋の省略は拒否、異なる指紋は`STALE_SNAPSHOT`、存在しない組は`CRUD_CELL_NOT_FOUND`、同一Kind内の重複IDは`CRUD_CELL_AMBIGUOUS`として拒否する。異Kind間の同名IDは正当なため混同しない。対立する明示CRUDは消さずに閲覧へ残す。

### Studioへ引き渡す二段階の現在性

Studioに接続する際は、モデルの`ModelFingerprint`でセルと元宣言を再照合した後、既存の`InspectSubjectAtSnapshot`によって**World＋Source Indexの現在性**を別に確認する。これらが一致しても、qualifiedなSource位置の一意性や書込資格は得られない。#5749／#5764のSource移動後Snapshot失効の負例を参照し、古い位置へ自動的に付け替えない。

CLIの一セル取得はStudioの実Consumerと同一ではない。Studio UI→Host選択→実Invocation→実応答→Windows WebView2／Stage2の検証、および正式Source保存／Review／Accept／結果照会は引き続き未検証の工程とする。既存CLIの一セル取得は#5783の正確なHEADで11/11 CI成功を確認した範囲の実績である。これを、Studioの実ConsumerやWindows Desktop操作の成功に読み替えない。

## 2026-12-01：Studioでの表示・選択・出典の検収条件

#1124 の DT-02B/C を継続する。#6113 の後続成果を踏まえ、Inspector が扱う情報の種類と検証の範囲を明示する。既存の型・標準構造・Source Reader を利用し、Studio 独自の意味正本を設けない。

### 選択と表示の責任範囲

| 情報 | Studioでの扱い | 根拠・担当 |
| --- | --- | --- |
| 語彙と診断 | 公開語彙から選択肢を導出する。語彙外の既存値は診断を伴って表示し、自動修正しない。warning と error を区別する | #6268、#1125、#1126 |
| 値の状態 | `notCovered` / `notCoveredReasons` は検証対象外を示す。NULL・未記載・未取得・空集合のいずれかを推定しない | #6172、#6233、#1131 |
| 平行辺 | Relation ID を保ったまま Table と Graph の間で選択を引き継ぐ。表示順や端点だけで辺を同定しない | #6118、#6263、SDM-01 |
| CRUDの根拠 | セルへの寄与宣言と観測された Effect を区別する。モデル内の出現位置から原文の位置を推定しない | #5356、#5783 |
| 業務活動 | 手作業として宣言された活動を Function 未接続だけで不足と判定しない | #6152、#1125 |

### 宣言された関係と投影された関係

#6472 は、モデルの `crossReferences` が既存の cross-reference 投影に反映されない場合を実CLIで報告している。これは語彙検証や Relation ID 保持とは別の問題であり、投影に現れないことだけを根拠に元宣言が存在しないと判断してはならない。

現段階では、宣言された相互参照と Operation・Activity・Relation から導出した関係を区別する。両者の統合・重複判定・優先関係は #6472 の意味契約が確定するまで留保する。Studio で表示を補うために CRUD 操作、実行依存、更新責任を新たに推定しない。既存の `unusedData` も、参照調査の範囲を超えて未使用を証明するものとして扱わない。

### 既存の独立Expectedへの追加条件

| 既存ケース | 追加確認 |
| --- | --- |
| E1 / E4 | 語彙外の値がある場合も診断と元宣言を保持し、警告だけで値を消さない |
| E2 / E3 | 別モデル・別Source版・別Scopeから得た選択を自動的に付け替えない |
| E5 | 構造検証が成功しても `notCovered` の内容を確認でき、未取得を空や不存在として表示しない |
| E6 | manual 活動を正当に扱い、宣言された相互参照から実行済みの Effect を補わない |
| SDM-01 | 同属性の平行辺を Relation ID で往復選択できる。未投影の明示参照を存在しない関係と扱わない（#6472 の契約確定後に検収） |

構造検証、投影生成、モデルSnapshot再照合、World／Sourceの現在性、Source位置の一意性、編集資格、Owner受理は別々の結果として扱う。CLIの利用者向け説明は #6326 と意味を合わせる。

**実装順と状態**：既存の CLI／Source Reader／Studio Host の契約を確認してから、読み取り専用の Consumer 接続を実装する。製品 Studio の一セル正式保存と Desktop セルフビルドの P0 を優先する。本節は計画更新であり、追加の Go テスト、実Studio操作、Windows Stage2、#6472 の意味決定を実施したものではない。


### DT-02D候補：既存Workbenchから現在性を再照合する

現行の `cmd/tei-studio/assets/main.js` は `createPreviewScope` を利用し、Workspace・kind・subject-id の変更時に以前の要求を失効させている。この仕組みを共通Inspectorでも再利用する。新しい選択ID体系やHostは設けない。

Go側の `StudioBridge.InspectSubjectAtSnapshot` は実装済みだが、`assets/client.mjs` には未接続であり、`bridge_parity_test.go` でも意図的なGo専用の例外として扱われている。次の実装は既存Workbenchの再照合操作とJS portを一緒に接続し、利用箇所ができた段階で例外を解消する。

再照合に渡す値は、同じWorkspace・kind・subject-idについて以前のInspector応答が返した `value.snapshotFingerprint` とする。三要素モデルの `ModelFingerprint` やWorld単独の指紋を代用しない。現行 `InspectionSubjectKinds` には三要素CRUDセルが含まれないため、セルをCanonical Subjectとして直接渡すことも行わない。モデル内のセルとSource側の対象を結ぶ型付き対応は別途必要である。

| 独立Expected | 確認する振る舞い |
| --- | --- |
| E2a：同じ対象を再照合 | 以前の応答の指紋をそのまま渡し、現在性確認の結果を表示する |
| E2b：応答が逆順に到着 | 旧要求の成功・失敗とも現在の表示を上書きしない |
| E3a：別Workspace・別kind・別IDへ変更 | 以前の指紋を新しい対象へ流用しない |
| E5a：Sourceのみ移動 | `STALE_SNAPSHOT` を表示し、旧参照位置の現在性を失効させる |
| E5b：Providerが再照合に未対応 | `SNAPSHOT_UNSUPPORTED` を表示し、通常Inspectへ暗黙に切り替えない |
| E5c：対象が消失・曖昧 | Hostが返した拒否理由を保持し、一律にstaleと読み替えない |

Focus変更で旧要求を無効化しても、利用者が明示的に固定したPinは自動削除しない。Pinの記録と現在性を分け、古いPinを別対象へ付け替えない。再照合成功もSource原文の一致、書込権限、Owner受理の証明ではない。

本節は既存ソースを確認した実装候補であり、JS接続、実embedded bundle、Windows Stage2の操作試験は未実施。#2619の標準構造UI、#1124の既存検収、Desktopセルフビルドの優先順位を維持する。
