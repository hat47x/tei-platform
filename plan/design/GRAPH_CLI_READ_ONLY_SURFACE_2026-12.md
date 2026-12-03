# `tei graph` ─ 投影・配置を読取り専用のCLI面へ出す

- **作成**：2026-12-03
- **状態**：**実装済み（`cmd/tei` の `graph` コマンド、`internal/operations.ProjectWorkspaceGraph`）**。Studio・実画面・実運用Workspaceでの確認、書込み系の面は未実施。
- **正本との関係**：この文書は「既存の投影・配置をどうCLIに出すか」だけを扱う。図法と投影の意味は [標準グラフの演算と投影の分離](STANDARD_GRAPH_OPERATIONS_AND_VIEW_SEPARATION_2026-12.md) が、CLI全体のJSON契約は [CLI JSON出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md) が持つ。ここではそれらを置き換えない。
- **根拠**：[CLI JSON出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md) の封筒・schema版・引数エラーの規約、`cmd/tei/cli_flag_contract.go` のフラグ契約、`cmd/tei/cli_contract.go` のカタログ、既存の `trace`／`inspect`／`adoption-plan` の実装。

## 1. 何を出したか

```text
tei graph -workspace <dir> -figure <figure> [-layout <layout> -width N -height N [-padding N]]
```

`reference/workspace` に対して実行すると、81 ノード・107 辺の投影が返る（2026-12-03 実測）。図法ごとの差は次のとおりで、これは「図法が表現できないものを Loss として返す」という設計が実データでも働いていることの観測である。

| 図法 | 表示ノード | 描画される辺 | Loss |
| --- | --- | --- | --- |
| `network` | 81 | 107 | 0 |
| `hierarchy` | 81 | 65 | 42 |
| `matrix` | 81 | 22 | 85 |
| `table` | 81 | 0 | 107 |
| `sequence` | 81 | 106 | 1 |

**どの図法も選ぶ subject 集合は同じ 81 件である。** 図法は「何を描けるか」が違うだけで、「何を見せるか」を変えない。この性質は [標準グラフの演算と投影の分離](STANDARD_GRAPH_OPERATIONS_AND_VIEW_SEPARATION_2026-12.md) の実装テストで固定しており、CLI もそれをそのまま公開する。

## 2. 設計上の判断

### 2.1 投影だけを返し、座標は要求されたときだけ返す

`-layout` を省くと `result.projection` だけを返す。座標は「描く」と決めたときだけ必要であり、常に返すと「座標があるから描かれている」と読まれる。`-layout` を与えたときは `-width` と `-height` を必須にし、既定のキャンバスを勝手に作らない。既定値は誰も選んでいない座標を作ることであり、その座標は次の描画で意味を持たない。

`result.placement.bounds` は要求した値をそのまま返す。`result.placement.projection` は入力の投影であり、**配置が投影を変えていないこと**を呼出し側が JSON だけで確認できる。

### 2.2 不明な図法は引数エラーにする

不明な図法を Workspace の読込み後に判定すると `WORKSPACE_LOAD_FAILED` になり、「Workspace が壊れている」と読まれる。実際は利用者の引数が誤りである。そこで `graphview.ValidFigure` を追加し、**Workspace を読む前に** `INVALID_ARGUMENT`（終了コード 2）で返す。同じ理由で `-layout` の無い `-width`／`-height`、負の `-padding`、位置引数も読込み前に拒否する。

### 2.3 スコープは今は固定する

型付きグラフはすべての subject を一つの scope に置く。`trace` は `-scope` を持つが、`graph` はまだ持たない。固定値を黙って使うと別 Workspace で「何も無い」と読まれるため、**投影が空で未解決がある場合はエラー**にし、空の投影を正常終了として返さない。`-scope` を足すか、`trace` と同じ既定へ寄せるかは未決である（§5）。

### 2.4 読み取り専用であることを結果に書く

