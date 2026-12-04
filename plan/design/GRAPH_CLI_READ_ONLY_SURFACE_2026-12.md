# `tei graph` ─ 投影・配置を読取り専用のCLI面へ出す

- **作成**：2026-12-03
- **状態**：**実装済み（`cmd/tei` の `graph` コマンド、`internal/operations.ProjectWorkspaceGraph`）**。Studio・実画面・実運用Workspaceでの確認、書込み系の面は未実施。
- **正本との関係**：この文書は「既存の投影・配置をどうCLIに出すか」だけを扱う。図法と投影の意味は [標準グラフの演算と投影の分離](STANDARD_GRAPH_OPERATIONS_AND_VIEW_SEPARATION_2026-12.md) が、CLI全体のJSON契約は [CLI JSON出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md) が持つ。ここではそれらを置き換えない。
- **根拠**：[CLI JSON出力契約](CLI_JSON_OUTPUT_CONTRACT_2026-10.md) の封筒・schema版・引数エラーの規約、`cmd/tei/cli_flag_contract.go` のフラグ契約、`cmd/tei/cli_contract.go` のカタログ、既存の `trace`／`inspect`／`adoption-plan` の実装。

## 1. 何を出したか

```text
tei graph -workspace <dir> -figure <figure> [-layout <layout> -width N -height N [-padding N]]
tei graph -workspace <dir> -graph-op <operation> [-from <id> [-to <id>] [-direction <d>] [-depth N] [-max-depth N -max-paths N]]
```

**投影**は `-figure` で選ぶ。`reference/workspace` に対して実行すると、81 ノード・107 辺の投影が返る（2026-12-03 実測）。図法ごとの差は次のとおりで、これは「図法が表現できないものを Loss として返す」という設計が実データでも働いていることの観測である。

| 図法 | 表示ノード | 描画される辺 | Loss |
| --- | --- | --- | --- |
| `network` | 81 | 107 | 0 |
| `hierarchy` | 81 | 65 | 42 |
| `matrix` | 81 | 22 | 85 |
| `table` | 81 | 0 | 107 |
| `sequence` | 81 | 106 | 1 |

**どの図法も選ぶ subject 集合は同じ 81 件である。** 図法は「何を描けるか」が違うだけで、「何を見せるか」を変えない。この性質は [標準グラフの演算と投影の分離](STANDARD_GRAPH_OPERATIONS_AND_VIEW_SEPARATION_2026-12.md) の実装テストで固定しており、CLI もそれをそのまま公開する。

**図の演算**は `-graph-op` で選ぶ。投影が「グラフ全体をどう見せるか」であるのに対し、演算は「ある subject から何が辿れるか」という別の問いに答える。

| 演算 | 必要な選択子 | 答えること |
| --- | --- | --- |
| `degrees` | なし | 各ノードの入次数・出次数・自己ループ数 |
| `neighborhood` | `-from`、任意で `-depth` | `-from` から指定ホップ以内の subject とその間の辺 |
| `reachable` | `-from` | 到達可能な全体と、循環を閉じる強連結成分 |
| `paths` | `-from`、`-to`、`-max-depth`、`-max-paths` | 反復なしの経路。上限で切ったら `truncated` を立てる |

`reference/workspace` での実測（2026-12-04）：`degrees` は全ノードの次数、`neighborhood -from sales.order.customer -direction outgoing -depth 1` は 2 ノード・1 辺、`reachable -from sales.order.customer -direction both` は 75 ノードで循環 1 件、`paths` は上限 3 で 3 件・`truncated: true` を返した。

**演算結果は投影の代わりに返し、併記しない。** 投影はグラフ全体の見え方であり、演算はある subject からの答えである。一つの結果に両方を入れると、演算結果を「グラフ全体の見え方」と読む余地ができる。演算結果は `authorityLimits` に `walk-result-is-not-a-view-of-the-whole-graph` を必ず含める。

## 2. 設計上の判断

