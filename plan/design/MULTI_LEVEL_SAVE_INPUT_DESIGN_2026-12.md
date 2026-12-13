# 多階層保存の入力の型（設計提案）

- 状態: **提案（未採用・Owner未受理）**
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)（標準CRUD）、[#5824](https://github.com/hat47x/tei-platform/issues/5824)（保存の確定範囲と同時更新）、[#2622](https://github.com/hat47x/tei-platform/issues/2622)（SmartDB一般化・Data Operations）
- 前提: [汎用保存機構](../../internal/saveunit/README.md)（`SaveUnit`／`EntityChange`／`RelationChange`）、[宣言効果の実PostgreSQL適用](../../internal/command/postgres_store.go)（`PostgresDataExecutor`）
- この文書の役割: 親子（見出し＋明細）を一つの保存単位として実DBへ適用するために、**呼び出し側が明細行をどう渡すか**の型を決める。実装はしない。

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

## 9. 実装の現在地（2026-12-08 実測）

検収の条件のうち、次を実装して実PostgreSQL 17.12で観測した（`reference/model-driven-pattern/verification/case16_request_rows_save_test.go`、DSN未設定ならSKIP）:

- 明細行の受け渡し: `command.Request.Rows`（`[]map[string]string`、予約名 `_kind` が行の操作を述べる）。親の属性値は `Inputs`、明細の属性値は `Rows` に置くので、同じ名前の属性が両方に現れても混同されない。
- 適用の意味: **差分**。明細の名指した行だけが create/update/delete になり、渡さなかった行は変わらない。
- 削除の表現: **明示した削除操作**（`_kind=delete`）。行の名指しのない削除は存在しない。
- 一つの保存単位: 親1件＋明細2行の追加＋既存明細1行の更新、および既存明細1行の明示削除を、別々の保存単位として一つの取引で適用し、独立した読み取りで確認した。
- 意味の外の拒否: 明細の行が子Dataの属性でない名前を含むとき、`_kind` が無いとき、`_kind` が create/update/delete 以外のとき、いずれも**行を書かずに**拒否する（操作を推測しない）。

**実装しなかったもの（この文書の停止条件どおり）:**

- `detailGuard digest` と `receipt required` は汎用経路では満たさない。評価: 明細集合のダイジェストの計算には「集合の正準化の契約」（行の並びを無視するか、キーの順序を正本とするか）と、操作IDの発行点（呼び出し側か、Storeか、effectcommit.Runnerか）が要る。手書き経路（`effectcommit.Runner`）は両方を持つ。汎用経路がそれを真似るには、`Store.ApplyChanges` が読んだ明細集合のダイジェストを返すか、Saver が保存前に読むかの**どちらかの契約追加**が必要であり、これは[標準CRUDの設計 §6](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md#6-作業の分担) の実装方式の判断（Owner）に含まれる。弱い守りのまま実行可能に広げることはしない。
- `save_collection` 操作（`internal/operations`）から実行器への配線は未実装。現在地は `Request.Rows` → `PostgresRowsToChanges` → `SaveUnit` であり、操作面の契約がどの入力を `Rows` に写すかは、操作面の設計の15章（未決）の後で決まる。
- 三階層以上（孫）は表現していない。二階層の検収が済んだ段階である。

## digestの機械的安定性（2026-12-13・#8361）

`detailGuard digest` の現在形は、保存済み明細集合の各行を正準JSONにした文字列を、**宣言された明細のPrimary Keyによる全順序**で並べた SHA-256 である（行番号とJSONを `index:json` で連結）。これは意味の採択ではなく機械的定義であり、意味（順序非依存ハッシュ等）の採択は #1127 のOwner判断に残る。

- 行順序は物理順やdriverの返却順に依存しない。WHERE と同値な親キー列を ORDER BY に使うと全行同値で順序が決まらないため、`internal/standardadapter` は **明細mappingのPrimary Key全列**で並べる。
- Primary Keyが宣言されていない、またはキー属性の列がmappingに無い場合は、**並べないままハッシュせず明示拒否**する（fail-closed）。
- ハッシュ対象列は `SELECT *` の物理列ではなく、**mappingのColumnsの宣言順**の明示列リストである。
- 独立Expected: 同一集合を物理順だけ変えて保存し直してもdigestは同一、行の追加・削除・属性変更ではdigestが変化する。キー未宣言の拒否も独立に固定する。
- 未検証: 格納型差（bigint/numeric）によるdigest変動は未検証。これは #1127 のD2調査材料として残す。

### 親行ロックによる直列化（2026-12-13・#8362）

`save_collection` の digest 照合→DELETE→INSERT は、**親行を `SELECT ... FOR UPDATE` で排他ロックしてから**行う。同じ親キーに対する2つの書込みはこの行ロックで直列化され、後から入った書込みは置換後の集合を読んで digest 不一致となり、宣言された `conflict` を業務の答えとして返す。先行書込みが成功した後も同じ digest を述べた2つ目が `saved` を返すことはない。

- PostgreSQL と MySQL(InnoDB) の dialect が親行ロック文を提供する。ロック文は adapter が型で確認する optional capability であり、無い dialect を「直列化済み」とみなさない。
- SQLite は行ロックを持たない。この adapter では親行ロックを省略し、SQLite の書き込みロックに依存する。したがって **SQLite では digest 照合と置換の原子性をこの adapter が保証しない**（実PostgreSQLの並行Expectedで検証する対象はこの経路）。
- 並行Expectedは `TEI_CONCURRENT_PG_DSN` と明示確認の下だけ実行し、未設定なら SKIP。2 writer が同一 digest を述べ、`saved` 1件・`conflict` 1件、独立接続で最終集合がどちらか一方の置換と一致することを確かめる。

### 明細入力の契約検証と数値輸送（2026-12-13・#8363）

`save_collection` の明細行は `map[string]any` を輸送形式とするが、adapter は**無検証にSQLへ渡さない**。書込み前に次を理由付きで拒否する。

- mappingが宣言していない属性（黙って無視しない）。
- 親キーと異なる値を明細行が述べた場合（呼び手の値を黙って親キーで上書きしない）。
- required属性の欠落、required属性へのnull。
- storage型に合わない値（`int64`・`varchar`・`boolean`・`date`・`datetime-tz`・`decimal` の基本検査）。
- Optional属性は欠落またはnullを許す。親キーの省略は許し、adapterが親キーを補う（一致する値の再述も許す）。

**数値精度の扱い（決定ではなく現状の記録）**: JSON経由の数値はJS Number（float64）になり、int64の全範囲を正確に運べない。renderer/consumerが識別子をJSON数値で送る場合、2^53を超える値の精度は輸送時点で失われ得る。adapterは整数値として表せるfloat64を受け入れるが、失われた精度を復元しない。正式な輸送方針（識別子を文字列に固定するか、数値を10進文字列で運ぶか）は #1127 のD2/輸送設計の判断材料として残し、本Issueでは契約検証の境界を固定するに留める。単行adapter（create/update）の入力経路は本Issueの対象外（共通化の要否は別途評価）。
