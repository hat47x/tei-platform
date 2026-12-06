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

### 2.6 編集は二種類のまま、CLI の結果でも読める形にする

```text
tei graph -edit -placement <doc> -layout-ops <json file>   # 配置の編集
tei graph -edit -placement <doc> -intent    <json file>   # 意味の提案
```

[編集セッションの設計](NODE_EDIT_SESSION_LAYOUT_AND_PROPOSAL_SEPARATION_2026-12.md) が型で分けた区別を、CLI の結果でも読めるようにする。

- **配置の編集**は座標だけを変える。結果に `projectionFingerprintBefore` と `projectionFingerprintAfter` を**両方**載せ、指紋が動いていないことを呼出し側が読めるようにする（コマンドの言葉を信じさせない）。編集後の `placement` も返すので呼出し側が持ち回れる。
- **意味の編集**は提案だけを返す。`sourceWrites` は空配列、`accepted` は `false` のまま JSON 境界を越える。受理フローはここから届かない。
- **ブロックされた提案は終了コード 0 の正常な答え**にする。呼出し側が答えられない問いをした場合、理由が答えであってコマンドの失敗ではない。`changes` は空。
- **JSON 入力はインライン文字列ではなくファイルパス。** 同じ JSON を argv で渡すと shell ごとに引用符の扱いが変わる（このホストでは PowerShell が引用符を落とし、cmd.exe が分割する）。パスなら曖昧さがない。
- 二つのモードは同時に指定できない。片方だけを返す約束を引数で強制する。

**境界で点の被覆を検査する。** `graphedit.Open` は配置と投影の subject 一致を見るが、点がノードを覆っているかは見ない（Go パッケージ内では同時に作られてずれない）。ディスクから読む文書はずれる。`placementCoversProjection` が「点の無い表示ノード」と「表示ノードの無い点」の両方向を拒否する。これを足す前は、切り詰めた placement が exit 0 で通っていた（試験が実際に検出した）。

## 3. 触った面

CLI にコマンドを一つ足すと、複数の契約面が同時に動く。すべて更新した。

| 面 | 変更 |
| --- | --- |
| `cmd/tei/cli_commands.go` | `acceptedCommands` に `graph` を追加 |
| `cmd/tei/main.go` | フラグ定義（`-figure`／`-layout`／`-width`／`-height`／`-padding`／`-graph-op`／`-from`／`-to`／`-direction`／`-depth`（set-aware。名指されたかを運ぶ）／`-max-depth`／`-max-paths`／`-nodes`）と、汎用の封筒分岐より前でのディスパッチ |
| `cmd/tei/cli_graph.go` | コマンド本体（投影と5演算。`induced` は `graphNodeList` で `-nodes` を受ける） |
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
  - 5 演算すべてが実 Workspace で動き、`degrees` が全ノードの次数を qualified key つきで返し、`neighborhood` が誘導部分グラフ（両端点が表示ノード）を返し、`reachable` が循環を名指し、`paths` が反復なしで `truncated` を正しく立てること。`induced` は名指した集合を正しく選び、echo に方向やウォークの根を書かず、`omittedEdges` と `boundary` を返すこと（`TestGraphInducedSelectsExactlyTheNamedSubjects`・`TestGraphInducedRejectsWalkSelectors`・`TestGraphInducedHandlesNodeListEdges`）。
  - 7 通りの引数エラーが終了コード 2・`INVALID_ARGUMENT` で返ること（workspace 無し、figure 無し、未知図法、キャンバス無しの layout、負の padding、位置引数、未知 layout）に加え、演算側の 7 通り（未知演算、root 無し、target 無し、limits 無し、負の depth、未知 direction、存在しない subject）と induced 独自の 5 通り（direction、from、to、明示 depth、nodes 無し）。
  - `FigureNames` と `GraphOperations` が閉じた集合と一致し、宣言した演算がすべて実際に走ること。
- 実測（`reference/workspace`）：5 図法すべてが 81 ノードを表示し、辺と Loss が表のとおり。5 演算も上記のとおり動く（`induced` の実測は §5.3 に記載）。
- `go test -count=1 ./cmd/tei`（契約・発見・ヘルプの既存試験を含む）：`decide`／`decisions` の 2 件を除いて成功。この 2 件は **main の未改変 worktree でも同じく落ちる**ことを確認済み（別セッションの作業中、`jsonContract: "plain"` が未対応）。
- **未確認**：Studio、実ブラウザ、実運用Workspace、複数 scope の Workspace、巨大グラフでの時間・サイズ。

