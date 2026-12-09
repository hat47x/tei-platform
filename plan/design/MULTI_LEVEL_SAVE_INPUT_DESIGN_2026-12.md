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

- `detailGuard digest` は**満たす**（設計の推しのうち、この守りは実装済み）。評価と実装: 集合の正準化は「子キーの列順で並べた行のテキスト」とし、`Store` の任意能力 `DetailDigestReader`（`DetailDigest(ctx, ref, tx)`）が読む。`Store` インタフェースは変えない（能力の不在は `SAVE_DETAIL_DIGEST_UNSUPPORTED` として拒否し、守りを黙って落とさない）。`RelationChange.ExpectedDetailDigest` を述べた保存は、Saver が**同じトランザクション**内で比較する（不一致は `SAVE_DETAIL_DIGEST_CONFLICT` = 業務拒否・効果なし）。実PostgreSQLで、現在のダイジェストは保存でき、古いダイジェストは行を書かずに拒否されることを観測した（`case17_request_rows_save_test.go`）。**ダイジェストは行バージョンではない**: 元の集合へ戻すと同じ値になるので、守るのは読み取りから保存までの窓だけである（U11 の負の結果がそのまま当てはまる）。
- `receipt required`（操作IDと確定結果の記録）も**満たす**（契約と実DBの記録まで）。`SaveUnit.OperationID` が操作IDを運び、任意能力 `ReceiptRecorder`（`RecordReceipt(ctx, SaveReceipt)`）が確定結果を記録する。Saver は**書込み前に**能力の不在を拒否し（`SAVE_RECEIPT_UNSUPPORTED`・効果なし）、**Commit 成功後の記録失敗**は `SAVE_RECEIPT_FAILED` かつ `EffectUnknown: true` として返す — 行は保存済みで記録だけが欠けた状態を「効果なし」と読み違えさせない。`PostgresStore.WithReceipts(table)` が `ReceiptableStore` を返し、受領表へ操作ID・owner・generation・適用結果を記録する。**操作IDが主キー**なので同一操作の再記録は拒否され、再送は照会へ誘導される。
  **受領表の配置（残論点）**: 受領表は業務の宣言ではなく運用基盤（どの操作が確定したかの照会記録）なので、モデルから導出しない。構成時に表名を明示し、DDL は `ReceiptTableDDL` を呼出し側が実行する（Store が裏でスキーマを作らない）。環境ごとの表名の決め方（環境宣言に置くか、Host の構成に置くか）は未決であり、ここは Owner の判断を要する。
- `save_collection` 操作（`internal/operations`）から汎用保存経路への配線は、**契約から入力名を導出するところまで**実装した（`CollectionSaveInputFor`）。ヘッダの名前は契約の `Inputs` が、明細の名前は明細Dataの属性が決める（canonical でも local でも受け、local へ正規化する）。契約が `Guard: digest` を述べていればダイジェストは必須、述べていなければ述べられたダイジェストは拒否する（守りの意味を二つにしない）。製品CLIの入口も実装した（`tei view -rows`＝JSON配列の明細行、`-detail-digest`＝呼び出し側が読んだダイジェスト。`-rows` なしのダイジェストは引数の誤りとして拒否）。**実DBでのCLI経路の検収は未実施**（現在の実DB実測は saveunit/command 層まで）。
- 三階層以上（孫）は表現していない。二階層の検収が済んだ段階である。
- **製品CLI経路で見つかった構造の欠落（2026-12-09 実測）**: `tei view -command -rows` を実行すると、`PostgresDataExecutor` は明細の Data をパターンの関係から導出するが、**アプリケーション言語には「コマンド束縛と関係の両方を持つパターン種別が無い」**。実測では `header-detail` は `relation` を受け、`data`・`interaction` を拒否する（＝`view -command` の対象にならない）、`record` は `data`・`interaction` を受け、`relation` を拒否する（＝明細を運べない）。したがって **CLI からは現状 `save_collection` を駆動できない**。解くには (a) `record` に `relation` を許す、(b) `header-detail` にコマンド束縛を許す、(c) 明細の Data を `-rows` 側で名指す（実行器の導出をやめ、呼び出し側が明示する）のいずれかの意味判断が要り、**Owner の決定なしに選べない**。この節は「実装した」ではなく「実測した欠落」として記録する。

## 10. 受領表（receipt journal）の運用手順

`receipt required` を満たすには、確定結果を書く表が実在しなければならない。この表は**業務の宣言ではなく運用基盤**（どの操作が確定したかの照会記録）なので、モデルから導出しない。以下は実装済みの契約に対する運用手順である。

**誰が表を作るか。** 呼び出し側（配備先の運用）が作る。`saveunit.ReceiptTableDDL(表名)` が返す DDL を実行する。Store は裏でスキーマを作らない（宣言に無い表を勝手に作るのは、モデルが述べていない構造を製品が発明することになる）。アプリの `*.tei` にも永続化マッピングにも受領表は書かない。

**表名をどう決めるか（未決・Owner判断）。** 現状は `PostgresStore.WithReceipts(<表名>)` に構成時で渡す。環境ごとに表名を変える場合、その対応を「環境宣言に置く」か「Host の構成に置く」かは決まっていない。決めるまでは、配備先の構成（プロセス起動時の設定）で1つの表名を渡す運用にする。

**列と制約。** `operation_id`（主キー）、`owner`、`generation`、`application`、`pattern`、`applied`（JSONB）、`recorded_at`。主キーは「1操作に1確定結果」を強制し、同じ操作の再記録を拒否する。再送は記録ではなく**照会**へ回る。

**照会（実装済み）。** `ReceiptableStore.LookupReceipt(ctx, operationID)` が確定結果を返す。戻り値の2番目が `found` であり、**「その操作の記録が無い」と「まだ答えが分からない（読み取り失敗）」を区別する**。再送を判断する呼び出し側はまずここを見る。

**保持。** 保持期間・削除の方針は未決（業務の監査要件に依存する）。少なくとも、照会が要る期間（再送が起こり得る期間）より短くしてはならない。

**順序と効果不明。** 記録の失敗は保存の Commit 後に起こり得る。そのとき `SAVE_RECEIPT_FAILED` かつ `EffectUnknown` を返し、**行は保存済みで記録だけが欠けた状態**を「効果なし」と読み違えさせない。呼び出し側は再送ではなく照会（`LookupReceipt`）で確認する。記録能力の不在は**書込み前に**拒否される（`SAVE_RECEIPT_UNSUPPORTED`・効果なし）ので、能力の無い構成では副作用が残らない。
