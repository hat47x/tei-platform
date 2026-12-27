# 既存データベースから少しずつTEIへ寄せる

既にあるPostgreSQLの表を、**作り直さずに**TEIの宣言へ寄せる最初の一歩を説明します。ここで行うのは**観測と計画の読み取り**であり、意味の受理・Sourceの書換え・移行の適用・本番切替ではありません。TEIは既存DBへ書き込みません。

- 対象: `tei db-introspect`（既存DBのカタログを読む）→ `tei adoption-plan`（表ごとの採用状態と次の一手を読む）→ 写像（`persist`）の宣言 → `tei validate`。
- 前提: ビルド済みの`./tei`（[TEIを動かす](getting-started.md)）、既存DBの読み取り用接続先、DBの名前を自分で確認できること。
- **コマンドを実行する場所**: この文書のコマンドは、`./tei` をビルドした**リポジトリのルート**で実行します。`go run ./cmd/tei …` を使う場合も同じです。作業領域（`./adopted`）をリポジトリの外に作っても、`go run` をその外のディレクトリで実行すると `go.mod file not found` で失敗し、`tei`自身の診断ではありません。

## 0. 誰がこのDBの表を変更するかを先に決める

作業領域の `database` 宣言の `ownership` で、DBの構造を変更する責任者を選びます。

```tei
database sales_core {
    kind relational
    ownership external-observed
    uses semantic sales
}
```

| `ownership` | 選ぶ場面 | 写像に書いていない列・表の扱い |
| --- | --- | --- |
| `external-observed` | 旧システムなど、TEIの外でDBの構造を管理している。**既存DBはここから始める** | 事実として報告するだけ。`plan-migration`・`database-reconcile` は拒否され、移行の版を置くと `validate` がエラーにする |
| `managed-here` | このDBの構造をTEIの宣言で管理する | `plan-migration` は写像に無い表・ビュー・列と、その列に付いた一意制約・外部キー・索引、写像に無い表・列への外部キー、残す外部キーが参照する一意制約・一意索引を消さず、残したものを標準エラーに出す。写像がその一意制約・一意索引を同じ名前の別のものに置き換えるときは、対象の名前を出して計画を断る。写像から表を外しても、その表を消す文は出ない。式や条件が読む列は観測に出ないので、写像に無い列がある表では、式索引と条件つき索引もすべて残す。写像では書けない列の既定値も残す。消すときは、版に `DROP` を自分で書く。`database-reconcile` は差分として `drop-table`・`drop-column` を返す |

- この手順の `db-introspect`・`adoption-plan`・`validate` は、どちらでも同じように使えます。ただし `-aspect overview` は、`external-observed` のDBを `unmanaged` として合計から除きます。
- `managed-here` へ切り替えるのは、残す列と制約をすべて写像に書き、`adoption-plan` の `unmappedInMapping` が空になってからです。写像に無い外部キー・一意制約・索引と、列の既定値は `unmappedInMapping` に出ません。切り替えた直後に `database-reconcile` の差分を読み、意図しない `drop-*` と `alter-column` が無いことを確かめます。
- 差分が無くても、DBが宣言と同じとは限りません。`CHECK` 制約とトリガーは観測せず、差分にも通知にも出ません。書き込みのときには働くので、DBの定義を別に確かめます。計画の規則は[データモデルと物理DBの往復](../plan/design/DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12.md)の3.1に、扱わない項目は同じ文書の§8に、SQLiteで観測しない項目は[SQLiteの制限](../plan/design/SQLITE_INTROSPECTION_LIMITATIONS_2026-11.md)の2章にあります。
- 破壊的な文は `-allow-destructive <版ID>` で名指したときだけ実行されます（履歴も表も無いDBに最初に適用する版だけは、名指しは要りません）。名指しは「消してよい」という指示です。写像の書き漏らしかどうかは検査しません。

## 1. 既存DBを観測する

```bash
./tei db-introspect -provider postgres \
  -dsn 'postgres://<利用者>@<host>:<port>/<既存DB>?sslmode=disable' \
  -database sales_core -snapshot-out observed.json
```

