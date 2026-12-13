# reference-graph-declarations（宣言駆動配置が読む文書の生産と、その出自の記録）

`internal/graphview` の geo・timeline は**宣言された値だけ**を描く。位置と瞬間をどこから得るかは、この参照が扱う。

```text
tei-graph-declarations -positions-tsv positions.tsv -crs EPSG:4326 -axis-order lat-lon
tei-graph-declarations -dsn-env PDSN -positions-relation graph_positions -crs EPSG:4326 -axis-order lat-lon
tei-graph-declarations -dsn-env PDSN -instants-relation graph_instants -clock unix-seconds-utc
```

出力は CLI `-declarations` と Studio Host `GraphProjectionDeclared` が読む文書と同じ形（`crs`・`axisOrder`・`clock`・`positions`・`instants`、subject は `scope/kind/id`）。CRS・軸順・時計は**フラグで宣言する**（推定しない）。DSN は `-dsn-env` が名指す環境変数からだけ読む。

## 列は名指しで要求する

`scope, kind, id, x, y`（瞬間は `at`）。**列名が違う表は拒否**する。位置の表を `(y, x)` として読めば転置した地図を描き、下流では区別できない。非数値・非有限値も拒否する（0 として書かない）。

## 出自の記録（receipt）

宣言値は**実行引数として渡り、Source にも文書にも残らない**。そのため「この絵がどの宣言値を使ったか」を後から検収する経路が無い。そこで receipt を別文書として書く。

```text
tei-graph-declarations -positions-tsv positions.tsv -crs EPSG:4326 -axis-order lat-lon \
  -receipt-out receipt.json
tei-graph-declarations -positions-tsv positions.tsv -crs EPSG:4326 -axis-order lat-lon \
  -verify-receipt receipt.json
```

receipt は次を記録する。

| 欄 | 意味 |
| --- | --- |
| `schemaVersion` | `tei.reference.graph-declarations.receipt/v0`。未知の版は全体を拒否する |
| `documentDigest` | 文書の**正規形**のダイジェスト（整形は表示の都合なので、同じ値なら同じダイジェスト） |
| `source.kind` / `source.name` | `tsv` か `postgres`、とその名前 |
| `source.rowsDigest` | 行の**正規テキスト**のダイジェスト（値が同じなら出所が違っても同じ、値が変われば変わる） |
| `declarations.crs` / `axisOrder` / `clock` | 宣言値そのもの。ダイジェストではなく値で記録する（人が見比べる対象なので） |
| `counts.positions` / `counts.instants` | 行数 |

`-verify-receipt` は receipt と今回の入力が矛盾しないかを確かめ、**人が読める欄から先に**照合する（「CRS が違う」と言う。ハッシュ 2 つを見せない）。ハッシュは残るすべての差（座標・瞬間）の受け皿。

**同じ入力からは同じ receipt**（バイト一致）を試験で固定する。receipt の生成は文書から行ダイジェストを計算する（呼出し元が渡した値ではない）。

## 実行していない検証（NOT RUN）

- 実 PostgreSQL の relation をローカルで読む観測（資格情報が無い）。CI の service container が実行する（`TEI_GRAPH_DECLARATIONS_PG_DSN`、未設定は NOT RUN とし成功とみなさない）
- receipt と**実画面**の結合（receipt は記録であり、描画点との照合は `cmd/tei` の実画面試験が担当）

## この参照が主張しないこと

- 実地理・実時刻。位置と瞬間は**行が持つ値**であり、その値が実世界の座標や時刻を意味するかは呼出し元の宣言の問題
- 製品 Source の意味の正本（型や Contract へ宣言欄を足すかは別の Owner の判断）。receipt は製品の外に置いた記録であり、その判断を先取りしない
