# 多階層保存の入力の型（設計提案）

- 状態: **提案（未採用・Owner未受理）**
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)（標準CRUD）、[#5824](https://github.com/hat47x/tei-platform/issues/5824)（保存の確定範囲と同時更新）、[#2622](https://github.com/hat47x/tei-platform/issues/2622)（SmartDB一般化・Data Operations）
- 前提: [汎用保存機構](../../internal/saveunit/README.md)（`SaveUnit`／`EntityChange`／`RelationChange`）、[宣言効果の実PostgreSQL適用](../../internal/command/postgres_store.go)（`PostgresDataExecutor`）
- この文書の役割: 親子（見出し＋明細）を一つの保存単位として実DBへ適用するために、**呼び出し側が明細行をどう渡すか**の型を決める。実装はしない。

## 節の索引

- [1. 現在できないこと（2026-12-07 時点の main で確認）](#1-現在できないこと2026-12-07-時点の-main-で確認)
- [2. 決めること・決めないこと](#2-決めること決めないこと)
- [3. 明細行の受け渡し形式の候補](#3-明細行の受け渡し形式の候補)
- [4. 明細行の適用の意味（全置換か差分か）](#4-明細行の適用の意味全置換か差分か)
- [5. 明細行の削除の表現](#5-明細行の削除の表現)
- [6. Owner判断が要る点](#6-owner判断が要る点)
- [7. 停止条件](#7-停止条件)
- [8. 検収の条件（実装するとき）](#8-検収の条件実装するとき)
- [9. 実装の現在地（2026-12-08 実測）](#9-実装の現在地2026-12-08-実測)
- [10. 受領表（receipt journal）の運用手順](#10-受領表receipt-journalの運用手順)
- [11. ダイジェストの限界と、どの守りが必要かの判断材料](#11-ダイジェストの限界とどの守りが必要かの判断材料)
- [12. CLI 経路の構造欠落 — 3つの選択肢の影響見積り（実装しない・Owner が選ぶため）](#12-cli-経路の構造欠落--3つの選択肢の影響見積り実装しないowner-が選ぶため)
- [13. ダイジェストの READ 半分と WRITE 半分は同じ正準化を返すか（実測した不一致）](#13-ダイジェストの-read-半分と-write-半分は同じ正準化を返すか実測した不一致)
- [14. #8095 の Owner 代行提案（P-8095-1）に対する実測の追随](#14-8095-の-owner-代行提案p-8095-1に対する実測の追随)
- [15. 2026-12-12 の Owner 判断と、本ブランチの実装の向き](#15-2026-12-12-の-owner-判断と本ブランチの実装の向き)
- [16. #8096 判断の実装（受領を効果と同じトランザクションで書く）](#16-8096-判断の実装受領を効果と同じトランザクションで書く)
- [17. 統合準備の状態（2026-12-13）](#17-統合準備の状態2026-12-13)

## 1. 現在できないこと（2026-12-07 時点の main で確認）

`command.Request.Inputs` は `map[string]string` であり、**一つの Data の属性値しか表現できない**。見出し1件と明細N行を一つの保存単位で渡す入口が無い。

[標準CRUDの設計 §6](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#6-作業の分担) の実測どおり、`save_collection` の導出は3件あり、**`detailGuard digest` と `receipt required` が満たされていないため実行できない**。これは「モデルが宣言していないことを実装が勝手に補わない」という正しい振る舞いである。この文書が扱うのはその一段手前の、**明細行の入力の型**である。

[汎用保存機構](../../internal/saveunit/saveunit.go) の `SaveUnit` は親子を表現できる（`EntityChange.Relations[].Children`）が、`command.Request` からそれを組み立てる方法がない。

## 2. 決めること・決めないこと

決めること:

- 明細行の**受け渡し形式**（呼び出し側が何をどう渡すか）
- 明細行の**適用の意味**（全置換か差分か）
- 明細行の**削除の表現**

決めないこと:

- `detailGuard digest` と `receipt required` の実装方式（既存の設計と [標準CRUDの設計 §6](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#6-作業の分担) の判断に従う）
- 画面の項目の並びや配置（操作面の設計の15章）
- 三階層以上（孫）の表現。現状の `saveunit` は二階層までを測定対象としており、三階層はこの文書の範囲外とする

## 3. 明細行の受け渡し形式の候補

| 候補 | 例 | 良い点 | 悪い点 |
| --- | --- | --- | --- |
| A. 連番キー付きの平坦な map | `lines.1.product=A`、`lines.1.qty=2` | 既存の `-input` 反復フラグでそのまま渡せる | 連番が行の同一性と混同されやすい。行の順序とキーの欠落の扱いを別に決める必要がある |
| B. JSON 文字列を一つの入力に | `lines=[{"product":"A","qty":2}]` | 形が一つで済む。ネストも表現できる | CLI の `-input` 反復と合わない。エスケープが読めない。型検査が JSON の中で起きる |
| C. 明細行の入力を `Request` に足す | `Request.Rows []map[core.CanonicalID]string` | 型で表現でき、`EntityChange` への変換が直線的 | `Request` の JSON 契約が変わる。既存の Host（CLI・Studio）の入口を両方変える必要がある |

**推しは C。** A は連番と行の同一性を混同させ、B は CLI の `-input` 反復フラグと合わない。C は `Request` の契約変更を伴うが、既存の `Inputs` はそのまま残るため、単一Dataの保存（`PostgresDataExecutor` がすでに対応）への影響はない。

## 4. 明細行の適用の意味（全置換か差分か）

| 候補 | 意味 | 検証に必要なこと |
| --- | --- | --- |
| 差分（既存の行を key で特定し、名指した行だけ create/update/delete） | 画面に表示した行だけが変わる | 行の key の欠落を「消す」とは読まない。削除は明示した操作として扱う |
| 全置換（渡した行集合で既存の集合を置き換える） | 見出しの保存で明細集合が丸ごと決まる | 表示していない未変更の明細が消えないことを、独立Expectedで確かめる必要がある |

[SmartDB一般化 #2622](https://github.com/hat47x/tei-platform/issues/2622) の追補（2026-11-30）は、**表示した行の集合と、規則が評価する保存後の予定集合を区別する**ことを要求している。差分はこの区別を自然に満たす。全置換は「表示していない未変更の明細が残る」場合の独立Expectedを必須にする。

**推しは差分。** 全置換は検証の負担が大きく、表示行だけで合計した値とは異なることを確かめる独立Expectedが必須になる。差分は既存の `saveunit` の `ChangeKindCreate/Update/Delete` と同じ語彙で表現できる。

## 5. 明細行の削除の表現

| 候補 | 意味 | 検証に必要なこと |
| --- | --- | --- |
| 明示した削除操作（`kind: delete` を行ごとに渡す） | 消す行を呼び出し側が名指す | 消された行が実際に無いことを独立Expectedで確かめる |
| 集合の差から暗黙に削除（渡さなかった行を消す） | 全置換の帰結 | 暗黙の削除は意図しない行の消失を隠す。表示行だけで合計した値とは異なる |

**推しは明示した削除操作。** [SmartDB一般化 #2622](https://github.com/hat47x/tei-platform/issues/2622) は「取消・訂正は別の逆方向 movement で表し、既存 movement を書き換えない」という業務の形を示しており、暗黙の削除はこの形と合わない。

## 6. Owner判断が要る点

1. **入力の形式**: 候補C（`Request.Rows`）を採用してよいか。`Request` の JSON 契約が変わるため、CLI・Studio・生成したHostの3入口の更新が必要になる。
2. **適用の意味**: 差分（本稿の推し）でよいか。全置換を要求する業務がある場合は、それをどう宣言で区別するか。
3. **削除の表現**: 明示した削除操作（本稿の推し）でよいか。暗黙の削除を許す業務がある場合は、それを宣言で区別する方法。
4. **`detailGuard digest` の計算の契約**: 明細集合のダイジェストを誰が計算し、どこで照合するか（呼び出し側か、bindingか、Storeか）。これは[標準CRUDの設計 §6](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#6-作業の分担) の実装方式の判断に含まれる。

## 7. 停止条件

- `Request.Rows` を足した結果、単一Dataの保存の契約が変わる場合は停止する（既存の `Inputs` だけを使う保存は影響を受けないことを試験で示してから進める）。
- 明細の削除を、明示した操作なしに提供した場合は停止する。
- 三階層以上の表現を、二階層の検収が済まないうちに足した場合は停止する。
- `detailGuard digest` の照合を実装せずに `save_collection` を実行可能にした場合は停止する（宣言された守りを弱める）。

## 8. 検収の条件（実装するとき）

- 親1件＋明細2行の追加、既存明細1行の更新、既存明細1行の明示削除を**一つの保存単位**で実DBへ適用し、独立Expectedと照合する。
- 失敗時に**全行が残らない**こと（一つの取引）を、途中で強制失敗する負例で確かめる。
- 明細の削除後に、消された行が無いことを独立した読み取りで確認する。
- [SmartDB一般化 #2622](https://github.com/hat47x/tei-platform/issues/2622) の追補どおり、表示していない未変更の明細が消えないことを確かめる。

### 8.1 明細入力の搬送型と数値精度（#8363 の記録）

採用経路（`tei collection-save -record`、Studio 入口の inputs）の明細入力は、宣言属性の canonical ID をキーにした JSON オブジェクトの配列である。値の搬送型は**宣言された storage 型**で決まり、意味の変換は adapter の境界で明示に行う（黙示の上書き・無視はしない）。見出しのデータが版を宣言していれば、読んだ見出しの版を `expectedVersion` で併せて述べる（整数か整数の文字列。[標準CRUDの設計 §2.1](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#21-同時更新の守り方版を宣言したデータ)）。

| 宣言 storage | 受け入れる搬送型 | 正規化 |
| --- | --- | --- |
| `int64` | JSON 整数（int64 範囲）または整数の文字列 | 文字列は int64 へ正準化（"007" と "7" は同じ値） |
| `decimal` | **文字列のみ** | 宣言 scale に合わせた正準文字列。**JSON 数値は拒否**（JS の Number は decimal の正確なテキストを失う） |
| `boolean` | JSON の true/false または "true"/"false"/"t"/"f"/"1"/"0" | true/false |
| `varchar`・`text`・`json`・`date`・`timestamptz` | 文字列 | そのまま |
| 任意の型 | null | optional のみ許可（required の null は拒否） |

拒否は理由つきで、**書き込みの前**（DELETE の前）に行う。断る理由のコード:

- `COLLECTION_INPUT_UNKNOWN_ATTRIBUTE`（宣言していない属性）
- `COLLECTION_INPUT_REQUIRED_MISSING` / `COLLECTION_INPUT_NULL_REQUIRED`
- `COLLECTION_INPUT_FK_MISMATCH`（明細行が呼び出し元の親とは別の親を名指す。silent overwrite は廃止）
- `COLLECTION_INPUT_VALUE_TYPE`（宣言 storage に正準形が無い値）
- `COLLECTION_INPUT_ROW_SHAPE`（行がオブジェクトでない）

**運ぶ側の規約**: 識別子（親キー・明細キー）と decimal は文字列で運ぶ。整数は int64 範囲なら JSON 整数でもよい。JS の Number を decimal として送らない（送った場合は上表のとおり拒否される）。

**証拠**: SQLite の合成 World の負例（`internal/standardadapter` の `TestTheReplacementRowsAreCheckedAgainstTheDeclaration`）と、実DBの CLI 受入（`cmd/tei` の `a record that contradicts the declaration is refused before any write`）。どちらも「拒否は保存集合を変えない」ことを独立読み取りで確かめる。

## 9. 実装の現在地（2026-12-08 実測）

検収の条件のうち、次を実装して実PostgreSQL 17.12で観測した（`reference/model-driven-pattern/verification/case16_request_rows_save_test.go`、DSN未設定ならSKIP）:

- 明細行の受け渡し: `command.Request.Rows`（`[]map[string]string`、予約名 `_kind` が行の操作を述べる）。親の属性値は `Inputs`、明細の属性値は `Rows` に置くので、同じ名前の属性が両方に現れても混同されない。
- 適用の意味: **差分**。明細の名指した行だけが create/update/delete になり、渡さなかった行は変わらない。
- 削除の表現: **明示した削除操作**（`_kind=delete`）。行の名指しのない削除は存在しない。
- 一つの保存単位: 親1件＋明細2行の追加＋既存明細1行の更新、および既存明細1行の明示削除を、別々の保存単位として一つの取引で適用し、独立した読み取りで確認した。
- 意味の外の拒否: 明細の行が子Dataの属性でない名前を含むとき、`_kind` が無いとき、`_kind` が create/update/delete 以外のとき、いずれも**行を書かずに**拒否する（操作を推測しない）。

**実装しなかったもの（この文書の停止条件どおり）:**

- `detailGuard digest` は**満たす**（設計の推しのうち、この守りは実装済み）。評価と実装: 集合の正準化は「子キーの列順で並べた行のテキスト」とし、`Store` の任意能力 `DetailDigestReader`（`DetailDigest(ctx, ref, tx)`）が読む。`Store` インタフェースは変えない（能力の不在は `SAVE_DETAIL_DIGEST_UNSUPPORTED` として拒否し、守りを黙って落とさない）。`RelationChange.ExpectedDetailDigest` を述べた保存は、Saver が**同じトランザクション**内で比較する（不一致は `SAVE_DETAIL_DIGEST_CONFLICT` = 業務拒否・効果なし）。実PostgreSQLで、現在のダイジェストは保存でき、古いダイジェストは行を書かずに拒否されることを観測した（`case17_request_rows_save_test.go`）。**ダイジェストは行バージョンではない**: 元の集合へ戻すと同じ値になるので、守るのは読み取りから保存までの窓だけである（U11 の負の結果がそのまま当てはまる）。
- `receipt required`（操作IDと確定結果の記録）も**満たす**（契約と実DBの記録まで）。`SaveUnit.OperationID` が操作IDを運び、任意能力 `ReceiptRecorder`（`RecordReceipt(ctx, SaveReceipt)`）が確定結果を記録する。Saver は**書込み前に**能力の不在を拒否し（`SAVE_RECEIPT_UNSUPPORTED`・効果なし）、**Commit 成功後の記録失敗**は `SAVE_RECEIPT_FAILED` かつ `EffectUnknown: true` として返す — 行は保存済みで記録だけが欠けた状態を「効果なし」と読み違えさせない。`PostgresStore.WithReceipts(table)` が `ReceiptableStore` を返し、受領表へ操作ID・owner・generation・適用結果を記録する。**操作IDが主キー**なので同一操作の再記録は拒否され、再送は照会へ誘導される。
  **受領表の配置（残論点）**: 受領表は業務の宣言ではなく運用基盤（どの操作が確定したかの照会記録）なので、モデルから導出しない。構成時に表名を明示し、DDL は `ReceiptTableDDL` を呼出し側が実行する（Store が裏でスキーマを作らない）。環境ごとの表名の決め方（環境宣言に置くか、Host の構成に置くか）は未決であり、ここは Owner の判断を要する。
- `save_collection` 操作（`internal/operations`）から汎用保存経路への配線は、**契約から入力名を導出するところまで**実装した（`CollectionSaveInputFor`）。ヘッダの名前は契約の `Inputs` が、明細の名前は明細Dataの属性が決める（canonical でも local でも受け、local へ正規化する）。契約が `Guard: digest` を述べていればダイジェストは必須、述べていなければ述べられたダイジェストは拒否する（守りの意味を二つにしない）。製品CLIの入口も実装した（`tei view -rows`＝JSON配列の明細行、`-detail-digest`＝呼び出し側が読んだダイジェスト。`-rows` なしのダイジェストは引数の誤りとして拒否）。**実DBでのCLI経路の検収は未実施**（現在の実DB実測は saveunit/command 層まで）。
- 三階層以上（孫）は表現していない。二階層の検収が済んだ段階である。
- **製品CLI経路で見つかった構造の欠落（2026-12-09 実測）**: `tei view -command -rows` を実行すると、`PostgresDataExecutor` は明細の Data をパターンの関係から導出するが、**アプリケーション言語には「コマンド束縛と関係の両方を持つパターン種別が無い」**。実測では `header-detail` は `relation` を受け、`data`・`interaction` を拒否する（＝`view -command` の対象にならない）、`record` は `data`・`interaction` を受け、`relation` を拒否する（＝明細を運べない）。したがって **CLI からは現状 `save_collection` を駆動できない**。解くには (a) `record` に `relation` を許す、(b) `header-detail` にコマンド束縛を許す、(c) 明細の Data を `-rows` 側で名指す（実行器の導出をやめ、呼び出し側が明示する）のいずれかの意味判断が要り、**Owner の決定なしに選べない**。この節は「実装した」ではなく「実測した欠落」として記録する。

## 10. 受領表（receipt journal）の運用手順

`receipt required` を満たすには、確定結果を書く表が実在しなければならない。この表は**業務の宣言ではなく運用基盤**（どの操作が確定したかの照会記録）なので、モデルから導出しない。以下は 2026-12-12 の判断（#8096）に沿って**実装済み**の運用手順である。

**誰が表を作るか。** 配備先の運用が作る。`receiptjournal.New(表名).DDL()` が返す DDL を配備の手順で実行する。製品はスキーマを作らない（宣言に無い表を勝手に作るのは、モデルが述べていない構造を製品が発明することになる）。アプリの `*.tei` にも永続化マッピングにも受領表は書かない。

**表名をどう決めるか（起動時設定）。** 表名は**起動時設定**から受け取る。CLI は `tei collection-save -receipts <表名>`、Studio は `-write-receipts <表名>` で渡し、`writeentry.WithReceiptTable(表名)` が組み立てへ届ける。モデル・環境宣言・Host 構成からは導かない。**未供給なら `receipt required` の能力は効果の前に拒否される**（`SAVE_RECEIPT_UNSUPPORTED` に相当する拒否で、副作用は残らない）。生成アプリの起動時設定への配線（#7761 の設定部品）は別テーマで、この節はその受け口を定める。

**列と制約。** `operation_id`（主キー）、`request_digest`、`outcome`、`recorded_at`。主キーは「1操作に1確定結果」を強制する。`request_digest` は、同じ操作IDで**同じ要求**の再送と、**別の要求**の使い分けを判定する（能力・操作ID・述べられた集合ダイジェスト・置き換え行から計算する）。

**記録は効果と同じトランザクション（実装済み）。** `standardadapter.CollectionAdapter` は、集合の置き換えと受領の `INSERT` を同じ `sql.Tx` で行う。受領の書き込みが失敗すれば効果も commit されない。したがってこの採用経路では「行は確定・記録だけ欠けた」窓を**作らない**（`SAVE_RECEIPT_FAILED` に相当する commit 後の失敗はこの経路に存在しない）。一般的な保存機構 `saveunit` の経路には commit 後の記録が別途あり、この節の採用経路とは別の契約であることを §10.1 に残す。

**再送と競合（実装済み）。** 同じ操作ID・同じ要求の再送は、保存済みの結果（受領の `outcome`）を返し、効果を二度適用しない（payload に `replayed: true`）。同じ操作ID・別の要求は宣言された `conflict` を返し、保存済みの結果を書き換えない。

**照会（実装済み）。** `CollectionAdapter.LookupReceipt(ctx, operationID)`（および `writeentry.Entry.LookupReceipt`）が確定結果を返す。戻り値の2番目が `found` であり、**「その操作の記録が無い」と「読み取り失敗」を区別する**。`found` 偽は `unknown`（§10.1 の語彙）であり、`not-applied` ではない。呼び出し側は再送の前にここを見る。

**保持。** 一律の期限は決めない（業務の監査要件に依存する）。**下限だけ**を定める: 照会が要る期間（再送が起こり得る期間）より短くしない。この下限は配備の運用が守る。

### 10.1 既存の確定記録契約（effectcommit）との関係 — 実測した差

確定結果の記録は本稿が最初ではない。実行境界 `internal/security/effectcommit` は既に `Receipt{Scope, OperationID, RequestHash, ResourceVersion}` と、それを書く `Transaction` 契約（`FindReceipt`／`SaveReceipt`）を持つ。[stock-ledger の after-commit 例](https://github.com/hat47x/tei-platform/pull/8246) はこの契約を消費している。二つの契約の違いを実測で対照する:

| 観測点 | effectcommit の受領 | 本稿の受領表（`ReceiptableStore`） |
| --- | --- | --- |
| 記録の位置 | 資源の書込みと**同一物理トランザクション**（契約の前提に明記） | 保存の Commit **後**の別書込み |
| 記録に失敗したら | トランザクション全体が落ちる。効果が残って記録が無い状態は作れない | 行は保存済みで記録が欠ける。`SAVE_RECEIPT_FAILED` かつ `EffectUnknown` |
| 再送の検出 | 同一トランザクション内の `FindReceipt`（OperationID の一意制約）で `StatusReplayed` | 照会 `LookupReceipt` の `found` で区別。再送自体は操作ID主キーが拒む |
| 運ぶ語彙 | Scope・RequestHash・ResourceVersion | owner・generation・application・pattern・applied |

**同じ性質が両方にある**: 操作IDの一意性（1操作に1確定結果）と、再送が記録を作らず照会へ回ること。

**違いが意味するもの**: effectcommit の契約は「効果と記録の同時成立」を物理トランザクションで買う。本稿の受領表は「保存の生産物と照会の記録」を分け、記録が欠けたときに `EffectUnknown` で**呼び出し側の判断 material を落とさない**代わりに、効果だけが確定する窓を認める。どちらが業務に要るかは「記録の欠落を許せるか」で決まり、これは #8096 の保持方針と同じ_owner 論点に属する。

**採用経路は「同じ物理トランザクション」を買った**: §10 の採用経路（`CollectionAdapter` + `receiptjournal`）は、effectcommit の前提と同じく効果と記録を同じ物理トランザクションで行う。上の表の「本稿の受領表」の行は、`saveunit` の汎用保存経路（commit 後の記録・`SAVE_RECEIPT_FAILED`）という**前身の契約**を指す。二つを混同しない: 採用経路には commit 後の記録の窓が無く、汎用保存経路には残る。effectcommit の `Transaction` 契約との統合（同じ表・同じ語彙へ寄せること）はしていない。

**照会の答えの語彙（[失敗回復の照会の級分け](https://github.com/hat47x/tei-platform/pull/8347) と一致させる）**: ETL batch の resume 照会は、効果の観測を `applied`／`not-applied`／`unknown` の三つに分け、**unknown を他の二つへ丸めない**（N-07）。本稿の `LookupReceipt` が返す「記録が無い（`found` 偽）」は、この語彙では `unknown` であって `not-applied` ではない——記録が欠けた窓（§10 の効果不明）では、行は保存済みかもしれないからである。呼び出し側が `found` 偽を「未適用」と読んで再送すると、二重適用になる。`applied` と読めるのは記録が実在するときだけである。

## 11. ダイジェストの限界と、どの守りが必要かの判断材料

`detailGuard digest` は実装済みだが、**ダイジェストは行バージョンではない**。この限界は実測で固定されている（`reference/model-driven-pattern/verification/case16_digest_history_limit_test.go`）:

- 集合を一度動かして**元の行・元の順序に戻す**と、ダイジェストは元の値に戻る。
- したがって「集合が動かなかった」場合と「動いて戻った」場合を、同じ現在ダイジェストでは区別できない。
- 比べるのは**呼び出し側が読んだ時点と、保存の取引の中で照合する時点**の内容だけである。それより前の履歴も、照合した後の変更も守れない。

これは失敗ではなく**守りの型の事実**である。したがって「どの守りが必要か」は業務の要求で決まる:

| 要求 | 必要な守り | 本稿の現在地 |
| --- | --- | --- |
<<<<<<< 93ee3d0d18e539aae2179595bc5120c93eba2688
| 読んだ後に誰かが明細を変えたら保存を拒否したい | 集合ダイジェスト | **実装済み**（同一トランザクション内で比較） |
| 読んだ後に集合が動いて戻った場合も検出したい | 行バージョン（更新世代）または履歴 | **見出しのデータが版を宣言していれば、明細の一括保存で動いた場合だけ実装済み**。一括保存で集合が変わるたびに見出しの版が進み、見出しの更新も明細の一括保存も読んだ版を述べるので、集合が元に戻っていても `conflict` になる。宣言しない場合と、明細を1行ずつ書く操作で動いた場合（見出しの版を進めない）は未対応（ダイジェストだけを比べる） |
=======
| 読んだ時と照合する時とで明細の内容が違えば保存を拒否したい | 集合ダイジェスト | **実装済み**（同一トランザクション内で比較） |
| 保存した後も明細を変えさせたくない（承認済みの明細など） | 明細を書くすべての処理が、先に見出しをロックして状態を確かめる | **ダイジェストでは守れない**。TEIの操作は見出しのロックまで行い、状態は確かめない。照合とロックの範囲は[保存機構のREADME](../../internal/saveunit/README.md#明細の集合の照合detailguard-digest) |
| 読んだ後に集合が動いて戻った場合も検出したい | 行バージョン（更新世代）または履歴 | **見出しを読んだ側だけ実装済み**。見出しのデータが版を宣言していれば、集合を変えた保存のたびに見出しの版が進むので、後から見出しを更新する人は、集合が元に戻っていても `conflict` になる。明細の一括保存どうしでは**未実装**（ダイジェストだけを比べる） |
>>>>>>> f569f7839e57f65d0fece8f3324e6e1cbde5aaa7
| 同じ操作の再送を二重適用しない | 操作IDと確定結果の記録 | **実装済み**（受領表・主キーで再送拒否・照会） |

**判断を要する点（Owner）**: 行バージョンを要する業務があるか。要するなら、版属性を意味に足す（`update` の版属性宣言を必須にする案は[標準CRUDの設計 §9](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#9-owner判断が要る点)にある）か、保存機構が更新世代を列として持つかを選ぶ必要がある。本稿はこれを決めていない。版を宣言したデータの扱いと残る未決は[標準CRUDの設計 §2.1](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#21-同時更新の守り方版を宣言したデータ)にまとめた。

## 12. CLI 経路の構造欠落 — 3つの選択肢の影響見積り（実装しない・Owner が選ぶため）

前節の欠落について、**コード上の影響範囲**を読解で見積もった（未採用案は実装していない）。

前提として、拒否は一箇所に集中している: `internal/syntax/application_pattern.go` の種別ごとの検証（`record` は 334 行で `relation` を拒否、`header-detail` は 385 行で `relation` 必須・388 行で `data` 拒否・394 行で `capability` 拒否）。

| 選択肢 | 変える場所 | 波及 | 意味上の含意 |
| --- | --- | --- | --- |
| (a) `record` に `relation` を許す | `application_pattern.go:334` の拒否を外す。あわせて拒否を固定している試験を意図的に更新 | パターンから操作を導出する経路（`internal/operations` の `detailSetFor`）と、関係を読む読み取り経路が「record にも関係があり得る」と知る必要がある。CLI の `view -command` は既に `data`＋`interaction` を要求するので、そのまま明細を運べる | 「record は単一Dataの画面」という既存の意味を広げる。**意味の追加**であり Owner 判断 |
| (b) `header-detail` にコマンド束縛を許す | `application_pattern.go:388`・`:394` を緩める（`data` と `capability` を許す）。`interaction` は現状どの種別でも解析される | `view -command` は `data` を要求するため、`data` を許せば実行経路が開く。読み取り専用の `header-detail`（明細の表示）に書込みの入口が付くため、**表示と書込みの分離**が崩れる | 表示用の種別に実行を持たせる。**責務の混在**を招く |
| (c) `-rows` 側で明細Dataを名指す | `command.Request` に明細Dataを受けける欄を足し、`PostgresDataExecutor` は関係からの導出ではなくその値を優先する。CLI に `-rows-data` を足す | 言語（`*.tei`）は変えない。**操作契約の `DetailSet.Target`（`internal/operations/operation_contract.go:57`）が既に明細Dataを名指している**ので、呼び出し側は契約から読める＝推測ではない | 「どのDataに属するか」を宣言ではなく呼び出し側が述べる。**宣言の正本が二つになる**危険がある一方、契約が既に同じ事実を述べているなら重複ではない |

**私の見方（決定ではない）**: (c) は言語を変えず、既に契約が述べている事実を呼び出し側が読むだけなので、影響が最も小さく、意味の追加も伴わない。ただし「宣言が正本か、呼び出し側が正本か」は設計原則に関わるため、Owner の判断を要する。(a) は意味の拡張、(b) は責務の混在という代償がある。

**決定が下りたら**: 選ばれた経路で、`tei view ... -rows` を実DBに対して実行し、行が実際に保存されることを独立した読み取りで確かめる試験を追加する（`TEI_COMMAND_STORE_PG_DSN`、DSN無しはSKIP）。

## 13. ダイジェストの READ 半分と WRITE 半分は同じ正準化を返すか（実測した不一致）

> **解消済み。** 正準化は `internal/detaildigest` の一つになり、§13.1の利用条件も不要になった（[§15](#15-2026-12-12-の-owner-判断と本ブランチの実装の向き)）。以下は判断前の記録。

[Studio の detailGuard digest READ 入口](https://github.com/hat47x/tei-platform/pull/8203)（`internal/studiohost/derived_operation_digest.go`）が main に統合された。READ 入口は `DigestResolver` に委譲し、正準化そのものは**アダプタが実装する**。そこで、アダプタ側の WRITE 半分と本稿の保存経路の WRITE 半分が同じダイジェストを返すかを実測した。

実測の対象は二つの実装:

- `internal/standardadapter/collection.go` の `CollectionAdapter.StoredDigest`（#8203 がWRITE半分として実装したもの。Studio の READ 入口はここに委譲する）
- 本稿の保存経路 `internal/saveunit/postgres.go` の `PostgresStore.DetailDigest`（`Saver.checkDetailDigests` が同一トランザクション内で比較する値）

測った結果、**両者は同じ概念（SHA-256による集合ダイジェスト）を別の正準化で計算している**:

| 観測点 | `CollectionAdapter` | `PostgresStore.DetailDigest` |
| --- | --- | --- |
| 行の直列化 | 行ごとの canonical JSON（列名を鍵とする `map[string]any` を `json.Marshal`） | PostgreSQL の行テキスト（`t::text`、`(v1,v2)` の形） |
| 行の連結 | 行番号付き `"%d:%s\n"` を行ごとに書き足す | `string_agg(t::text, '&#124;' ORDER BY …)` で縦棒連結 |
| 行の順序 | 親キー列のみで `ORDER BY` | 子の主キー列（正準順）で `ORDER BY` |
| ダイジェストの形 | 素の hex 文字列 | `sha256:` 接頭辞付き hex。空集合はリテラル `"empty"` |
| 空集合の扱い | 空のストリームをハッシュした値（空でない集合と同じ形） | 空集合専用の値 `"empty"` |

**帰結（実装から読める事実）**: Studio の READ 入口が読んだダイジェストを本稿の保存経路に渡すと、**集合の中身が変わっていなくても必ず `SAVE_DETAIL_DIGEST_CONFLICT` になる**。逆向きも同じである。守りは各ペアの中では成立する（Studio の READ＋WRITE、本稿の READ＋WRITE はそれぞれ整合する）が、**ペアを跨ぐ呼び出しでは不成立**になる。

これはどちらかの実装の欠陥ではない。**「ダイジェストとは何か」の正本が二つある**という状態である。呼び出し側が安心してアダプタを混ぜられるためには、次のどちらかが要る:

| 選択肢 | 内容 | 含意 |
| --- | --- | --- |
| 正本を一つに寄せる | 正準化を共有の包に置き、両実装が同じ包を呼ぶ | 同一の集合は入口によらず同じダイジェストを持つ。既存の値はすべて変わる（保存済みの呼び出し側が再読み込みを要する） |
| 正準化はアダプタの性質と宣言する | ダイジェストの形をアダプタが明示し、READ と WRITE は同じアダプタの対の中でだけ成立する | 実装は動かさない。ただし呼び出し側は「どの READ の値をどの WRITE に渡せるか」を知っていなければならない |

**判断を要する点（Owner）**: どちらの方向に寄せるか。寄せる場合、正準化の選択（行テキストか canonical JSON か、順序の定義、空集合の扱い）は [§11 の行バージョンの論点](#11-ダイジェストの限界とどの守りが必要かの判断材料) とは独立に決まる。本稿はこの不一致を実測として記録しただけで、寄せる変更はしていない。

### 13.1 判断待ちの間の利用条件（呼び出し側が守る境界）

上の二択が決まるまで、**どちらの経路も自分の対の中でだけ使える**。実測で固定した帰結（`internal/saveunit/digest_canonicalization_pg_test.go` の `TestAStatedStudioDigestConflictsThroughTheGenericSavePath`）は「集合が動いていなくても、READ の値が WRITE の期待と食い違えば `SAVE_DETAIL_DIGEST_CONFLICT` になる」である。したがって:

| READ した入口 | その値を述べてよい WRITE | 理由 |
| --- | --- | --- |
| Studio の digest 入口（`StudioHost.StoredDerivedDigest` → `CollectionAdapter.StoredDigest`） | Studio の save 経路（同じ `CollectionAdapter.Invoke`） | 同一アダプタの WRITE が同じ正準化で比較する |
| 本稿の store（`PostgresStore.ReadDetailDigest`） | 本稿の保存経路（`Saver` の `checkDetailDigests`） | 同一 store の WRITE が同じ正準化で比較する |
| どちらの READ でも | **他方の WRITE** | **成立しない**。必ず衝突する（綴りが違うので、値の新旧は無関係） |

呼び出し側が両方の経路を使う場合は、**READ と WRITE を同じ対に揃える**か、#8359 の判断が下りて正準化が一つになるまで**片方の対だけを使う**。揃えないまま「Studio で読んで CLI で保存する」ような跨ぎを書くと、利用者には「保存が拒否される」としか見えない（原因は綴りであり、メッセージからは読み取れない）。

この表は寄せ方が決まった時点で不要になる（正本が一つになれば全部の組み合わせが成立する）。それまでは、呼び出し側の設計判断としてこの境界を守る。

## 14. #8095 の Owner 代行提案（P-8095-1）に対する実測の追随

提案 P-8095-1 は (c′)（`-rows` は値だけ、明細 Data は宣言から）を提案している（**提案であり採用ではない**）。本稿の実装を基準に、提案の受入に対して測った事実を記録する。

**(1) 受入1（`tei view ... -execute -postgres-store -rows` で親と明細が保存される）は、この実装では到達できない。** `cmd/tei/cli_postgres_store_pg_test.go` の sub-test（実PostgreSQL、DSN無しはSKIP）が固定している:

- 実行は `VIEW_FAILED`「application pattern … は data を持ちません」で拒否され、行は 0 件（独立読み取り）。
- 理由は入口条件の連鎖である。`-execute` は `applicationview.BuildCommandPlan` を通り、その関数は pattern に `data` を要求する（`internal/applicationview/view.go`）。一方 `relation` を宣言できるのは `header-detail` だけで、`header-detail` は `data` を拒否する（`internal/syntax/application_pattern.go`）。**`data` を持つ実行 pattern** と **明細の `relation` を宣言した pattern** は同一 pattern で両立しない。
- したがって (c′) の採否とは独立に、経路を開くには次のどれかが要る: (i) 計画入口が `header-detail` を受ける（#8095 の (b) に当たる）、(ii) `data` を持つ能力の契約が `DetailSet` を述べる（= 明細集合を入力に持つ能力を宣言できるようにする）、(iii) 別の入口を足す。

**(2) 受入2（宣言と異なる明細 Data の名指しを拒否）は、この実装では試験として書けない。** `tei view` に明細 Data を名指すフラグは無く（`-rows` は値、`-detail-digest` はダイジェスト）、`command.Request` にも明細 Data の欄が無い。名指す経路を持たないため、宣言の関係（pattern の `relation`）が唯一の決定者であり、食い違いは構造的に起こらない。提案が前提とする「名指せるが上書きできない」形にするには、名指しの欄を足す実装が先に要る。

**(3) 提案の「実装の現在地」の記述は、この branch では古い。** 提案は「`detailGuard digest` と `receipt required` は汎用経路で満たしていない」としているが、本稿の §9〜§10 のとおり両方とも実装済みで、実PostgreSQLの試験で固定されている（同一トランザクション内の比較、受領表の記録・照会・操作ID主意）。ただし (1) の入口条件のため、**CLI からその経路に入ることはまだできない**。

いずれも判定材料であり、提案の採否・変形の選択はしない。


### 14.1 経路を開く材料を宣言側で測った結果（2026-12-12）

P-8095-1 の「残る判断」にあった (ii)「`data` を持つ能力の契約が `DetailSet` を述べる」が、**既存の言語宣言で書けるか**を実測した。

1. **リポジトリ内の全 Workspace（読み込み可能な 17 個・78 操作）に `DetailSet` を持つ操作は 0 件だった。** `operations.DeriveOperationSurface` と `BuildOperationContract` を各 Application で回して数えた（scratch 計測）。つまり**製品の宣言にはまだ一度も現れていない**。
2. **それでも言語は書ける。** 写しの Workspace に `capability save_order_lines { input order_id std.identifier, input lines sales.order_line, effect update sales.order }` を足すと `tei validate` は受理し、`DETAIL_GUARD_UNDECLARED` の警告文が「saves sales.order **and its detail set sales.order.lines**」と述べる——**Data 型の入力を明細集合として認識している**。関係の ID（`sales.order.lines`）を入力型に書くと `UNKNOWN_SEMANTIC_CAPABILITY_INPUT` で拒否される（入力型は値型か Data に限る）。
3. **ただし pattern がその入力を束縛できない。** `record` pattern の `interaction` に `item sales.order.lines` を書くと `UNKNOWN_APPLICATION_PATTERN_INTERACTION_ITEM`（item は属性でなければならない）、`input lines sales.order.lines` を書くと `APPLICATION_PATTERN_INTERACTION_COMMAND_INPUT_DATA_MISMATCH` と `UNKNOWN_APPLICATION_PATTERN_INTERACTION_COMMAND_BINDING_ATTRIBUTE` で拒否される。`header-detail` は `command` を拒否する（§12）。したがって **能力宣言側の材料は在るが、pattern 側に束縛の形が無い**。

結論として、`-execute` の入口を開くには **(a) 能力の明細入力を pattern が束縛できる形（新しい interaction 項目か、関係/Data を取る束縛）** か **(b) 計画入口が `header-detail` を受けけること** のどちらかが要る。どちらも**宣言の意味を広げる変更**であり、Owner 判断に属する。本稿は測って記録するだけで、実装していない。

## 15. 2026-12-12 の Owner 判断と、本ブランチの実装の向き

#8095・#8096・#8359 の判断（いずれも route:implementer / state:ready）を、本稿の記述に上書きするかたちで記録する。

- **実行器は一つ**: save_collection は main の `standardadapter.CollectionAdapter` で実行する。CLI も Studio と同じ経路（操作契約 `DetailSet` → `CollectionAdapter`）を使い、表示 pattern（`BuildCommandPlan`）は通さない。書き込みの組み立ては `cmd/tei-studio/write_composition.go` を共有の場所へ移し、両 CLI が同じものを使う。明細の形は**集合の置き換え**で、行ごとの `_kind` は使わない。本稿 §3〜§8 が検討した「行ごとの差分・明示削除」の入力型（`Request.Rows`）は main へ入れず、**実測の記録として branch に残す**。
- **digest の正準化は一つ**: `internal/detaildigest` に置き、`CollectionAdapter` と `saveunit` の両方が呼ぶ（§13 の不一致はこれで解消した。実測で両者が同じ値を返すことを確認済み）。
- **受領の記録は効果と同じトランザクション**: commit 後の別書込みと `SAVE_RECEIPT_FAILED` の窓を作らない。表名は生成アプリの起動時設定から受け取り、モデル・環境宣言・Host 構成からは導かない。保持は下限のみを文書化し、`found=偽` は `unknown` という境界は残す。

§9〜§12 は「判断前の現在地と見積り」として履歴に残す。§13.1 の利用条件（READ と WRITE を同じ対に揃える）は、正準化が一つになったため**もう不要**である（全部の組み合わせが成立する）。

## 16. #8096 判断の実装（受領を効果と同じトランザクションで書く）

2026-12-12 の判断を、`standardadapter.CollectionAdapter` に実装した。

- **同じトランザクション**: 集合の置き換えと受領の記録を一つの `sql.Tx` で書く。記録の失敗は効果の失敗であり、`SAVE_RECEIPT_FAILED`（commit 後の記録の失敗）はこの経路では起こらない。
- **表名は起動時設定から**: `writeentry.Compose` の `WithReceiptTable` で受け取り、`CollectionAdapter.WithReceipts` が名前を検証する。空なら `receipt required` の能力は**効果の前に**拒否される（暗黙 DDL なし・`ReceiptTableDDL` 相当の DDL は配備側が実行）。モデル・環境宣言・Host 構成からは導かない。
- **再送の同一性**: `operation_id` と請求ダイジェスト（能力・操作ID・述べられた集合ダイジェスト・置き換え行）を記録する。**受領の照会を digest 比較より先に行う**ので、同じ要求の再送は保存済みの結果を返し（`replayed`）、同じ操作IDで異なる要求は `conflict` を返して保存済みの結果を保つ。
- **照会**: `LookupReceipt`（アダプタ）と `writeentry.Entry.LookupReceipt` を足した。記録が無いことは `unknown`（未適用ではない）。
- **保持**: 一律期限は決めない。下限（再送が起こり得る期間より短くしない）だけを §10 と手順書に書く。

### 実測（実PostgreSQL、`TestTheCLIConfirmsTheResultInTheSameTransaction`、CI の required に登録）

| 受入 | 結果 |
| --- | --- |
| A1 集合の置換と受領が同一トランザクションで成立し、別接続から両方読める | **PASS** |
| A2 受領の insert が失敗すると、効果も受領も残らない | **PASS**（CHECK 制約で決定論的に失敗させる。集合は旧のまま） |
| A3 途中の明細 insert が失敗すると、先行 DELETE/INSERT も rollback し受領なし | **PASS**（同一主キー2行で決定論的に失敗） |
| A4 commit 後の応答喪失の模擬：同一要求の再送は既存受領を返し、二重適用しない | **PASS**（`replayed`、集合不変、受領1件） |
| A5 同一操作ID・別要求は conflict で保存済み結果を変えない | **PASS** |
| A6 同一操作の並行要求は効果1回・受領1件 | **PASS**（受領の主キーが敗者の tx ごと rollback させる） |
| A7 記録を失った状態：行は確定・照会は found=偽（unknown） | **PASS** |
| A8 表名未供給（受領必須）は効果の前に拒否 | **PASS** |
| A9 開示資格を欠く照会が結果を開示しない | Host の認可の領域。アダプタは照会の答えだけを返し、開示資格は持たない（実装外） |

CLI は `-receipts <表名>` で起動時設定を受け取る（`tei collection-save`）。Studio 側の起動時設定への配線は次の作業。

### 16.1 Studio 側の起動時設定（#8096 判断③の残り）

`tei-studio -write-receipts <表名>` を起動時設定として足した。`write_composition.go` はその値を `writeentry.WithReceiptTable` へ渡し、両方の入口（Studio の画面入口と CLI の `collection-save -receipts`）が同じ組み立てで同じ受領表を使う。`-write-dsn` 無しで `-write-receipts` だけを指定すると拒否する（書けない記録は記録ではない）。表の DDL は配備側が実行し、Studio はスキーマを作らない。
### 16.2 並行受入の対照（空集合・非空集合・別親）

`TestTheCLIRunsACollectionSaveThroughTheStudioComposition` に追補の対照を足した。**空集合 vs 非空集合**（両方が集合を動かす場合）は成功1・conflict 1 になり、最終集合は勝者のものだけ。**別親**はロックが親行単位なので両方成功する（過剰な直列化をしていないことの対照）。なお「空集合を空集合で置き換える」場合は digest が動かず、ダイジェストの限界（§11）どおり両者が成功し得る — これは既知の性質であり、履歴/版の要求（ABA）で別に扱う。

同じ対照をアダプタ層の実PostgreSQL独立Expectedとしても固定した（`internal/standardadapter/collection_digest_lock_pg_test.go`、`TEI_CONCURRENT_PG_DSN` ゲート・postgres-suites 配線）: 同一親・同一旧digestの2接続は成功1・conflict 1（#8754）、空集合×1行も成功1・conflict 1・最終集合はどちらか一方（#8754）、**別親×別親は両方 saved・混在なし**（#8779）。空集合置換の生成画面ブラウザ観測は #8776（§「stale digest の観測範囲」）。

### 16.3 表示Worldと実行Worldの世代一致（#8364 の12/12追補）

Studio の画面入口は**呼出ごとに `workspace.Load`** して操作を導出し、実行サービスは**起動時に合成**した World から動く。同じ root でも Source が変われば両者の World は異なり得るため、旧い合成が新しい操作IDで旧い契約を実行する経路を塞いだ。

- `writeentry.Compose` は合成した World の指紋（既存の `operations.WorkspaceProjectionFingerprints` の world 半分）を `studiohost.DriverExecutionService.WorldFingerprint` に載せる。新しい台帳・Authority・世代体系は作っていない。
- 2つの Studio 入口（`ExecuteDerivedOperation`・`StoredDerivedDigest`）は、呼出時に読んだ World の指紋を合成側と比較し、**異なる場合は作用の前に** `EXECUTION_WORLD_MISMATCH` で拒否する。照会も同じ規則なので、新しい Model の digest を旧画面が採用できない（黙って読み替えない）。
- 独立Expected: hermetic（`internal/studiohost`、同一revisionの正例・別Worldの拒否・同一 root 編集後の拒否と照会拒否）と実DB（`cmd/tei` の CLI/Studio 受入で、操作IDを保ったまま `receipt required` を足した編集は作用前に拒否・行不変）。

**限界（原子的保証ではない）**: 比較は「要求時の再読取り」と「起動時の合成」の比較であり、検査と効果の間の競合（TOCTOU）を排除しない。直前の再読取りを原子性の証明とみなさない。world 指紋は**意味の同一性**で、コメントや整形だけの Source 変更は拒否しない（既存の方針に従う保守度）。Host が手組みの `ExecutionService` で World を述べられない場合、比較はできない（Host の責任）。

## 17. 統合準備の状態（2026-12-13）

この節は、branch の成果を**統合する側**が最初に読む場所である。判断（#8095・#8096・#8359）の実装と検収は branch `feat/multi-level-save-rows` 上で完了しており、ここに差分・証拠・未決を1か所へまとめる。

### 17.1 差分

- branch: `feat/multi-level-save-rows`（main 追従済み）。42→43コミット、45ファイル、+5,130/−299 行（2026-13-13 時点の main との差分）。
- **採用経路の実装**: `internal/detaildigest`（正準化一本化）、`internal/receiptjournal`（同一Tx受領）、`internal/writeentry`（共有の組み立て）、`cmd/tei/cli_collection_save.go`（`tei collection-save`）、`internal/standardadapter/collection.go`（親行ロック・受領・正準化）、`cmd/tei-studio/write_composition.go`（薄いラッパ）。
- **不採用の経路の除去**: `cmd/tei/cli_view.go` の `-rows`/`-detail-digest`、`internal/command` の `Request.DetailDigest`、未使用の入力導出ファイル（branch の履歴に残る削除済みのもの）を branch から除いた。`Request.Rows`/`PostgresRowsToChanges`/`_kind` は main に既存のもので、branch は変更を足していない。
- **要求同一性（#8096 A5）と差分（#8095 判断3）**: `internal/standardadapter/collection.go` が、明細の単一PrimaryKeyによるINSERT/UPDATE/DELETEの差分（UPDATEは全列・省略列は拒否・同じ集合は書込み0回・RESTRICT失敗は全体rollback）を行い、行のキーの不在/複合/欠落/null/重複を書込み前に拒否する。受領の要求同一性は `writeentry` が渡す Application を含む固定構造
  （Application・Capability・Relation・型付き親キー・述語digest・検証済み明細）を JSON で直列化して決め、直列化不能は効果前に拒否する。
- **手順と文書**: 設計文書 §10（受領表の運用手順・同一Tx・起動時設定・保持の下限）、§15（判断の記録）、§16（実装と実測）、testdata の運用手順書（7ステップ、ID は D13 記録が引用するため不変）。

### 17.2 証拠（実行した試験）

実DBはローカル 127.0.0.1:55481 の使い捨てDB、および PR CI の `postgres-suites`（実PostgreSQL service container）。DSN 無しは SKIP で、SKIP を成功と読まない。A5/差分受入の CI 実行は **PASS**（2026-12-13）。

| 受入 | 試験 | 実DB |
| --- | --- | --- |
| CLI が集合を置換・Studio と digest 一致・古い digest 拒否・DetailSet 無し/曖昧の拒否 | `TestTheCLIRunsACollectionSaveThroughTheStudioComposition`（`cmd/tei`） | **PASS** |
| **Studio 画面入口**（`StoredDerivedDigest` → `ExecuteDerivedOperation`）が同じ組み立てで集合を置換し、CLI 半分と digest が一致 | 同上の sub-test `the Studio screen entrance saves the same set` | **PASS** |
| 同一親・同一旧 digest の2接続 → 成功1・conflict 1、空集合との競合、別親の対照（#8362） | 同上の concurrency sub-tests | **PASS** |
| 受領 A1〜A8（同一Tx・記録失敗で効果も落ちる・再送 replay・同一ID別要求 conflict・並行・記録喪失=unknown・表名未供給拒否） | `TestTheCLIConfirmsTheResultInTheSameTransaction`（`cmd/tei`） | **PASS** |
| 正準化の一致（Studio READ と saveunit WRITE）、複合PK順、余剰列、親不在、未対応型 | `internal/saveunit` の PG 試験群、`internal/detaildigest` の独立Expected | **PASS** |
| Studio 入口の受領手順の文面が実装と一致（同一Tx・起動時設定・unknown） | `internal/opsmanual` の `TestTheReceiptJournalProcedureStatesTheImplementedRoute` | 文面検査 |
| **要求同一性 A5a/A5b/A5d と A4/A6（トリガ観測）**、**差分 (a)〜(f)** | `TestTheReceiptIdentityNamesTheWholeTarget`（`cmd/tei`、`postgres-suites` の required） | **PASS**（CI `postgres-suites`、実PostgreSQL。ローカル再現は未実行だが SKIP は成功と数えない） |

再現（ローカル）:

```text
TEI_COMMAND_STORE_PG_DSN='postgres://postgres@127.0.0.1:55481/tei_command_pg_e2e?sslmode=disable'
TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e
go test ./cmd/tei -run 'TestTheCLIRunsACollectionSaveThroughTheStudioComposition|TestTheCLIConfirmsTheResultInTheSameTransaction' -v
```

### 17.3 未決（統合の前に Owner が決めること）

- **統合**: branch を main へどう入れるか（指示待ち）。PR #7847 は closed のため**作り直さない**。差分は上記のとおり「採用経路の実装＋手順・試験」だけで、二つ目の実行器と不採用の入力型は含まない。
- **#7761（生成アプリの起動時設定）**: 受領表名は起動時設定から受け取る形にしたが、生成アプリ側の設定部品（`settingsenv`/`settingstartup`/`settingsop` の依存移行）はこの branch の外。生成アプリへ受領表名を届ける配線は、その移行と同じ場所で決める。
- **開示資格（#8096 A9）**: 受領の照会が結果を開示する資格は Host の認可の領域で、アダプタは答えだけを返す。統合時に Host 側の入口へ認可を付けるかは未決。

### 17.4 既知の限界（設計上の事実として残す）

- **ダイジェストの限界（ABA）**: 「空集合を空集合で置き換える」など集合が動かない保存は digest で区別できない（§11・§16.2）。行バージョン／履歴の要求で別に扱う。
- **SQLite**: 行ロックが無いため親行は存在確認のみ（並行性は provider の書込みロックに従う）。PostgreSQL では `FOR UPDATE` で直列化する。
- **差分の未検収**: (a) の CASCADE 孫行の残存と (b) の RESTRICT rollback は CI の実DB試験で固定したが、 明細のキーがDB生成される新しい行（キーを欠く行）は本Unitでは扱わない（必要が示されたときに子Issueで決める）。 UPDATEで省いた任意列は「INSERTと同じ最終値を保証できない」ため拒否する。
- **汎用保存機構 `saveunit` の受領**: 採用経路とは別契約（commit 後の記録・`SAVE_RECEIPT_FAILED`）で、この branch は変更していない（§10.1）。

- 行順序は物理順やdriverの返却順に依存しない。WHERE と同値な親キー列を ORDER BY に使うと全行同値で順序が決まらないため、`internal/standardadapter` は **明細mappingのPrimary Key全列**で並べる。
- Primary Keyが宣言されていない、またはキー属性の列がmappingに無い場合は、**並べないままハッシュせず明示拒否**する（fail-closed）。
- ハッシュ対象列は `SELECT *` の物理列ではなく、**mappingのColumnsの宣言順**の明示列リストである。
- 独立Expected: 同一集合を物理順だけ変えて保存し直してもdigestは同一、行の追加・削除・属性変更ではdigestが変化する。キー未宣言の拒否も独立に固定する。
- 未検証: 格納型差（bigint/numeric）によるdigest変動は未検証。これは #1127 のD2調査材料として残す。

### stale digest の観測範囲（2026-12-14・#8364 D5）

stale digest の実観測は二つを区別する。

- **生成画面の実ブラウザ観測**（`reference/model-driven-pattern/verification/case19_screen_command_browser_test.go`、`tei-effect-fence-postgres-ci`）: 実Chromium＋実PostgreSQLで、第2のwriterが明細集合を変更した後の送信が宣言された `conflict` を返し、独立第2接続で明細行数とreceiptが変わらないことを観測する。**空集合置換**（現在のdigestを述べて空配列を送信）は `committed` を返し、独立readerで明細0行・receipt+1 を観測する（空集合は missing input として拒否されない）。これは生成画面のフォームの観測であり、Studio の renderer ではない。
- **Studio renderer の実ブラウザ観測**（`tools/reference-studio-digest-dom`、#8772 統合済み）: `cmd/tei-studio/assets/main.js` を実Chromeで駆動し、digestレーンの結果段落が宣言された `conflict` を業務の答えとして表示すること、および digest取得後に親キーを変えた送信は **Host execute を呼ばずに**再取得を促す拒否を表示すること（B5スナップショット固定・execute呼出し0回）を観測する。bridge はスタブであり Host ではなく権限を与えない。実DBを跨ぐ競合・行不変は生成画面側が観測する。実Window受入・Owner意味受理は NOT RUN。

### 物理scaleをdigestへ持ち込まない（2026-12-14・#8359レビュー追補）

`internal/detaildigest` の decimal 正準化は、**意味の値**だけを表す。物理列の宣言 scale は digest の一部ではなく、`7`（int64）と `7.00`（numeric(12,2)）は同じ `"7"` に正規化され、同じ digest になる。同じ意味型の値を別の物理格納型・precisionで保存しても digest が変わらない。

- 物理精度に収まるか、意味型として正当か、正準化で値を等しく扱うかは別の責務である（入力検証は #8363 の契約検証が担う）。
- したがって「宣言 scale を超える桁を digest が拒否する」規則は廃止し、値そのものを canonical text にする（指数・非数字は拒否、末尾ゼロは値の一部とみなさない、負のゼロは 0）。
- 独立Expected: int64 の `7` と decimal(scale=2) の `7.00` が同一 digest、`8.00` は異なる digest、`2.5` と `2.50` は同一。