### 2.1 投影だけを返し、座標は要求されたときだけ返す

`-layout` を省くと `result.projection` だけを返す。座標は「描く」と決めたときだけ必要であり、常に返すと「座標があるから描かれている」と読まれる。`-layout` を与えたときは `-width` と `-height` を必須にし、既定のキャンバスを勝手に作らない。既定値は誰も選んでいない座標を作ることであり、その座標は次の描画で意味を持たない。

`result.placement.bounds` は要求した値をそのまま返す。`result.placement.projection` は入力の投影であり、**配置が投影を変えていないこと**を呼出し側が JSON だけで確認できる。

### 2.2 不明な図法は引数エラーにする

不明な図法を Workspace の読込み後に判定すると `WORKSPACE_LOAD_FAILED` になり、「Workspace が壊れている」と読まれる。実際は利用者の引数が誤りである。そこで `graphview.ValidFigure` を追加し、**Workspace を読む前に** `INVALID_ARGUMENT`（終了コード 2）で返す。同じ理由で `-layout` の無い `-width`／`-height`、負の `-padding`、位置引数も読込み前に拒否する。

### 2.3 スコープは今は固定する

型付きグラフはすべての subject を一つの scope に置く。`trace` は `-scope` を持つが、`graph` はまだ持たない。固定値を黙って使うと別 Workspace で「何も無い」と読まれるため、**投影が空で未解決がある場合はエラー**にし、空の投影を正常終了として返さない。`-scope` を足すか、`trace` と同じ既定へ寄せるかは未決である（§5）。

### 2.4 読み取り専用であることを結果に書く

`result.projection.authority` は `candidate-read-only`、`authorityLimits` は「受理ではない」「正本ではない」「Loss は図法が表現できないもの」「表示 ID は Inspect の引数ではない」を並べる。演算結果も同じ方針で、「ウォークはグラフ全体の見え方ではない」「受理ではない」「skipした辺は辿れなかったもの」「subject ID は表示名ではない」を並べる。**図が出たこと・辿れたことを受理と読ませない。**

### 2.5 演算の subject は ID から解決し、推測しない

`-from`／`-to` は **subject ID** を受け取り、型付きグラフのノード集合から qualified Key を解決する。`modelref.Key` は kind と ID の両方を持つが、CLI は kind を要求しない（利用者は `sales.order.customer` と言い、`semantic-relation sales.order.customer` とは言わない）。

同じ ID を複数の kind が宣言している場合は**拒否する**。片方を勝手に選ぶと、呼出し側が名指したのとは別の subject を辿ることになる。存在しない ID も `INVALID_ARGUMENT` で返す（`WORKSPACE_LOAD_FAILED` ではない。「Workspace が壊れている」と読ませない）。

## 3. 触った面

CLI にコマンドを一つ足すと、複数の契約面が同時に動く。すべて更新した。

| 面 | 変更 |
| --- | --- |
| `cmd/tei/cli_commands.go` | `acceptedCommands` に `graph` を追加 |
| `cmd/tei/main.go` | フラグ定義（`-figure`／`-layout`／`-width`／`-height`／`-padding`／`-graph-op`／`-from`／`-to`／`-direction`／`-depth`／`-max-depth`／`-max-paths`）と、汎用の封筒分岐より前でのディスパッチ |
| `cmd/tei/cli_graph.go` | コマンド本体（投影と4演算） |
| `cmd/tei/cli_contract.go` | `tei.cli.graph/v0` のカタログ行 |
| `cmd/tei/cli_flag_contract.go` | 許可フラグ・位置引数なし・1値フラグの3表 |
| `plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md` | 契約表の1行 |
| `internal/operations/graph_projection.go` | Workspace からグラフと投影を作る関数（`WorkspaceGraph`／`ProjectWorkspaceGraph`） |
| `internal/graphview/projection.go` | `Figures`／`ValidFigure`／`FigureNames` の公開（図法集合を二重に持たないため） |