`-snapshot-out` を付けると、カタログを**保存済みsnapshot**として書きます。以後の`adoption-plan`と`db-introspect -observed`は、DBへ接続せずこのファイルだけを読みます（読み取り専用。既存DBの変更も、TEIの意味の受容も行いません）。

## 2. 表ごとの採用状態を読む

```bash
./tei adoption-plan -workspace ./adopted -observed observed.json -aspect tables
# 人向けの要約（1表1行）: 同じ事実をJSONではなく行で読む
./tei adoption-plan -workspace ./adopted -observed observed.json -aspect tables -format text
```

`-format text` は `-aspect tables`・`relations`・`next-actions` の3つで使えます。表・外部キー・次の一手ごとに1行、その下に説明が必要な事実（`missing in catalog:` など）を出します。`tables` と `next-actions` では、担当（`owner`）がすべての対象で同じなら、先頭に対象の件数と一緒に一度だけ出し、一つでも違えば対象ごとに出します。`next-actions` の理由（`why`）も同じです。担当や理由の無い対象は、この件数に入りません。`relations` の担当は、常に関係ごとに出します。他のaspectは、行の意味がfield名にあるためJSONのままです（`-format text` を渡すとその旨の引数エラーになります）。

`-workspace` は、既存DBへ寄せたい宣言を置くTEIの作業領域です。まだ何も宣言していない場合は、観測した表がすべて `candidate-only` になります（`no-accepted-mapping-claims-this-table`）。状態は4つです。

| 状態 | 意味 | 次の一手の例 |
| --- | --- | --- |
| `modelled` | 受理済みの写像がその表を主張し、写像の列が全て観測にある | `none` |
| `mapped-with-drift` | 写像はあるが、宣言した列が観測に無い | `reconcile-mapping` |
| `candidate-only` | 観測はあるが、受理済みの写像が無い | `model-table` |
| `unexplained` | どちらでもない（観測も写像も根拠にならない） | `observe` |

`mapped-with-drift` の行は `missingInCatalog` を、`modelled` の行は `unmappedInMapping` を返します。**どちらも落とさずに報告する**ので、写像の書き漏らしと、宣言に無い既存列の両方を見分けられます。

外部キーは `-aspect relations` で1行ずつ読めます。物理的に存在するが受理済みのRelationが無い外部キーは `candidate-only` で、`declare-and-store` が次の一手です（`observedOnDelete` に削除時の動作が載り、宣言側が沈黙していれば `declaredOnDelete` は空です）。

どの作業を先に進めるかは `-aspect next-actions` が `observe` / `author` / `ask-owner` / `none` に分けて返します。`ask-owner` は「再読取では生まれない意味の決定」であり、**呼出し側が勝手に決めてよいものではありません**。

## 3. 写像を宣言する

`-aspect model-candidate` と `db-introspect -observed <snapshot> -semantic-source` が、観測からの**候補**を返します。候補は投影であって受理済みの意味ではありません。採用する場合は、意味（`data`）を案件側で書き、写像（`persist`）で表と列を結びます。

```tei
persist sales_core.order_lines {
    database sales_core
    semantic sales.order_lines
    table sales.order_lines

    column sales.order_lines.order_id -> order_id storage int64 required
    column sales.order_lines.line_no -> line_no storage int64 required
    column sales.order_lines.quantity -> quantity storage int64 required
    column sales.order_lines.unit_price -> unit_price storage decimal required
    column sales.order_lines.note -> note storage text optional

    primary-key sales.order_lines.order_id
    primary-key sales.order_lines.line_no
}
```

- `persist` の `semantic` と `column` に書く canonical ID は、各dot区間が `[a-z][a-z0-9_]*`（**小文字のみ**）です。`sales.Customer` のように大文字を含めると `PARSE_ERROR invalid canonical id` で止まります。`data` の宣言で使った名前をそのまま使うのが最短です。

`storage` は `int64`・`varchar`・`text`・`datetime-tz`・`date`・`decimal`・`json`・`boolean` のいずれかです（`int32` などは `INVALID_PERSISTENCE_STORAGE_TYPE` で拒否されます）。
- `primary-key` を書かないと、`tei validate` は `CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE` を**警告**として返します。行を一意に決める宣言が写像側に無いためです。警告のまま進めると、その写像は行の識別子を主張しません。
- `table` はスキーマ修飾した実表名にします。観測が `sales.order_lines` なら `public.order_lines` ではありません。

