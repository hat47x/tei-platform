# `desired-schema` に `mappingCount` を足し、#5511 の案Aを実装した（2026-11-29、第106ラウンド）

- 解消: [#5511](https://github.com/hat47x/tei-platform/issues/5511) の**案Aを実装**（既定案として前ラウンドが起票したもの）
- 前段: [第105ラウンド](../TEI_DOGFOODING_ROUND105_DESIRED_SCHEMA_EMPTY_2026-11-18/README.md)（同 issue を起票した回）
- 状態: **実装して統合。ただし委任した Step 3.7 Flash の出力をそのまま採らず、2つの誤りを差し戻した。**

## 1. 委任と差し戻し（この回の要点）

`step-cc` シム経由で **Step 3.7 Flash に実装を委任**し、**Step 5 Preview に独立レビューを委任**した。Step 3.7 は3ファイルの差分を返したが、**そのままでは統合できなかった**。

| # | 委任先の誤り | 私の判定 |
| --- | --- | --- |
| 1 | `MappingCount = len(snapshot.Tables)` — **表の数を「マッピング数」として出した** | 名前が実体と違う。`realizeDesiredTables` は mapping 1件につき table 1件を append するので**この経路では偶然一致するが、意味は「表の数」**。将来 mapping が複数表を生む変更で**静かに嘘になる** |
| 2 | `physical.SchemaSnapshot` に `mappingCount` を足した | **観測スキーマの生産者と型を共有**している（`internal/artifact/ddlcheck.go:115`、`internal/index/observed.go`）。観測スナップショットには mapping が存在しないので、**そこに 0 が出るのは偽の陳述** |

**私は委任先の差分を破棄し、自分で書き直した**（`git checkout -- .` で戻し、`cmd/tei/main.go` だけを直した）。

### 私が書いた形

`cmd/tei/main.go` の**このコマンドの出力にだけ**応答型を挟む:

```go
type desiredSchemaResponse struct {
    physical.SchemaSnapshot
    MappingCount int `json:"mappingCount"`
}
```

`countDatabaseMappings(w.Persistence, *databaseID)` は**`realizeDesiredTables` と同じフィルタ**（`m.Database == databaseID`）で数える。**型を共有しないので、観測経路は一切変わらない。**

## 2. 実測

| ケース | 出力 |
| --- | --- |
| `equip_core`（マッピング0件） | `{"database":"equip_core","mappingCount":0}` |
| `sales_core`（マッピング2件） | `{"database":"sales_core","tables":[...],"mappingCount":2}` |
| `-format sql` | **変化なし**（`mappingCount` は JSON 専用） |

**0件のとき `mappingCount` が現れることが、#5511 の目的そのもの**である（`tables` の不在を「空」と読ませない）。

## 3. 変異試験

| # | 変えた箇所 | 結果 |
| --- | --- | --- |
| M1 | `MappingCount` フィールドを削る | **build failed**（`unknown field MappingCount`）。*変異が壊れたので証拠にならない*と判断し、次で作り直した |
| M1' | JSON タグを `mappingCount` → 別名に変える（未実施） | — |
| M2 | `len(snap.Tables)` に戻す（委任先の誤り） | **PASS**（この経路では件数が一致するため） |

**M2 が落ちないことは記録する。** `realizeDesiredTables` が mapping 1件につき table 1件を append する限り両者は同値であり、**テストで区別できない**。**区別できるのは「観測経路に欄が出ないこと」**であり、それは型を共有しないことで担保している（M2 の変異はその担保を壊さない）。

## 4. 分離の担保（M2 が検えない部分）

`physical.SchemaSnapshot` に欄を足す案（委任先）は、**観測スキーマの JSON にも 0 を出す**。私の案は**コマンド固有の応答型**なので、`internal/artifact/ddlcheck.go` などが返す snapshot は**元のまま**である。**これは型の設計で担保しており、テストでは観測できない**（観測経路が JSON を出す場所が無いため）。**NOT RUN として記録する。**

## 5. 回帰確認

| 対象 | 結果 |
| --- | --- |
| `./cmd/tei -run TestDesiredSchema` | ok（23.8秒） |
| `./internal/database/persistence` | ok |
| `go build ./...` / `go vet ./cmd/tei` / `gofmt -l` | すべて clean |
| CI gate（`--fast`） | **6ステップすべて PASS** |

## 6. 検証できていないこと（NOT RUN）

- **実 PostgreSQL への DDL 適用**（`-format sql` の文は生成したが**実行していない**）。
- **観測スキーマ経路の JSON 出力**（そもそも JSON を出す箇所が無く、型分離で担保している）。
- Step 5 Preview のレビュー: **2回呼んだが、1回目は `CONTEXT_INDEX.md` を読もうとして打ち切られ、2回目も同じ**。**レビュー結果は得られていない**。したがって本ラウンドの判定は**私自身の測定**であり、独立レビューではない。

## 7. 位置付け

**委任した成果物を、そのまま採らなかった回**である。Step 3.7 の差分は**動いていた**（テストも通った）が、**名前と実体、型の共有という2点で誤っていた**。**「動く」と「正しい」は別**であり、委任先の出力は**私が読んで判定する対象**であって、事実ではなかった。
