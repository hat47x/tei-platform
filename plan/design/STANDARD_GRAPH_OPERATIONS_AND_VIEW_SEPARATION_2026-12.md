# 標準グラフの演算と、意味投影／視覚表現の分離

- **作成**：2026-12-02
- **状態**：**設計と参照実装（`internal/modelref` の graph operations、`internal/graphview`）**。CLI への公開、Studio への接続、製品の図法としての受入は未実施。ここに書く型・schema 識別子は採用済みの製品契約ではない。
- **主な文献・根拠**：TEI 製品要求（[RQ-013](../../requirements/TEI_PRODUCT_REQUIREMENTS.md) の図表体系と標準表現型）、[ノード表現の共通化](DECLARATIVE_COMPOSITION_AND_NODE_SURFACE_CONTRACT_2026-11.md)、[三要素Methodと図法](THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)、[三視点図と cross-reference の投影](THREE_VIEW_DIAGRAM_CROSS_REFERENCE_PROJECTION_2026-11.md)、[トポロジーの横断表現](TOPOLOGY_COMPOSITE_VIEWS_AND_PIPELINE_2026-10.md)。コードは `internal/modelref`（標準グラフと演算）と `internal/graphview`（投影と配置）、表示部品は `reference/tei-studio-graph`。

## 1. 何を足し、何を足していないか

**足したもの。** 標準グラフ（`modelref.Graph`、schema `tei.modelref.v0`）に対する**読み取り専用のグラフ演算**と、そのグラフを**図へ射影する型**である。演算は `Validate`／`Diff`／`Impact`／`Trace` が扱わなかった問い、すなわち「ある対象からどこまで辿れるか」「どの辺が循環を閉じるか」「二つのグラフを合わせると何が衝突するか」に答える。投影は「何を見せるか」と「どこに描くか」を二つの層に分ける。

**足していないもの。** 新しいグラフ正本、第二の Resolver、図の描画エンジン、CLI の公開コマンド、Studio の画面、特定図法の製品採用である。`internal/graphview` は DOM も SVG も持たない。描画は既存の `reference/tei-studio-graph`（読取り専用 SVG）へ**入力形状を変換するところまで**で、接続はまだしていない。

## 2. なぜ二層に分けるか

一つの失敗を防ぐためである。**「この図に描かれていない」を「モデルに存在しない」と読むこと。**