`result.projection.authority` は `candidate-read-only`、`authorityLimits` は「受理ではない」「正本ではない」「Loss は図法が表現できないもの」「表示 ID は Inspect の引数ではない」を並べる。**図が出たことを受理と読ませない。**

## 3. 触った面

CLI にコマンドを一つ足すと、複数の契約面が同時に動く。すべて更新した。

| 面 | 変更 |
| --- | --- |
| `cmd/tei/cli_commands.go` | `acceptedCommands` に `graph` を追加 |
| `cmd/tei/main.go` | フラグ定義（`-figure`／`-layout`／`-width`／`-height`／`-padding`）と、`adoption-plan` と同じ位置でのディスパッチ |
| `cmd/tei/cli_graph.go` | コマンド本体 |
| `cmd/tei/cli_contract.go` | `tei.cli.graph/v0` のカタログ行 |
| `cmd/tei/cli_flag_contract.go` | 許可フラグ・位置引数なし・1値フラグの3表 |
| `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` | 契約表の1行 |
| `internal/operations/graph_projection.go` | Workspace から投影を作る関数 |
| `internal/graphview/projection.go` | `Figures`／`ValidFigure`／`FigureNames` の公開（図法集合を二重に持たないため） |

## 4. 検証

- `go build ./...`：成功。
- `go test -count=1 -run "TestGraph" ./cmd/tei`：全件成功。次を固定する。
  - 実 Workspace の投影が `tei.cli.graph/v0` の封筒で返り、`authority` が `candidate-read-only`、表示ノードが qualified key と scope を持つこと。
  - `-layout` 無しでは `placement` を返さないこと。
  - `-layout` 有りでは点がノード数と一致し、キャンバス内にあり、`bounds` が要求値であり、**投影指紋が変わらない**こと。
  - 5 図法すべてが到達可能で、`losses` を常に持つこと。
  - 7 通りの引数エラーが終了コード 2・`INVALID_ARGUMENT` で返ること（workspace 無し、figure 無し、未知図法、キャンバス無しの layout、負の padding、位置引数、未知 layout）。
  - `FigureNames` が閉じた集合と一致すること。
- 実測（`reference/workspace`）：5 図法すべてが 81 ノードを表示し、辺と Loss が表のとおり。
- `go test -count=1 ./cmd/tei`（契約・発見・ヘルプの既存試験を含む）：成功。
- **未確認**：Studio、実ブラウザ、実運用Workspace、複数 scope の Workspace、巨大グラフでの時間・サイズ。

## 5. 次に決めること

1. **`-scope`。** 現状は固定値。`trace` と同じ既定に寄せるか、明示必須にするか。固定のままなら、別 scope の Workspace で誤解を招かないよう §2.3 のエラー文をさらに具体化する。
2. **選択の指定。** 根からの近傍や明示ノード集合は Go パッケージにはあるが、CLI には出していない。`trace` と同じ subject 指定の語彙で出すかを決める。
3. **書込み系。** 編集セッション（[ノードベース編集の二種類の編集](NODE_EDIT_SESSION_LAYOUT_AND_PROPOSAL_SEPARATION_2026-12.md)）の提案を CLI に出すのは別作業。出すなら `sourceWrites: []` と `accepted: false` を封筒でも保つ。
4. **Studio 接続。** `result.placement` を `reference/tei-studio-graph` の入力へ写す変換は未接続。

## 6. この文書が主張しないこと

- 図が出たことは受理でも正本でもない。表示 ID は Inspect の引数ではない。
- 5 図法が同じ subject 集合を選ぶことは、それぞれの図が意味的に正しいことを意味しない。図法ごとの Loss は「その図法が表現できないもの」であり、モデルの欠落ではない。
- 実測値は `reference/workspace` 一つに対する観測であり、他の Workspace の値ではない。
- CLI に出したのは読み取りのみで、Source の書込み・受理・外部作用は無い。