## 4. 宣言して、また読む

```bash
./tei validate -workspace ./adopted
./tei db-introspect -provider postgres -dsn '…' -database sales_core -snapshot-out observed2.json
./tei adoption-plan -workspace ./adopted -observed observed2.json -aspect tables
```

`candidate-only` だった表が `modelled` になり、`mapped-with-drift` が解消されたことを確認します。解消しなければ、写像の列名・`storage`・`primary-key` のいずれかが観測と合っていません。

## 5. 完了の判定（`validate` の `ok` は採用の完了ではない）

`tei validate` の `ok` は、宣言が読めて検証を通ったことだけを述べます。`persist` を一つも書かず、`data` と `database` だけの作業領域でも `ok` になります。**`ok` を見て作業を終えないでください。**

この手順の完了は、次の2つを**両方**満たしたときです。

1. `tei validate -workspace ./adopted` が `ok`。
2. `tei adoption-plan -workspace ./adopted -observed observed2.json -aspect tables` で、採用しようとした表の `state` が `candidate-only` から `modelled` に変わり、`missingInCatalog` が空。`unmappedInMapping` は、宣言に含めないと決めた列だけが並ぶ。

```bash
# 完了の確認はこの1行で足りる（modelled が増え、missing in catalog が消えている）
./tei adoption-plan -workspace ./adopted -observed observed2.json -aspect tables -format text
```

`modelled` が0件のまま `ok` だけが出ている場合、写像が書かれていないか、`table` のスキーマ修飾・`storage` の種類・`primary-key` の宣言が観測と合っていません。手順2の状態表へ戻り、`nextStep` が `model-table` の行から直します。

### `modelled` でも Owner の決定が残る場合

写像が全部の列を覆っていても、`nextStep` が `author-candidate-key` のまま残ることがあります。業務キーが**構造上の候補**のままで、まだ受理されていないためです。この状態は次のように出ます。

- `-aspect tables`: `state=modelled`、`next=author-candidate-key`
- `-aspect next-actions`: `action=ask-owner`、`gate=accepted-business-key`、`owner: tei knowledge-data-design-candidate-review`、`why:` に「再読取では満たせない」旨
- `-aspect stages`: `populate` のままで、`contract` へ進む関門が `accepted-business-key`

**`ask-owner` は、写像・列・`primary-key` の作業が終わっていないという意味ではありません。** 残っているのは「この構造上のキーを業務のキーとして受理するか」という、CLIの再読取では生まれない決定です。手順3〜4の作業（採用）は完了しており、完了条件の2番目は満たしています。決定は `owner` が名指す窓口へ引き継ぎます（`tei knowledge-context -disclose data-design` が返す fingerprint を前提に `tei knowledge-data-design-candidate-review` へ渡す。前提が満たせるかは `owner[].prerequisite` と `followable` が述べます）。

### 2つの終わりを混ぜない

- **採用の終わり**: 採用しようとした表が `modelled` で `missingInCatalog` が空。写像の作業が残っていない。
- **残作業ゼロ**: `-aspect next-actions` の `author` が0。**`ask-owner` は呼出し側の作業ではない**ので、これが残っていても「採用の終わり」は判定できる。

`author` が残るうちは、その対象（未採用の表、未宣言の外部キー、driftした写像）に写像の作業が残っています。`none` が全てになるのは、採用対象をすべて終え、かつOwnerの決定まで済んだ後です。

## この手順で主張しないこと

- 表名が一致したことは、その表が業務上その意味であるという**Ownerの決定**ではありません（`matching-a-table-name-is-not-an-owner-decision`）。
- スキーマの一致は、読み書きの権限を意味しません。`adoption-plan` は既存DBを変更せず、移行を適用しません。
- `-aspect stages` の段階は計画上の位置であり、実行された証拠ではありません。Expand/Backfill/Validate/Cutover/Contractの進行判定、書込み、切戻しは、この手順の範囲外です。
- 複数DBの比較（`-aspect overview`）や、`progress`（前後の観測の比較）は、観測を2つ以上用意して別に実行します。