同じ合併症は既にこのリポジトリで個別に記録されている。三要素の図は宣言された crossReference だけを描き、`cross-reference` サブコマンドは宣言が含意する辺を出すため、二つの辺集合は異なる（[#6472](https://github.com/hat47x/tei-platform/issues/6472)）。`realize X with custom go` は二つの索引経路から同じ辺として二度現れ、一度に畳まないと「二つの実装がある」と読まれた（[#4024](https://github.com/hat47x/tei-platform/pull/4024)）。平行辺と自己ループは表と図の往復で取り違えられる（[#6091](https://github.com/hat47x/tei-platform/issues/6091)）。どれも**表現の欠落を意味の欠落として読んだ**結果である。

そこで層を分ける。

```text
Canonical / candidate Graph（modelref.Graph, schema tei.modelref.v0）
        │
        ├─ graph operations  近傍・到達閉包・単純経路・次数・誘導部分グラフ・和結合
        │      （意味は変えない。辿れない辺は理由つきで報告する）
        │
        ├─ Projection        どの Node/Edge を、どの図法で見せるか
        │      ＋ Losses（この図法が表現できないもの）を必ず併記する
        │
        └─ Layout            座標だけを決める。Projection を変更しない
               ＋ 配置できなかったものを Losses として返す
```

**上から下へは一方向である。** Layout は Projection を受け取るが、Projection は Layout を知らない。したがって同じ投影を、グリッドでも階層でも放射でも描ける。座標を持たない表・テキストへも同じ投影から出せる。図法（figure）は「何を主張する図か」であり、配置（layout）は「どう並べるか」であって、両者は独立に選べる。ただし両者が噛み合わない組（例：階層図をグリッドで描く）は描いたうえで Loss として明示する。

**意味モデルと視覚表現の分離は、ID の層でも守る。** 投影が持つ `Node.ID` は、その投影の中だけで意味を持つ表示キーである。`modelref.Key`（scope と kind と ID）から導出するが、`InspectSubject` の引数、Source のパス、権限のトークンではない。呼出し側は `graphview.KeyOf` で qualified Key に戻してから既存 Operation へ渡す。この規約は [Graph 表示部品の Consumer 契約](../../reference/tei-studio-graph/README.md)（表示 ID と qualified Key の対応を Consumer が所有する）と同じであり、[#1124](https://github.com/hat47x/tei-platform/issues/1124) の選択 epoch 設計と衝突しない。

## 3. グラフ演算（`internal/modelref`）

`modelref` に置いた理由は、**辺の同一性と key の順序の定義が既にそこにある**からである。新しいパッケージに演算を置くと、平行辺の比較、evidence を集合として扱う規約、`invalid-source` などの理由語彙を写すことになり、二つの定義が食い違う余地ができる。`internal/modelref/derivedbridge` が既に「modelref の型を読む投影」であるのと同じ位置づけで、演算も modelref の読み取りとして置く。

| 演算 | 入口 | 答える問い |
| --- | --- | --- |
| 近傍 | `Adjacency.Neighborhood(roots, direction, depth)` | 指定した深さまでに何が見えるか |
| 到達閉包 | `Adjacency.ReachableFrom(roots, direction)` | 到達可能な全体と、循環を閉じる成分 |
| 単純経路 | `Adjacency.SimplePaths(from, to, direction, limits)` | 二点を結ぶ反復なしの経路。上限で打ち切ったら申告する |
| 次数 | `Adjacency.Degrees()` | 各ノードの入次数・出次数・自己ループ |
| 誘導部分グラフ | `Adjacency.Induced(keys)` | 指定したノード集合の間の全辺 |
| 和結合 | `Union(graphs...)` | 同じ key の衝突、同じ辺の重複 |

**すべての演算が守る三つの規則。**

1. **辿れない辺は捨てず、理由を付して報告する。** 始点が未宣言・曖昧、終点が未解決、型不一致、版不一致。理由語彙は `TraceRow.Issue` と同じ文字列を使う（`invalid-source`、`ambiguous-source`、`missing-reference`、`ambiguous-reference`、`wrong-kind`、`version-mismatch`、`invalid-reference`）。Trace と walk で「なぜ辿れなかったか」の言い方が違うと、二つの結果を比べられない。
2. **結果は常に正規順序である。** key は `CompareKeys`（scope、kind、ID の順）、辺は `CompareEdges`（始点、終点、関係、evidence 集合）。map の反復順を出力へ漏らさない。同じグラフと同じ要求は同じバイトを返す。
3. **打ち切りは申告する。** 深さ・経路数・ノード数の上限で切った結果は「すべて」ではない。`Truncated` を立て、嘘の完全性を主張しない。

**和結合（`Union`）が衝突を黙って解決しない理由。** 同じ key の宣言が内容まで同じなら一つのノードへ畳むが、名前や版が違えば `conflicting-node` を返し、先の宣言を残す。`Validate` は `duplicate-node-key` を拒否するので、どちらを採るかは呼出し側が選ぶべき判断であり、登録順で決めてよいものではない。scope が違えば同じ kind/ID でも別のノードであり、衝突ではない。

**循環の扱い。** `ReachableFrom` は Tarjan の強連結成分で循環を求め、自己ループも一つの成分として返す。閉包は循環で止まらない。深さ付き近傍は幅優先で、各ノードを一度だけ展開するので循環でも終わる。単純経路は経路内の訪問済み集合で打ち切るので、循環グラフでも有限である。

**指紋。** `GraphFingerprint` は宣言順と evidence の順序に依存しない SHA-256 であり、既存の `traceGraphSnapshotBytes` をそのまま使う。別の正規化を書くと、同じグラフに二つの指紋ができる。これは受理の証拠でも版でもない。

## 4. 投影と配置（`internal/graphview`）

### 4.1 投影

`graphview.Project(Request) (Projection, error)`。schema 識別子は `tei.graphview.v0`。

選択は三つのいずれか一つだけを許す。**根からの近傍**（`Roots`＋`Direction`＋`Depth`）、**明示したノード集合の誘導部分グラフ**（`Keys`）、**全体**（どれも指定しない）。二つ以上を同時に指定した要求は拒否する。二つの選択を併合すると、誰も要求していないグラフができる。

図法（`Figure`）は閉じた集合で、それぞれ**表現できること**が違う。違いを型で持つのは、自由文字列だと「階層図」の名前で非階層の約束を表示できてしまうからである。

| 図法 | 表現できること | 表現できないもの（Loss） |
| --- | --- | --- |
| `network` | ノードとノード間の辺 | 自己ループ、同一の平行辺 |
| `hierarchy` | 各ノードにつき親一つ | 二つ目以降の親（`second-parent`）、自己ループ |
| `matrix` | 一つの関係についてノード×ノードのセル | 他の関係（`relation-not-in-matrix`）、同一セルの平行辺、対角の自己ループ |
| `table` | 一行一ノード | すべての辺（`edge-not-drawable`） |
| `sequence` | 一軸上の順序 | 逆行する辺・分岐（`edge-not-drawable`、`parallel-edge`） |
| `flow`（2026-12-07追加） | 一方向の流れ。分岐と合流は描ける | 同じ2点間を逆向きに流れる2本目の辺（`back-edge`）、自己ループ。忠実な配置は sequence レイアウトだけ（他の layout は `edge-not-drawable` の layout Loss で申告） |
| `state`（2026-12-08追加） | 状態遷移。ノードは状態、辺は関係（イベント）をラベルとする遷移。自己遷移は正当なので描く。同じ2状態の異なるイベントは別遷移として描く | イベントの無い弧（`transition-without-event`）——イベントを名指さない弧は誰も発火できない遷移。同一の状態対＋同一イベントの繰り返し（`parallel-edge`）。忠実な配置は layered レイアウトだけ |
| `map`（2026-12-09追加） | 対象を**宣言された位置**に置く。位置は呼出し側の宣言からだけ来る。自己ループと同一の平行辺は n`network` と同じ扱い | 宣言の無い対象（`position-missing`——geo 配置が名指し、位置を発明しない）。忠実な配置は geo レイアウトだけ（他の layout は `edge-not-drawable` の layout Loss で申告し、その場合は全点が配置される） |
| `time-series`（2026-12-09追加） | 対象を**宣言された時刻**に置く。瞬間は呼出し側が宣言した時計の上からだけ来る。自己ループと同一の平行辺は n`network` と同じ扱い。軸の順序は宣言された時刻順であり、ID 順でも配置順でもない | 宣言の無い対象（`time-missing`——timeline 配置が名指し、瞬間を発明しない）。忠実な配置は timeline レイアウトだけ（他の layout は `edge-not-drawable` の layout Loss で申告し、その場合は全点が配置される） |

**投影の核は `Losses` である。** 「この図法では描けない」を空のリストと区別して返す。`Loss` は閉じた `Code`（`edge-not-drawable`、`second-parent`、`relation-not-in-matrix`、`self-edge`、`parallel-edge`、`unresolvable-edge`、`truncated`、`node-limit`）、対象の位置、短い説明を持つ。**`Losses: []` は「この図法が与えられたものを全部描いた」を意味し、「モデルが完全である」ではない。** その区別を `AuthorityLimits`（`rendering-is-not-acceptance` ほか）と `SkippedEdges`（解決できなかった宣言辺）で重ねて明示する。

**ラベルの短縮は意味を変えない。** 表示幅の都合で `Label` を切ったときは `LabelCut` を立て、`LabelFull` に元の文字列を残す。`Node.Key` は変わらない。表示名と同一性を混ぜない。

### 4.2 配置

`graphview.Lay(LayoutRequest) (Placement, error)`。レイアウトは `grid`、`layered`、`radial`、`sequence`、`geo`、`timeline` の閉じた集合。bounds は有限で、**2^42 を超える canvas は拒否する**（2^42 ちょうどは受理する）。この上限は**実装上の制限であって精度の保証ではない**: 2^42 以上では座標自身の ulp が 0.0009765625 と 3桁契約の 0.0005 を超え、round(v*1000)/1000 の丸め連鎖が加わるため、**丸める layout（grid／sequence）の丸め誤差には bound が無い**（既存の挙動。分数の幅で丸めが端を canvas 幅のわずかに外へ出すのも同じく既存の挙動）。上限は、丸めない geo／timeline の外枠補正が canvas の ulp 以内に収まることと、丸める layout の誤差が大きさと共に伸びることを抑えるために置いたものである。

**`timeline` 配置は宣言された瞬間を描く。** 時計の宣言が必須で、無宣言・空白のみ・非有限な瞬間は配置前に拒否する。**timeline は描画点を丸めない**（geo と同じ理由——丸め連鎖の誤差上限を導けない。決定性は binary64 の決定論で保つ）。適用する変換は宣言最小値を原点とする相対への一様相似に限り、`TimeFit`（clock・scale・origin・offset、未丸めの適用精度）として記録する。逆写像 `at = origin + (pixel - offset) / scale` の誤差は3桁の量子化を含まないが、**復元できる精度は offset・scale・宣言範囲に依存する**。同じ瞬間を宣言した対象は同じ x を共有する（共存は宣言の通り）。宣言の無い対象は `time-missing` を1件ずつ名指して配置しない。

**レイアウトは投影を変更しない。** `Placement.Projection` は受け取った投影の複製であり、テストは全レイアウトでこれが等しいことを固定する。レイアウトが返すのは点（`Point{ID, X, Y}`）だけである。配置できなかったノードがあれば `UnplacedNodes` と `Losses` に出す。要求した最小間隔を満たせない場合は点を黙って動かさず `node-limit` として報告する。**`grid`／`layered`／`radial`／`sequence` は座標を小数第3位へ丸める**（分数の幅で丸めが端を canvas 幅のわずかに外へ出し得るのは既存の挙動である）。同じ入力が同じ点を返す。

**`geo` 配置は描画点を丸めない。** 丸め連鎖 `round(v*1000)/1000` は乗算・整数化・除算のそれぞれで丸め、大きい座標では誤差の上限を導けない（B=3·2^40、v=B+21/2048 で 2/2048 px ずれる反例がある）。そこで geo は**変換の出力を float64 のまま返し**、決定性は binary64 の決定論で保つ。描画点を canvas の外枠 `[0, Width] × [0, Height]` 内に収める補正だけを行い、その幅は canvas の ulp 以内である（上限を超える canvas は拒否済み）。

**`geo` 配置は宣言された座標を描く。** CRS と軸順（`lon-lat`／`lat-lon`）の宣言が必須で、無宣言・空白のみ・非有限な座標は配置前に拒否する。適用する変換は宣言最小値を原点とする相対への一様相似（等比・無回転・無軸交換）に限り、`GeoFit`（scale・origin・offset、未丸めの適用精度）として記録する。逆写像 `declared = origin + (pixel - offset) / scale` の誤差は **3桁の量子化を含まない**が、**復元できる精度は offset・scale・宣言範囲に依存する**: 宣言座標の差が描画空間の ulp を scale 倍した値より小さいとき（offset 50 px の座標系へ 1e-20 の差を宣言するなど）、その差は描画点に残らず、逆写像もそれを戻せない。表現できない変換（微小 span で scale が溢れる場合）は拒否する。

**描画部品への変換は別関数。** `RendererInput(Placement)` は `reference/tei-studio-graph/graph.ts` の `GraphInput`（width、height、nodes の id/label/x/y、edges の id/source/target/label）に合わせる。端点に座標のない辺が一本でもあればエラーで拒否する。**このパッケージは DOM に触らない。** 描画の成否は既存の参照部品と実ブラウザでの確認に属する。

## 5. 決定性と検証

- **単位試験**：`internal/modelref/graphops_test.go` と `internal/graphview/projection_test.go`、`internal/graphview/vocabulary_test.go`。期待はフィクスチャを読んで手で決めた値であり、実装の出力を写したものではない。循環・自己ループ・平行辺・未解決辺・曖昧な根・打ち切りを負例として持つ。
- **固定した性質**：全レイアウトで投影が不変、同一入力が同一の JSON、図法ごとの Loss が実際に発生すること、語彙の文字列が固定であること、`RendererInput` が端点のない辺を拒否すること。
- **リポジトリ検査**：`tools/repository-plan-check` の診断コード・schema 識別子・文字列定数の検査を通した。新しい語彙には試験を付けた。
- **未確認**：Studio 画面、実ブラウザでの描画、三要素モデル以外のスキーマとの対応、`-figure`／`-layout` 以外の入力面（位置・CRS・軸順の CLI フラグは未実装）。実 CLI からの呼出しと実 Workspace のグラフに対する投影は §6.2／§6.3 の実測（`r`reference/workspace`）が記録しており、この節の単体試験の範囲ではない。**単体試験の成功は、図法の意味上の正しさや受理を意味しない。**

## 6. 次に決めること

1. **CLI に出すか。** 出すなら `tei graph` 系の read-only サブコマンドとして、`tei.commands` のカタログ、schema version、引数契約へ載せる。今は Go パッケージとテストだけに留める。CLI の公開面は既存の `trace`／`inspect` と同程度の証拠（実 Workspace、独立 Expected、実表示）を要求するためである。
2. **投影の入力粒度。** ~~現在の `Project` は `modelref.Graph` しか受け取らない。`derivedbridge.Projection` や三要素の `DiagramContent` から同じ型へ落とす変換を誰が所有するかは決めていない。~~ **半分を決めた（2026-12-06）。** `derivedbridge.Projection` は `modelref.Graph` を**欄として既に持つ**ので、変換は不要（`Project` に `proj.Graph` を渡すだけ。`internal/operations` の `WorkspaceGraph` がまさにそれをしている）。三要素の `DiagramContent` については、新設の `internal/modelref/diagrambridge` が所有する（`derivedbridge` と同じ位置づけ——**modelref への読み取り専用の投影**であり、入力を変えない）。`diagrambridge.DiagramGraph(content, scope)` は、ノードをモデル自身の layer（data | function | business）に応じた閉じた kind 集合 `three-element-data`／`three-element-function`／`three-element-business` へ置く。**Workspace 投影の kind を借用しない**——Function を application-pattern として置くと、モデルが宣言していない意味を読ませることになる。したがって trace はこの種を `UNSUPPORTED_SUBJECT_KIND` で拒否する。これは正直な答えである（三要素モデルは Workspace ではない）。未知の layer はノードごとに `unknown-layer:<id>:<layer>` と名指し、両端点が materializeできない辺は `edge-materializes-no-<side>:<edgeID>` と名指して graph に入れない（derivedbridge と同じ「捨てずに名指す」規約）。scope は必須（図はモデルを名指すが文脈を名指さないため、既定を作らない）。**CLI 入口も公開した（2026-12-06、同日）。** `tei graph -diagram <draft.json> -graph-op <op> -scope <s>` として、文書ドラフト（`model document-draft -document-kind three-element-diagram` の出力。CLI封筒の形と素のドラフトの形の両方を受け、封筒が `ok:false` を報告していれば採掘せず拒否する）の最初の diagram occurrence を読み、ウォーク演算をその変換グラフへ答える。`-workspace` とは排他（同時指定は `INVALID_ARGUMENT`）。図法への投影（`-figure`）は**意図的に出していない**——変換グラフの図としての正しさは別の受入であり、まずウォークで内容を読めることを証拠にする段階である。direction 検査は Workspace 経路と同じ `graphDirection` で行う（`-diagram` は `graphOperationAnswer` を直接呼ぶため、検査を入口に置いた）。**実測（`testdata/three-element/order-system` から生成した実ドラフト、2026-12-06）**：`degrees` は9ノード（`three-element-*` のkindつき）、`induced -nodes order,customer` は2ノード、`reachable -from salesDesk -direction outgoing` は4ノード・4辺・非循環。**ドラフトの解析を共有の front に寄せた（2026-12-07）**：`diagrambridge.ParseDiagramDraft(raw []byte)` が CLI封筒の形と素のドラフトの形の両方を受け、`ok:false` の封筒は採掘せず拒否する。CLI はこれを通して読み、Studio がドラフトを文字列として受け取る案（GRAPH_CLI §5.5 の (b) 案）も同じ関数を読むため、**2つの入口が「ドラフトとは何か」について食い違う余地がない**。**残る未決**：CRUD 欄の扱い、図法への投影の受入。
3. **図法の追加。** ~~状態遷移図・時系列・地図などは、それぞれ「表現できないもの」が違う。図法を足すときは Loss の語彙も一緒に足す。~~ **`flow` を足した（2026-12-07）。** 一方向の流れを主張する図法——分岐と合流は描け、同じ2点間を逆向きに流れる2本目の辺は `back-edge` として名指す（先に処理された向きが描かれ、逆向きが Loss になる。辺は正規順序で処理されるため、どちらが先かは宣言順ではなく key 順で決まる）。`sequence` との違いは、sequence が同じ向きの平行辺を `parallel-edge` とする一方、flow は同じペアの**逆向き**を `back-edge` とする点である。忠実な配置は sequence レイアウトだけで、他の layout との組は `edge-not-drawable`（at: layout）の Loss で申告する。実測（`reference/workspace`、2026-12-07）: 81ノード・107辺・Loss 0（参照グラフに逆方向辺は無い）、`-layout sequence` との組は layout mismatch 無し。合成試験で `back-edge` の発火を固定（`TestFlowFigureKeepsBranchesAndNamesBackEdges`）。**状態遷移図は `state` として実装した（2026-12-08）**——状態chartの意味論に合わせ、自己遷移と同一対の異なるイベントを描き、イベントの無い弧を `transition-without-event` として名指す。合成試験は `TestStateFigureDrawsTransitionsAndNamesEventlessArcs`。実測（`reference/workspace`、2026-12-08）: 81ノード107辺Loss 0（空の関係は無い）、`-layout grid` では layout mismatch 1件を申告、`-layout layered` では mismatch 無し。**地図は `map` 図法と `geo` 配置として実装した（2026-12-09）**——地図が主張するのは「対象は宣言された位置にある」ことであり、位置は**呼出し側の宣言からだけ**来る。`geo` 配置は CRS と軸順（`lon-lat`／`lat-lon` の閉集合。EPSG:4326 が緯度先であるような軸順は値・形・表示順から推定しない）の宣言を必須にし、空白のみの CRS・無宣言・非有限な宣言座標は配置前に拒否する。宣言の無い対象は `position-missing` を1件ずつ名指して配置しない（位置を発明しない）。**時系列は `time-series` 図法と `timeline` 配置として実装した（2026-12-09、同日）**——時系列が主張するのは「対象は宣言された時刻にある」ことであり、瞬間は**呼出し側が宣言した時計の上からだけ**来る。`timeline` 配置は時計の宣言を必須にし（無宣言・空白のみ・非有限な瞬間は配置前に拒否。時計は記録して解釈・変換しない——計画時刻と観測時刻の区別は宣言側に属する）、宣言の無い対象は `time-missing` を1件ずつ名指して配置しない。**軸の順序は宣言された時刻順であって、ID 順でも配置順でもない**（ID 順と時刻順を入れ替えた fixture で固定）。同じ瞬間を宣言した対象は同じ x を共有する。geo と同じく**描画点を丸めず**、`TimeFit`（clock・scale・origin・offset）で逆写像 `at = origin + (pixel - offset) / scale` を提供し、その誤差は3桁の量子化を含まないが復元できる精度は offset・scale・宣言範囲に依存する。合成試験は `timeline_layout_test.go` が次を固定する：宣言瞬間の手計算照合、軸順＝宣言時刻順（ID 順と入れ替えた fixture）、共存する対象の共有 x、未宣言対象の名指し、Renderer入力の拒否、無宣言での全件未配置、時計空白・二重瞬間・非有限瞬間の拒否、他layoutとの組の申告、決定性、零 span の中心化、視界外の瞬間の無視、B=3·2^40 の中間点が丸め無しで厳密に戻る反例、微小 span で scale が溢れる場合と分数幅で丸めが端を超える場合の bounds 内収まり、canvas 上限の拒否。加えて全 layout 共通の投影不変試験へ timeline が参加する。**graphedit は timeline 配置の点の移動と Undo/Redo を拒否する（履歴付き復元セッションを含む）**——geo と同じ理由である。**実測（`reference/workspace`、2026-12-09）**: `tei graph -figure time-series` は `network` と同じ81ノード・107辺・Loss 件数（`Figure` は別の値）を返し、`-layout timeline` は時計の未宣言を名指して拒否する——瞬間の入力面は **`-declarations` フラグによる JSON ファイル経路で実装済み**（2026-12-09。clock・instants を JSON で渡す）。実時系列データ・実画面・時計間変換は未実装。適用する変換は**一様相似**（等比・無回転・無軸交換）に限り、**宣言最小値を原点とする相対**で適用して巨大な原点距離での桁落ちを避け、`GeoFit` として記録して逆変換 `declared = origin + (pixel - offset) / scale` を可能にする。**geo は描画点を丸めない**——丸め連鎖 `round(v*1000)/1000` は乗算・整数化・除算のそれぞれで丸め、大きい座標では誤差の上限を導けないためである（B=3·2^40、v=B+21/2048 で 2/2048 px ずれる反例がある）。決定性は binary64 の決定論で保ち、逆写像の誤差は浮動小数点演算の数 ulp のみである。`Scale 0`（未配置）は逆写像の対象外である。2箇所に位置を宣言した入力、表現できない変換（微小 span で scale が溢れる場合）、丸め契約が binary64 で成立しない大きさの canvas（2^42 以上）は拒否する。忠実な組は map＋geo だけである（他の layout との組は layout mismatch を申告し、その場合は全点が配置される）。`graphedit` は geo 配置の点の移動と Undo/Redo を拒否する——履歴を持って JSON から復元したセッションも含め、動かした点で記録した変換が嘘をつくからである。合成試験は `geo_layout_test.go` が次を固定する：宣言位置の手計算照合、未宣言対象の名指し、Renderer入力の拒否、無宣言での全件未配置、CRS（空白を含む）・軸順・二重位置・非有限座標・非有限または丸め不能な canvas の拒否、他layoutとの組の申告、決定性、零 span の中心化、原点から遠い準同一座標と丸めを超える幅が範囲内に留まること、逆写像が浮動小数点誤差のみで宣言値へ戻ること（B=3·2^40 の中間点が丸め無しで厳密に戻る反例を含む）、両軸順で点が不変、視界外の位置の無視。加えて全 layout 共通の投影不変試験へ geo が参加する。**実測（`reference/workspace`、2026-12-09）**: `tei graph -figure map` は `network` と同じ81ノード・107辺・Loss 件数（`Figure` は別の値）を返し、`-layout geo` は CRS の未宣言を名指して拒否する——位置の入力面は **`-declarations` フラグによる JSON ファイル経路で実装済み**（2026-12-09。CRS・軸順・positions を JSON で渡し、subject は scope/kind/id で名指す）。実地図データ・実画面・CRS 間変換は未実装。**時系列の実測（`reference/workspace`、2026-12-09）**: `tei graph -figure time-series` は `network` と同じ81ノード・107辺・Loss 件数（`Figure` は別の値）を返し，`-layout timeline` は時計の未宣言を名指して拒否する——瞬間の入力面は **`-declarations` フラグによる JSON ファイル経路で実装済み**（2026-12-09。clock・instants を JSON で渡す）。実時系列データ・実画面・時計間変換は未実装。**§6.3 が名指した三つの図法（状態遷移・時系列・地図）は、これで全て実装された。**
4. **Studio 接続。** `reference/tei-studio-graph` は座標を Consumer が用意する規約なので、`RendererInput` をそのまま渡せる。実画面での投影の正しさは別の受入である。

### 6.3 Studio の二つのグラフ面（実測・2026-12-12）

Studio には**グラフを描く面が二つあり、まだ繋がっていない**。実測で確かめた。

| 面 | 実装 | 何を運ぶか | 検収 |
| --- | --- | --- | --- |
| Studio Host の投影 | `internal/studiohost` の `GraphProjection(id, figure, layout, width, height)` が `Projection`・`Placement`・`RendererInput` を返す | **figure と layout を含む**。`RendererInput` は配置点から導出される | **検収済み**：`internal/studiohost/renderer_bridge_test.go` が Host の応答を JSON 化し、`rendererInput` を実 TypeScript レンダラへ渡して座標一致を確かめる（#8495） |
| Studio UI の描画 | `reference/tei-studio-workbench/main.ts` が `mountReadonlyGraph` を呼び、`relatedGraph(entries, subject).input` を渡す | **figure も layout も無い**。inspection の対象から作る関連グラフ | UI 側の試験はあるが、**Host の投影を一度も呼ばない**（`GraphProjection` の参照が UI 側に無いことを実測） |

**帰結**：`tei graph` の figure／layout とその配置は Host API としては存在し、その文書が実レンダラに通ることも検収済みだが、**Studio の画面で figure や layout を選ぶ経路は無い**。UI のグラフは inspection 由来で、図法の Loss も配置の Loss も運ばない。

**未実装（Studio/UI 側の受入）**：UI が `GraphProjection` を呼び、figure と layout を選択し、返る `RendererInput` を `mountReadonlyGraph` へ渡す経路。受入は実 Wails／WebView2 の画面で、図法の Loss と配置の Loss が画面に出ることを独立した期待と照合する。判断の主体は Studio／UI（Host 呼び出しと UI 状態の設計）であり、この文書と検収は**契約とレンダラ境界まで**を対象とする。

### 6.4 宣言をどの scope で名指すか（実測・2026-12-12）

宣言（位置・瞬間）は subject を `scope/kind/id` で名指すので、**consumer が読む scope を知らないと宣言が全部 unmatched になる**。二つの入口で scope の扱いが違うことを実測で確かめた。

| 入口 | scope の決め方 | 実測 |
| --- | --- | --- |
| CLI `tei graph -declarations` | `-scope` で指定でき、既定は `default` | `-scope default` → projection の `scope` は `default` |
| Studio Host `GraphProjection`／`GraphProjectionDeclared` | **scope 引数を持たない**。内部で `""` を渡す | `""` → projection の `scope` は **`reference-observation`**（同名 kind/id でも qualified key が変わる） |

**帰結（両入口を同じ文書で使う条件）**：宣言文書の `scope` は、**その consumer の projection が報告する scope と一致させる**。Host は応答の `Projection.Scope` で自分の scope を返すので、宣言を作る側はそれを読んで名指せばよい（CLI は `-scope` で同じ値へ揃える）。この条件を満たすと、同じ文書が CLI と Host で**同じ点を同じ座標に置く**ことを検収した（`cmd/tei/graph_declarations_pair_test.go`、#8597）。

**未実装（Host API の判断）**：Host に scope を渡す口は無い。scope を選べるようにするか（API 追加）、Host の scope を固定のままにするかは **Studio／Host API の Owner** が決める。本検収は「scope を揃えれば同じ絵になる」ことと「Host の scope は応答から読める」ことまでを固定し、API の形は決めていない。

### 6.5 生成 Web にグラフの面は無い（実測・2026-12-12）

図法・配置の成果がどの面に出ているかを、参照の有無で実測した。

| 面 | パッケージ | グラフ参照 | 意味 |
| --- | --- | --- | --- |
| Studio Host | `internal/studiohost` | **あり**（`GraphProjection`／`GraphProjectionDeclared`／`RendererInput`） | 図法・配置・宣言を返す唯一の面 |
| デスクトップ Host | `internal/desktophost` | **0 件** | 図を運ばない |
| サービス Host | `internal/servicehost` | **0 件** | 図を運ばない |
| **生成 Web（`tei target` の画面）** | `internal/targetgen` | **0 件** | 画面は行・Rule・値の表示だけ。図法・配置・Loss を運ばない |

**帰結**：図法・配置の成果は**Studio Host の 1 面だけ**に存在する。生成 Web の画面に図を出す経路は無く、そこには図法の Loss も配置の Loss も現れない。

**未実装（生成側の受入・主体は targetgen／生成 Web の Owner）**：生成 Web に図を出すには、生成時に「どの figure・layout か」「宣言（位置・瞬間・CRS・時計）をどこから読むか」「Loss をどこに表示するか」を決めて、`rendererInput` を画面へ埋め込む必要がある。本検収は**現状の不在**を測っただけで、生成の形は決めていない。決めた時点でこの節を更新する。

### 6.6 Loss 閉集合のうち生成されない 1 種（実測・判断待ち・2026-12-14）

`internal/graphview` は 12 種の Loss コードを**閉集合**として宣言している。12 種のうち 11 種は最小構成で実際に発生させられることを確かめた（`internal/graphview/loss_code_reachability_test.go`）。**残る 1 種 `unresolvable-edge` は、どのコードパスも生成しない。**

**実測**：

| 事実 | 内容 |
| --- | --- |
| 宣言 | `LossUnresolvableEdge LossCode = "unresolvable-edge"`（`projection.go`）。doc コメントは「端点が両方宣言されていない辺」を意味すると書く |
| 生成箇所 | **0 件**（リポジトリ全体で、定数定義・語彙試験・台帳・国勢調査の参照だけ） |
| 実際の扱い | 端点が解決できない辺は **`Projection.SkippedEdges`** に入る。Loss は追加されない |
| 帰結 | 閉集合は「12 種」を主張するが、consumer が観測できるのは 11 種 + `SkippedEdges` |

**判断が要る理由**：閉集合は consumer が読む契約である（CLI の JSON 封筒・レンダラの入力・Studio Host の応答がコード名を持ち運ぶ）。この 1 種を

- **A. 生成する**（未解決辺にも `unresolvable-edge` の Loss を追加する。`SkippedEdges` との二重表現をどう整理するかを決める必要がある）
- **B. 閉集合から外す**（12 → 11 種。既存 consumer が `unresolvable-edge` を名指していないことを確かめたうえで語彙を縮める）

のどちらにするかは**語彙の変更**であり、`internal/graphview` の Loss 語彙の Owner が決める。本検収はどちらも実装していない。

**判断が下りたときに落ちる検査**：`TestTheLossClosedSetIsAccountedFor` が `unresolvable-edge` を「生成されない 1 種」として台帳に持ち、**生成が始まったら失敗する**（台帳の更新を強制する）。語彙を 11 種へ縮める場合は、閉集合を列挙している 3 か所（`internal/graphview/vocabulary_test.go`・`cmd/tei/graph_combinations_test.go`・`cmd/tei/graph_loss_census_test.go`）と台帳を同じ変更で直す。


## 7. この文書が主張しないこと

- ここで定めた型・schema 識別子・図法は**採用済みの製品契約ではない**。CLI、Studio、Plugin、生成物のどこにも接続していない。
- 投影が完全でも、元のグラフがモデルのすべてを含むとは主張しない。`Losses: []` は図法に対する主張であり、モデルに対する主張ではない。
- 単純経路・閉包の結果は**候補グラフ上の計算**であり、受理済みの依存や業務影響ではない。
- 図の表示は受理ではなく、表示 ID は正本の識別子ではない。
