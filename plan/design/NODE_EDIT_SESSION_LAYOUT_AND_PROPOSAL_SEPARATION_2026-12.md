# ノードベース編集の二種類の編集と、意味を書かない編集セッション

- **作成**：2026-12-02
- **状態**：**設計と参照実装（`internal/graphedit`）**。Studio・CLI・実ブラウザへの接続、Source への書込み、Shared Acceptance への接続は未実施。ここに書く型・schema 識別子は採用済みの製品契約ではない。
- **正本との関係**：この文書は「ノードベース編集をどう二種類に分けるか」を扱う。編集の受入条件と権限は既存の [Shared Acceptance](../../docs/architecture.md) と [ADR-0022](../adr/0022-ai-proposal-canonical-acceptance-boundary.md) が持ち、ここでは置き換えない。図法と投影の意味は [標準グラフの演算と投影の分離](STANDARD_GRAPH_OPERATIONS_AND_VIEW_SEPARATION_2026-12.md) が持つ。
- **根拠**：三要素Methodの編集契約（[§編集Intent](THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md) の「move/resize/route/filter/slide は Layout/Presentation の編集であり Semantic Change ではない」「編集Intentには origin diagram/occurrence、Qualified targets、操作種別、base Semantic revision/Set、projection fingerprint、意図を含める」）、[T03 Graph非可逆編集](THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)、[#2497](https://github.com/hat47x/tei-platform/issues/2497)（構造保存写像と編集逆写像）、[#5847](https://github.com/hat47x/tei-platform/issues/5847)（専門家が編集できる範囲）、[#1124](https://github.com/hat47x/tei-platform/issues/1124)。コードは `internal/graphedit`、`internal/graphview`、`internal/modelref`。

## 1. なぜ「二種類」に分けるか

ノードベースの編集画面は、**置き場所を変える操作**と**意味を変える操作**が同じジェスチャーで起きる。ノードをドラッグするのは普通ただの配置変更だが、線を引き直すのは関係の変更でありうる。この二つを一つの「変更」として扱うと、次の失敗が起きる。

- **配置の変更が受理を要求する。** ノードを動かしただけで「モデルが変わった」と扱われ、受理フローを通す必要が生じる。逆に、受理を通さない経路があると、意味の変更が配置の変更に紛れて通る。
- **図の上の一本の線が、複数の宣言の代表になる。** 三要素の設計は T03 として、複合 RelationKey を一本の線として表示し、その線の消去・付替えから原 Source の逆写像を一意と推定してはならないと定めている。図の操作をそのまま Source の変更にしてはならない。
- **古い図への操作が、新しい意味に適用される。** 投影を作り直した後に、前の投影で選んだノードへの操作が届くと、別の Subject を編集する。

そこで `internal/graphedit` は、**型で**二つを分ける。`ApplyLayout` は配置だけを変え、提案を返さない。`Propose` は提案だけを返し、セッションを変えない。**意味の変更を適用する入口をこのパッケージに作らない。**

```text
modelref.Graph            意味（候補。受理ではない）
      ↓
graphview.Projection      何を見せるか（＋Losses）
      ↓
graphview.Placement       どこに描くか（座標のみ）
      ↓
graphedit.Session         人が何を変えたか
      ├─ ApplyLayout  → 座標だけ。意味は変えない。Undo/Redo はここだけ。
      └─ Propose      → Proposal。sourceWrites=[]、accepted=false。適用しない。
```

## 2. 編集セッション（`internal/graphedit`）

### 2.1 セッションの同一性

`Session` は一つのスナップショットに結び付く。`Snapshot` は **グラフ指紋**と**投影指紋**の二つを持つ。

| 指紋 | 何を指すか | 変わると何が起きるか |
| --- | --- | --- |
| `GraphFingerprint` | 元の `modelref.Graph` の内容（`modelref.GraphFingerprint`） | 意味が変わりうる。提案を拒否する |
| `ProjectionFingerprint` | 図法・表示ノード（qualified Key つき）・辺・Loss | 同じグラフの見せ方が変わった。提案を拒否する |

**座標は投影指紋に含めない。** ノードを動かしても「何を見せているか」は変わらないからである。これは「配置の変更は意味の変更ではない」という契約を、指紋の定義そのもので固定している。`graphview.EqualProjection` が同じ比較を提供し、セッションと描画側が「同じ見え方」の定義を二つ持たない。

`Open` は配置が投影に属することを検査する。**別のグラフから配置された点、投影に無いノードを指す点は拒否する。** 表示 ID はその投影の中でしか意味を持たないので、取り違えた点は別の Subject を動かすことになる。

### 2.2 配置の編集（`ApplyLayout`）

閉じた操作集合：`move`、`nudge`、`align-left`、`distribute-evenly`。どれも座標だけを変える。

- **一括適用は原子的である。** 途中の操作が不正なら、それ以前の操作も含めて何も変えない。半適用の状態を作らない。
- **描画領域の外へ出す操作は拒否する。** 次の描画で消える点を黙って作らない。
- **Undo/Redo は配置だけを対象にする。** 意味の変更はこのスタックに入らない。したがって「Undo したのに Source が戻らない」という混乱が起きない。

### 2.3 意味の編集（`Propose`）

`Intent` は設計契約の要求する項目を持つ：操作種別、origin、**qualified Key**（表示 ID ではない）、関係名または表示名、意図の説明。`Proposal` は次を必ず持つ。

| 欄 | 値 | なぜ欄として存在するか |
| --- | --- | --- |
| `sourceWrites` | 常に空配列 | 「書いていない」ことを読者が確認できる。欄の不在から推測させない |
| `accepted` | 常に `false` | 受理は既存の Shared Acceptance が行う。ここで真になる経路は無い |
| `base` | スナップショット | どの版に対して作られた提案かを後から照合できる |
| `blocked` | 拒否理由（あれば） | 提案できない理由を、空の変更リストと区別する |

**拒否する場合。** origin が表示に無い、`From` が表示されている Subject と一致しない、名前が空、両端点が表示されていない、自己辺、関係名が空、未知の操作、そして**セッションが stale**。いずれも変更リストを空にして理由を返す。推測して補わない。

**提案は履歴に残る。** 残すことは受理ではない。呼出し側は `Proposal` を既存の受理フローへ渡す。このパッケージは Source も Workspace も読まないし書かない。

## 3. 何を実装し、何を実装していないか

**実装したもの。** セッション、二種類の編集、指紋、stale 判定、原子的な配置適用、配置 Undo/Redo、提案と拒否理由、`graphview` への深いコピーと `EqualProjection`（配置が投影のスライスを共有して呼出し側の投影を壊す穴を塞ぐため）。

**実装していないもの。** 画面、ジェスチャー、ドラッグの当たり判定、キーボード操作、複数選択、Source への書込み、受理フローとの接続、AI による提案の生成、`derivedbridge.Projection` や三要素 `DiagramContent` からの変換。

## 4. 検証

- **単位試験**（`internal/graphedit/session_test.go`）：期待はフィクスチャを読んで手で決めた値。
  - 配置の編集が投影と投影指紋を変えないこと。
  - 拒否された一括適用が何も変えないこと（不正な操作より前の操作も含む）。
  - 領域外の座標、未知の操作の拒否。
  - Undo/Redo が配置だけを戻すこと、新しい編集が Redo を捨てること。
  - 意味の編集が提案を返し、投影・配置・Undo スタックのいずれも変えないこと。
  - 8 通りの拒否理由がそれぞれ実際に返ること。
  - stale なセッションが提案を拒否し、配置の編集は許すこと。
  - 同じ意味を配置し直しただけでは stale にならないこと、図法を変えると stale になること。
  - 提案の JSON が同じ入力で同じバイトになること。
- **リポジトリ検査**：`tools/repository-plan-check` の診断コード・schema 識別子・文字列定数の検査を通した。
- **未確認**：実ブラウザ、Studio、CLI、実 Workspace、実 Source への書込み、受理フローとの接続。**単体試験の成功は、編集の意味上の正しさや受理を意味しない。**

## 5. 次に決めること

1. **受理フローとの接続。** `Proposal` を既存の Change Plan 形式へどう写すか。誰が `Proposal` を受理候補へ変換するかは未定。
2. **複合 Relation の非可逆性（T03）。** ~~一本の線が複数の宣言を代表する場合、その線への操作は提案にできない。この判定を `Propose` に足すか、呼出し側に置くかは未決。~~ **決めて実装した（2026-12-06）。** 判定は `Propose` に置く。**投影が本数を運び、編集が拒否する**という役割分担である。(1) `graphview.Edge` に `declarationCount` を足した——元の `modelref.Edge` が持つ evidence の件数を写す（evidence 無しのグラフは0。evidence は集合であり、2件以上は「この線が複数の宣言を代表する」ことを意味する）。投影は「何を見せるか」の層なので、**見せる情報を増やすだけで意味は変えない**。(2) `graphedit.Propose` は `remove-edge` の対象が `declarationCount > 1` の線なら `composite-edge-represents-several-declarations` で拒否する——その線の除去は「全宣言の除去」にしか読めず、図からは編集者がどの宣言を意図したか分からないため、推定して補わない（T03 の「原 Source の逆写像を一意と推定してはならない」）。拒否は `blocked` に理由を入れて `changes` を空にする、このパッケージの通常の拒否の形である。単一宣言の線の提案は変わらず受け、セッションも変更しない。試験は `TestProjectionCarriesTheDeclarationCountOfACompositeLine`（graphview）と `TestRemoveEdgeRefusesACompositeLine`（graphedit）。**未確認**：`add-edge` を複合線と同じ両端点へ提案する場合の扱い（現在は拒否していない。追加は既存宣言の上に新宣言を足す操作であり、非可逆性の問題は除去と逆向きである）。
3. **複数選択と一括編集。** 現在の操作は一つずつである。
4. **AI 提案。** AI の提案も `Intent` と `Proposal` を通すべきだが、生成側は未実装。
5. **CLI・Studio への公開。** 編集セッションをどこまで公開するかは、実画面での受入と合わせて決める。

## 6. この文書が主張しないこと

- ここで定めた型・schema 識別子は**採用済みの製品契約ではない**。
- 配置の編集が「無害」であることは、配置が意味に影響しないという設計上の主張であり、実画面での使い勝手や誤操作の安全性を検証した結果ではない。
- 提案が正しい変更計画であることは検証していない。提案は候補であり、受理されていない。
- 図の上の操作から Source の変更を導く経路は作っていない。T03 の非可逆性は未解決のままである。