## 5. 次に決めること

1. **`-scope`。** ~~現状は固定値。`trace` と同じ既定に寄せるか、明示必須にするか。固定のままなら、別 scope の Workspace で誤解を招かないよう §2.3 のエラー文をさらに具体化する。~~ **公開した（2026-12-06）。** `tei graph -scope <scope>` を足した。**既定は指定なしで `reference-observation`**（trace が文書化している同じ値）であり、明示必須にはしなかった——初回の図の確認で旗を強制すると、scope が文脈のラベルであることを知らない利用者が止まる。代わりに**応答が `result.scope` を必ず返す**ので、鍵の `scope` 欄を既定と読み違える余地がない。scope は鍵の同一性の一部（`modelref.Key` の欄）であり、派生索引そのものには影響しない（`derivedbridge.FromIndex` は同じ索引を任意の scope で投影する）ため、**別の scope を名指した読み取りは同じ内容を別の鍵で返す**。これは trace の `-scope` の文書化された意味（「関係図を作る際の文脈を識別する値。作業領域名や所属名前空間、受理の状態、認可の範囲を証明しない」）と同じである。`-scope` は Source Index 系コマンドと同じ共有旗を再利用する（共有 FlagSet は同名の二度登録を panic させる）。投影と演算の**両方**が scope を echo し、`WorkspaceGraph`（既定 scope の旧入口）は `WorkspaceGraphWithScope(root, "")` へ寄せた。**実測（`reference/workspace`、2026-12-06）**：旗なしは `scope: reference-observation`、`-scope reference-observation` は同じ指紋、`-scope some-other-scope` は同じ構造を `some-other-scope` の鍵で返す（`ok=true`。空のグラフでもエラーにしない——scope は文脈のラベルであり、内容は変わらないため）。
2. **subject の kind 指定。** ~~同じ ID を複数の kind が宣言している場合は今は拒否する。`-subject-kind` を足して選べるようにするかは未決。~~ **公開した（2026-12-06）。** `tei graph -subject-kind <kind>` を足した。語彙は `trace` と同じ `operations.TraceSubjectKinds`（投影自身の kind 集合であり、2枚目の写しを作らない）。**曖昧な ID に対して名指された kind を1つ選び、名指されなかった種類の宣言は拒否する**——kind が宣言と一致しなければ `SUBJECT_NOT_FOUND`（終了コード2）で、黙って別の subject を辿らない。未知の kind は Workspace を読む前に `INVALID_ARGUMENT`。kind を名指しても ID を名指さない要求も `INVALID_ARGUMENT`（解決の対象が無い）。共有 FlagSet のため `-subject-kind` は trace と同じ登録を再利用し（同じ名前の二度登録は panic する）、graph は読み取り時に解決へ渡すだけである。**実測（`reference/workspace`、2026-12-06）**：`order_entry.recent_orders` は `application-pattern` と `query` の両方で宣言され（`repair_intake` も `application` と `semantic`）、kind 無しは `SUBJECT_AMBIGUOUS`、`-subject-kind query` は query の1ノードへ解決、`sales.order -subject-kind query` は「semantic-data として宣言されており query ではない」で拒否、`not-a-kind` は読込み前の `INVALID_ARGUMENT`。
3. **選択の指定の残り。** ~~明示ノード集合（`Induced`）は Go パッケージにあり、CLI には出していない。~~ **公開した（2026-12-06）。** `tei graph -graph-op induced -nodes <id[,id...]>` として出した。反復もカンマ区切りも受理し、空の項は `INVALID_ARGUMENT` で拒む。各 ID は他の演算の `-from`／`-to` と同じ解決（未知 ID・曖昧 ID は `INVALID_ARGUMENT`、Workspace を読む前に）。**選択は名指した集合そのものであり、方向でも深さでもない**ため、`-direction`・`-from`・`-to`・明示した `-depth` は拒否する（`-depth` は neighborhood の旗で advertised default が 1 であり、flag パッケージは省略と既定を区別しないため、`setStringFlag` の形で「名指されたか」を運び、**明示されたときだけ**「induced は深さを取らない」と答える）。応答は `result.nodes` に呼出し側が名指した ID を**与えた順**で echo し、`result.result` は `modelref.Subgraph`（選択ノード、両端が選択内の辺、`omittedEdges`、`boundary`）。`direction` は echo しない——`Induced` が返す Subgraph の `direction: "both"` は移動の向きではなく membership による構成の結果であり、echo すると「方向で絞った」と読まれる。**実測（`reference/workspace`、2026-12-06）**：`-nodes "sales.order.customer,sales.order"` は選択ノード 2・辺 0（この2つは直接の辺を持たない）・`omittedEdges` 14・`boundary` 2。重複した名指し（`sales.order` を2回）は1ノードへ畳む。未知 ID は `INVALID_ARGUMENT`。
4. **編集の面。** `graph -edit` として公開済み。`-placement`（配置文書）と、`-layout-ops`（配置の操作列）または `-intent`（意味の提案）のファイルパスを取る。**提案は `sourceWrites: []`・`accepted: false` のまま JSON 境界を越え、受理フローへは届かない。** 受理フローとの接続は未実施。
5. **Studio 接続。** ~~`result.placement` を `reference/tei-studio-graph` の入力へ写す変換は未接続。~~ **Host面を接続した（2026-12-07）。** `studiohost.ReadOnly.GraphProjection(workspaceID, figure, layout, width, height)` を足し、`tei graph` と同じ読み取り（`operations.ProjectWorkspaceGraphInScope`＋`graphview.Lay`＋`graphview.RendererInput`）を Studio Host から返せるようにした。応答は投影・配置・`rendererInput`（`reference/tei-studio-graph` の `mountReadonlyGraph` が取る入力形）を運ぶ。未知の図法と canvas 無しの layout は Workspace を読む前に `INVALID_ARGUMENT`。`cmd/tei-studio` の `StudioBridge.GraphProjection` として Wails 面へも公開した。試験は `TestStudioGraphProjection*` 3本（実Workspaceでの投影、配置とrenderer inputの一致、未知図法・canvas無し・allowlist外の拒否）。**実測（2026-12-07）**：実CLIの `tei graph -figure network -layout grid` が返した配置文書を `reference/tei-studio-graph/renderer-bridge.mjs`（部品自身の `normalizeGraph` を通す検査）に渡したところ、**`accepted: true`・81ノード・107辺・全ノードに有限座標**、`nodeFields: [id, label, x, y]`／`edgeFields: [id, source, target]` で、部品が**意味欄（qualified key や判定）を得ていないこと**も実測で確認した。**未確認**：実ブラウザ（WebView2）での描画——これは表示部品と実画面での受入に属する。**diagram の Studio 面の設計判断（2026-12-07、未実装）**：`tei graph -diagram` の対象（文書ドラフト）は Workspace 外のファイルであり、`ReadOnly` は「renderer 制御のファイルシステムパスを受けない」規約を持つため、ドラフトを**パスで**読む入口を Host 面に作らない。整備すべき形は2案で、(a) `ObserveXead` と同じ「workspace root に束縛した正規化済み相対パス」へドラフトの置き場所を限定する案（`sourceindex.NormalizeWorkspacePath` を使う。ドラフトを Workspace 内に置く運用が必要）、(b) ドラフト本文を**文字列として**受け、Host 側で `json.Unmarshal` してから `diagrambridge.DiagramGraph` へ渡す案（パスを一切扱わない。ドラフトのサイズ上限を `XeadObservationInputLimitBytes` と同じ形で設ける）。(b) の方が Host の規約に忠実だが、ドラフトの生成経路（`model document-draft`）がファイルを出力するため、Studio がその出力を読む操作は Bridge 層（`OpenShoDocument` と同じ位置づけ）に置くか、利用者が手で本文を渡す形になる。**どちらも実画面の受入と合わせて決める**ため、このPRでは Host 面へ diagram 入口を作らない。

## 6. この文書が主張しないこと

- 図が出たこと・辿れたことは受理でも正本でもない。表示 ID は Inspect の引数ではない。
- 5 図法が同じ subject 集合を選ぶことは、それぞれの図が意味的に正しいことを意味しない。図法ごとの Loss は「その図法が表現できないもの」であり、モデルの欠落ではない。
- 到達閉包・単純経路の結果は**候補グラフ上の計算**であり、受理済みの依存や業務影響ではない。`truncated: true` は「経路がこれで全部」ではないことを意味する。
- 実測値は `reference/workspace` 一つに対する観測であり、他の Workspace の値ではない。
- CLI に出したのは読み取りのみで、Source の書込み・受理・外部作用は無い。