**`-operation` ではなく `-graph-op` にした理由。** 共有の FlagSet には `operation-contract` 系が使う `-operation` が既にあり、同じ名前を二度登録すると起動時に panic する。名前を分けることで、既存コマンドの契約を変えずに済む。

## 4. 検証

- `go build ./...`：成功。
- `go test -count=1 -run "TestGraph" ./cmd/tei`：全件成功。次を固定する。
  - 実 Workspace の投影が `tei.cli.graph/v0` の封筒で返り、`authority` が `candidate-read-only`、表示ノードが qualified key と scope を持つこと。
  - `-layout` 無しでは `placement` を返さないこと。
  - `-layout` 有りでは点がノード数と一致し、キャンバス内にあり、`bounds` が要求値であり、**投影指紋が変わらない**こと。
  - 5 図法すべてが到達可能で、`losses` を常に持つこと。
  - 4 演算すべてが実 Workspace で動き、`degrees` が全ノードの次数を qualified key つきで返し、`neighborhood` が誘導部分グラフ（両端点が表示ノード）を返し、`reachable` が循環を名指し、`paths` が反復なしで `truncated` を正しく立てること。
  - 7 通りの引数エラーが終了コード 2・`INVALID_ARGUMENT` で返ること（workspace 無し、figure 無し、未知図法、キャンバス無しの layout、負の padding、位置引数、未知 layout）に加え、演算側の 7 通り（未知演算、root 無し、target 無し、limits 無し、負の depth、未知 direction、存在しない subject）。
  - `FigureNames` と `GraphOperations` が閉じた集合と一致し、宣言した演算がすべて実際に走ること。
- 実測（`reference/workspace`）：5 図法すべてが 81 ノードを表示し、辺と Loss が表のとおり。4 演算も上記のとおり動く。
- `go test -count=1 ./cmd/tei`（契約・発見・ヘルプの既存試験を含む）：`decide`／`decisions` の 2 件を除いて成功。この 2 件は **main の未改変 worktree でも同じく落ちる**ことを確認済み（別セッションの作業中、`jsonContract: "plain"` が未対応）。
- **未確認**：Studio、実ブラウザ、実運用Workspace、複数 scope の Workspace、巨大グラフでの時間・サイズ。

## 5. 次に決めること

1. **`-scope`。** 現状は固定値。`trace` と同じ既定に寄せるか、明示必須にするか。固定のままなら、別 scope の Workspace で誤解を招かないよう §2.3 のエラー文をさらに具体化する。
2. **subject の kind 指定。** 同じ ID を複数の kind が宣言している場合は今は拒否する。`-subject-kind` を足して選べるようにするかは未決。
3. **選択の指定の残り。** 明示ノード集合（`Induced`）は Go パッケージにあり、CLI には出していない。
4. **書込み系。** 編集セッション（[ノードベース編集の二種類の編集](NODE_EDIT_SESSION_LAYOUT_AND_PROPOSAL_SEPARATION_2026-12.md)）の提案を CLI に出すのは別作業。出すなら `sourceWrites: []` と `accepted: false` を封筒でも保つ。
5. **Studio 接続。** `result.placement` を `reference/tei-studio-graph` の入力へ写す変換は未接続。

## 6. この文書が主張しないこと

- 図が出たこと・辿れたことは受理でも正本でもない。表示 ID は Inspect の引数ではない。
- 5 図法が同じ subject 集合を選ぶことは、それぞれの図が意味的に正しいことを意味しない。図法ごとの Loss は「その図法が表現できないもの」であり、モデルの欠落ではない。
- 到達閉包・単純経路の結果は**候補グラフ上の計算**であり、受理済みの依存や業務影響ではない。`truncated: true` は「経路がこれで全部」ではないことを意味する。
- 実測値は `reference/workspace` 一つに対する観測であり、他の Workspace の値ではない。
- CLI に出したのは読み取りのみで、Source の書込み・受理・外部作用は無い。
