# 設計情報の並行編集：三方向マージと共同編集の設計

- 状態：**設計と実装の一角。** 意味的差分（`diff`）と三方向マージ（`merge`）は main に統合済み。変更履歴（`history`）、書き込み前の変更意図の重なり（`claims`）、複数レビューの集約（`review-aggregate`）も **2026-12-06 時点で main に乗っている**（[#6785](https://github.com/hat47x/tei-platform/pull/6785)・[#6807](https://github.com/hat47x/tei-platform/pull/6807) は unmerged で closed。実装は別の PR で main に入った）。並行編集の**書き込み**はまだ一部で、下の「まだ無いもの」に分けて書く。
- 更新日：2026-12-06
- 対象Issue：[#2505](https://github.com/hat47x/tei-platform/issues/2505)（版間の意味対応と多粒度Coverage）、[#4558](https://github.com/hat47x/tei-platform/issues/4558)（編集の現在資格）、[#4533](https://github.com/hat47x/tei-platform/issues/4533)（逆編集の安全性）、[#5859](https://github.com/hat47x/tei-platform/issues/5859)（同一文書の複数ビューと未保存編集）、[#1124](https://github.com/hat47x/tei-platform/issues/1124)（Modeler）
- 関連設計：[`HUMAN_AI_COLLABORATIVE_STUDIO_UX_2026-11.md`](../design/HUMAN_AI_COLLABORATIVE_STUDIO_UX_2026-11.md)、[`THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md`](../design/THREE_ELEMENT_METHOD_DIAGRAM_CONTRACT_2026-10.md)、[`CLI_JSON_OUTPUT_CONTRACT_2026-10.md`](../design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md)

## 1. 何を解くか

人間と複数のAIが同じ設計情報を並行して編集するとき、次の六つは別の問いである。混ぜると、片方の答えを他方の根拠に使ってしまう。

| 問い | 正本 | 今の状態 |
| --- | --- | --- |
| 二つのモデルの**意味上の差**は何か | `threeelement.DiffModels`（`tei three-element diff`） | 動く（読取り専用・合成試験のみ。実Source編集との接続は未実装） |
| 二つの並行編集を**一緒にできるか** | `threeelement.MergeModels`（`tei three-element merge`） | 動く（合成モデル文書のみ）。**2026-12-06: 提案は依拠した三版を `revisions` として持ち、`tei three-element merge-currentness` がその版を現在の三文書と照合する（`current`／`stale`と動いた側）** |
| ある要素の**変更履歴**は何か | `threeelement.BuildHistory`（`tei three-element history`）と Source Index の版・再照合 | 一部（版の列から識別子ごとの履歴を作る経路は main に実装済み。**履歴の保存・列挙は未実装**） |
| 誰の編集が**現在の書き込み資格**を持つか | [#4558](https://github.com/hat47x/tei-platform/issues/4558)、`source_accept_lock.go`の協調ロック | 一部（協調するAccept間だけ。協調しないWriterの検出は保証しない）。**2026-12-06: マージ提案の「どの版の上に立つか」判定は `QualifyMergeProposal` として用意した（版が動けば提案は stale と答える。書き込み資格そのものは別問題）** |
| 複数のAI／人間の**レビュー**をどう集約するか | `threeelement.AggregateReviews`（`tei three-element review-aggregate`）と既存Acceptance | 一部（マージの競合識別子に対する集約は main に実装済み。**誰がレビューできるかの権限と、集約結果の適用は未実装**） |
| どの版から**次の成果物**を作るか | Build Intent／`tei.authoring/v1`、Stage1→Stage2 | 一部（版の識別はある。並行編集の統合後の版を入力にする経路は未検証） |

本設計は、上の表の上二段（差分とマージ）を同じ語彙・同じ独立Expectedの規律で揃え、残り四段への接続点を名指す。新しいHost、Task Registry、Meaning Store、Approval Engine、Agent Loopは作らない。

## 2. 三方向マージの規則（実装済み）

`tei three-element merge -base <祖先> -ours <こちら> -theirs <あちら>` は、三つのモデル文書を要素の安定した識別子（`data`・`function`・`business`・`cross-reference`・`crud`の各カテゴリの`id`）で比較する。この還元は差分と同じで、重複識別子は隠さず`ambiguousIdentities`に報告する。

| base | ours | theirs | 結果 |
| --- | --- | --- | --- |
| 同じ | A | A | `unchanged`（何もしない） |
| X | A | A | `both-identical`（一度だけ適用） |
| X | A | X | `ours-only`（Aを適用） |
| X | X | A | `theirs-only`（Aを適用） |
| 無し | A | 無し | `ours-only`（追加） |
| 無し | 無し | A | `theirs-only`（追加） |
| 有り | 無し | 有り | `ours-only`（削除を適用） |
| 有り | 有り | 無し | `theirs-only`（削除を適用） |
| 無し | A | B（A≠B） | **`add-add`** 競合。どちらも適用しない |
| 有り | A | B（A≠B、どちらもbaseと違う） | **`modify-modify`** 競合。どちらも適用しない |
| 有り | 無し | B（B≠base） | **`delete-modify`** 競合。保持も削除もしない |
| 同じIDを同一側が2回宣言 | — | — | **`duplicate-identity`** 競合。どの宣言への変更か決められない |

- 競合した識別子は`merged`から**除く**。`merged`に両方の値を混ぜたり、片方を黙って選んだりしない。
- `status`は`clean`か`conflicted`の2値。`ok`は「マージ案を作った」ことだけを言い（`okScope: merge-proposed-only`）、両側の一致もOwnerの意味受理も言わない。
- ヘッダ（`modelId`・`name`・`description`）は`model`カテゴリの識別子として同じ規則で扱う。ただしヘッダには「無い」状態が無いので、競合時は`ours`の値を残したうえで`conflicts`に両方の値を載せ、「合意ではない」ことを`detail`に書く。
- 並び順は識別子の辞書順で固定する。同じ三文書からは同じ結果バイト列になる（`TestMergeIsDeterministic`）。

独立Expected：`internal/threeelement/merge_test.go`（規則の各行）と`cmd/tei/cli_three_element_merge_test.go`（CLIの応答・`okScope`・引数拒否・競合の非解決）。期待値は規則の意味から手で書き、実装の出力から取っていない。

## 3. 変更履歴・版管理との接続点

現行の版は「同じSourceバイト列・同じ位置なら同じ版」という`sourceindex.Revision`で識別する。これは**版の同一性**であって、**変更の履歴**ではない。`A→B→A`と`A→A`は同じ版に戻るが、同じ履歴ではない（`org_headless_characterization_test.go`がこの区別を固定している）。

変更履歴を足すときの境界：

- 履歴はSourceの版の列ではなく、**意味要素の識別子ごとの出来事の列**として持つ。`diff`と`merge`が読む識別子をそのまま使う。
- 一つの版の`merged`は提案であり、履歴に書くのは提案ではなく**受理された版**だけにする。提案を履歴に混ぜると、誰も採用していない値が「あった変更」になる。
- 履歴の各項目は、その時点の`ModelFingerprint`と、どの識別子がどの規則（union・override・manual）で決まったかを持つ。**マージ結果の`resolutions`がそのまま記録の材料になる。**

### 3.1 提案が依拠した版の記録（2026-12-06 実装）

版の話は、正本のSourceの版（三要素分析モデルなら`ModelFingerprint`）と、**編集が依拠した版**の二つに分かれる。今まで目立っていなかったのは後者だった。

- `merge`の応答は`revisions`（`side`・`modelId`・`fingerprint`）を持つ。**提案は自分がどの三版から計算されたかを名指す。** これが無いと、提案を保存した後の読み手は、その提案が今どのファイルの上に立つか、判断する材料が無かった。
- `threeelement.QualifyMergeProposal(proposal, base, ours, theirs)` は、その記録を現在の三文書と照合し、`current`／`stale`と**動いた側**（`base`／`ours`／`theirs`）を返す。読取専用で、入力も提案も変えない。CLI からは `tei three-element merge-currentness -proposal <merge.json> -base <base.json> -ours <ours.json> -theirs <theirs.json>` で問える（保存した提案は CLI封筒でも素の `MergeResult` でも読める）。
- 版を記録しない提案は**判定を拒否**する。三版が揃わないまま「動いたと言えない」は、動いた側を当てにいくことになるため。
- この判定が**言わない**こと（`authorityLimits`に書いてある）：現在であることは受理でも意味受理でもなく、`stale`は解決ではなく「新しい祖先でマージし直す」こと、同一の指紋は同一の構造内容であって同一の意味ではないこと、**版を記録しないWriterはここでは検出できない**こと（#4558の境界）。

### 3.2 再照合との対応づけ（2026-12-06 実装）
`documentdraft`の再照合は「記録したDraftの前提が今もRealityか」を答える。三要素分析図のDraftは**二つの指紋**を記録する。

| 指紋 | 見ているもの | 動いたとき |
| --- | --- | --- |
| `modelFingerprint` | モデルの**構造**（要素・属性・関係・CRUD） | 図の内容が変わる。`merged` の意味が変わる |
| `sourceFingerprint` | モデル**ファイルのバイト** | 構造が同じでもファイルが別物になった |

マージ提案の現在資格（`merge-currentness`）が使うのは**構造の指紋だけ**である。だから二つの検査は答えが食い違うことがある。

- 構造が変わった（要素名を変えた）: 再照合は `modelFingerprint` の差で stale、提案の現在資格も `stale`（動いた側を名指す）。**両者が一致する。**
- バイトだけ変わった（整形だけ変えた）: 再照合は `sourceFingerprint` の差で stale、提案の現在資格は **`current` のまま**。構造が同じなら、提案が依拠した意味構造は動いていない。

**この差を「同じ検査」に読み替えてはいけない。** 提案の `current` は「ファイルが動いていない」ではない（バイトは動いている可能性がある）。再照合の `stale` は「意味が変わった」ではない（構造は変わっていない可能性がある）。この区別は `internal/documentdraft/three_element_currentness_test.go` が固定する（一致する局面と食い違う局面の両方）。

**まだ無いもの**: なし（次節の手順が入口を固定した）。

### 3.3 提案を新しい祖先で作り直す手順（2026-12-06 実装）

stale判定の後の**手順**は、新しい関数を要らない。既存の `MergeModels` と `QualifyMergeProposal` の組合せで閉じる（`internal/threeelement/remerge_scenario_test.go` が固定する）。

1. `merge-currentness` が提案を `stale` と答え、動いた側（`movedSides`）を名指す。
2. 呼び手は**現在の三文書**（動いた祖先と、actorsが保持している二つの側）で再マージする: `MergeModels(movedBase, ours, theirs)`。
3. 新しい提案を再判定する: `QualifyMergeProposal(remerged, movedBase, ours, theirs)` → `current`。
4. **古い提案は古い祖先を指したまま残る。** 手順が古い提案を書き換えることはなく、指紋（`revisions`）で区別できる。監査で「どの祖先に基づく提案だったか」を辿れる。

- **両側が動いても手順は同じ**（各actorが後から仕事を足しただけかもしれないから）。三つの現在の文書で再マージし、再判定する。
- 競合の形は保たれる: 両側が変えた識別子は再マージ後も競合のまま、`conflicts[].base` は**動いた祖先の値**を載せる。レビュワーは「新しい祖先が何と言っているか」を見る。

## 4. 共同編集・レビューとの接続点

並行編集を「同時に書ける」と「安全に統合できる」は別である。本設計が言えるのは後者のうち**意味要素の三方向マージ**までである。

- **書き込み**：`merge`はファイルを書かない。`merged`を正本へ書くには既存のAcceptance／Writer資格（協調ロック・指紋照合・Owner受理）を通る必要がある。`merge`の`AuthorityLimits`がその境界を表明する。
- **レビュー**：`conflicts`はレビューに必要な最小情報（カテゴリ・識別子・種別・base/ours/theirsの値・決めなかったこと）を持つ。複数のAI／人間のレビューを集約する仕組みは未実装で、既存の`reacandidate.ReviewPacket`とAcceptanceへどう接続するかは別Issueで決める。
- **現在資格**：`merge`は「どの版の上での編集か」を`baseId`・`oursId`・`theirsId`で名指すが、その版が現在も有効かは判定しない。#4558の現在資格（主張ごとの束縛）と組み合わせて初めて「古い版を混ぜていない」と言える。

### 4.1 書き込み側と意味側を一つにつなぐ合成試験（2026-12-06 実装）

`tools/sharedacceptance/parallel_editing_test.go` が、並行編集の二つの境界を**一つのシナリオ**でつなぐ。二人が同じ識別子を変える、という状況を両側で見て、**書き込み側の競合が拒否されること**と**意味側が解決せずに報告すること**が同時に成立することを固定する。

| 局面 | 書き込み側（`tools/sharedacceptance`） | 意味側（`internal/threeelement`） |
| --- | --- | --- |
| 同じ識別子を二人で変える | 協調ロックは**create-only**で、保持中の書き込みは `SOURCE_ACCEPT_BUSY` で拒否され、Sourceは変わらない | `claims`は重なりを**報告**する（`same-identity`）。解決はしない |
| 統合 | ロック解放後の書き込みは通る | `merge`は提案を返し、競合した識別子は `merged` から**除かれる**（当てにしない） |
| レビュー | 受理は既存のAcceptance契約のまま | `review-aggregate`は回答を**集計**する。未レビューは同意ではなく、分裂は選択にならない |
| 版が動いた | 別の版の上の書き込みは拒否される | `merge-currentness`は提案を `stale` と答え、動いた側を名指す |

**2026-12-07（追補）: 書き込み前のclaimが名指すactorは、受理されたDecisionの`Origin.Actor`として書き込み側が記録する名前と同じである**（`TestClaimActorsMatchTheCandidateOriginsTheWriteSideRecords`）。重なりの報告が読み手に見せる名前と、受理記録が残す名前がずれない。claimもOriginも検証されず、どちらも書込みを許可しない。

**この試験が言わないこと**：三要素分析モデルとWorkspaceのSourceは別の対象である（この試験は一つのシナリオで両方の境界を動かしただけで、三要素モデルがWorkspaceにあるとは主張しない）。`claims`は宣言であり、**これを参照しないWriterは排除されない**（拒否するのは協調ロックで、協調するactorsどうしに限る）。**意味受理は無い**（意味側は提案と報告、書き込み側は既存Acceptance契約の範囲）。

### 4.2 レビュー集約を候補案へ書く（2026-12-06 実装）

`review-aggregate` は「レビューたちが何を言ったか」を**集計**する。合意した答え（`unanimous-keep-ours`／`unanimous-keep-theirs`／`unanimous-omit`）は、その識別子のどちらの宣言を取るかを実質的に述べている。`threeelement.ResolveReviews` はその答えを**候補モデル**へ書く。

| 集約の答え | 結果 | 根拠 |
| --- | --- | --- |
| `unanimous-keep-ours` | 我々の側の宣言を候補モデルへ入れる | 値は**競合の要約ではなく、その側のモデル**から取る（要約から要素は作れない） |
| `unanimous-keep-theirs` | 彼らの側の宣言を入れる | 同上 |
| `unanimous-omit` | 入れない（競合は「未解決」ではなく「閉じられた」と記録） | マージ案は既にその識別子を除いている |
| `split`／`deferred`／`unreviewed` | **開いたまま**（候補モデルに含めない） | 合意ではない |
| 集約が触れていない識別子 | **開いたまま** | 誰もレビューしていない識別子を閉じない |
| 採る側が同じ識別子を2回宣言 | **開いたまま**（`the-side-declares-it-more-than-once`） | どちらの宣言への変更か決められない |

**この関数も提案であり、書き込みではない**（`authorityLimits`に書いてある）。Ownerの意味受理は無く、正本への適用は既存Acceptance／Writer資格の領域。

**まだ無いもの**: この候補案を既存Acceptanceの入力へ写す経路（候補の`baseModelRevision`・`Evidence`・`Delta`との対応づけを含む）。**CLIには2026-12-06に公開済み**: `tei three-element review-resolve -merge <merge.json> -ours <ours.json> -theirs <theirs.json> [-review <review.json> ...]`。**写像の設計とOwner判断は §4.3 に記した（2026-12-09）。**

### 4.3 解決済み候補を受理入力へ写すときの問いとOwner判断（2026-12-09）

`ResolveReviews` が返す `resolved`（三要素分析モデル）と、受理境界が読む `Candidate`（`baseModelRevision`＋`Evidence`＋`Delta`）は**別の型**であり、直接の代入は成立しない。写しを作る前に決めるべき問いを、決めずに名指した。

| 問い | なぜ自明でないか |
| --- | --- |
| `resolved` のどこを見て `Delta` を作るか | モデル全体は差分ではない。受理に必要なのは**識別子ごとの意味差分**で、差分の取り方（誰の宣言と誰の宣言を比べるか）を選ばないと作れない。競合を閉じた識別子と、マージが無競合で適用した識別子で、根拠となる側が違う |
| `baseModelRevision` に何を書くか | 受理境界はworkspaceのrevisionを要求する（§4.5の版空間）。分析モデルの指紋を書いても受理は通らない。**「どのworkspace版をこの提案の土台と見なすか」の宣言が無いと書けない** |
| `Evidence` に何を添えるか | レビューの合意は**三側のモデル文書とレビュー文書**に由来する。Evidenceの型は既存の`subjectKind`＋Source位置かArtifactのどちらかであり、レビュー文書を直接運べる形ではない |
| `Origin` は誰にするか | claimのactor（#7437で結んだ名前）をそのまま写せる。ただしOriginは来歴であって権限ではない |

**写像を最も強く制約する事実**：受理境界の `Operation` は**14種類**しかない（`add-validation`・`add-data`・`add-relation`・`add-candidate-key`・`add-functional-dependency`・`remove-candidate-key`・`remove-functional-dependency`・`add-application`・`add-reference-pattern`・`add-environment-binding`・`add-application-validation-use`・`set-symbol`・`set-attribute-type`・`set-attribute-required`）。だから **`Function`・`Business`・`CRUD`・相互参照の変更と、`Data` の削除は `Delta` に表せない**。表せない差分を黙って落とすと、合意した変更の一部だけが受理されうる。

**Owner判断（2026-12-09）**:

| 問い | 判断 |
| --- | --- |
| ① `Delta` | **`base` と `resolved` を識別子ごとに比べて作る**。`Operation` で表せない差分が1件でもあれば**候補を作らず**、表せない識別子を理由つきで返す。部分的な候補を作ると、合意した変更の一部だけが受理されうるため |
| ② `baseModelRevision` | **呼び手が明示する宣言を必須にする**（workspace版・baseモデルの指紋・namespace）。写す側は版を推測しない。baseの指紋だけは提案と照合し、対応そのものは「**検証されない宣言**」として記録に残す |
| ③ `Evidence` | **既存の artifact 形を使い、種類を1つ足す**（`three-element-review-resolution`）。中身は三版・集約結果・適用一覧。レビュー文書はworkspaceのsourceではないので、Source位置の形は使わない |

**今できること**: 台帳の提案は `revisions` を持つので、「どの三文書の上の提案か」は `merge-currentness` で検証できる（§4.4追補）。**2026-12-09（実装）: 判断①②③に沿った写す関数 `sharedacceptance.MapResolutionToCandidate` を実装した。** `base` と `resolved` を識別子ごとに比べ、追加Data（placement宣言つき・identifier形のsymbol・属性型完備・構造なし）と同一segment内の改名だけを `add-data`／`set-symbol` に写す。**`Operation` で表せない差分が1件でもあれば候補を作らず、`InexpressibleDiff`（category・id・reason）を返す**——部分的な候補は作らない。baseの指紋は提案の記録と照合し、対応は「base-fingerprint-only」の検証範囲を明示してartifact payloadに記録する。Evidenceはartifact形の新種別 `three-element-review-resolution`（schema `tei.reference.review-resolution-artifact/v0`、中身は三版・解決指紋・対応宣言・集約結果・適用一覧）で、`normalizeEvidenceArtifact` が指紋を検証する。写された候補は受理境界自身の `normalizeCandidate` を通してから返す。CLIへの公開は #8051 で実装済み（`reference-shared-acceptance map-resolution`）。写しの検証（`Delta` が `resolved` と意味一致するか）は、写す経路ができたときの試験の一部になる。

**実測で見つかった設計制約（2026-12-09、#8056の接続試験）**: 受理境界の `add-data` は、namespaceが既に存在すると `NAMESPACE_ALREADY_EXISTS` で拒否する（「このReferenceは新しいnamespaceへのData追加だけを扱う」）。fixtureは新しいnamespaceを使って通る。**これは写像が产出できるものの制限であり、写像のバグではない。** **Owner判断（2026-12-10、[#8166](https://github.com/hat47x/tei-platform/issues/8166) 判断6）: この規則を保つ**——語彙は伸ばさず、既存namespaceへの変更は経路B（§4.5a）で行う。

### 4.4 提案の記録台帳（2026-12-06 実装）

§6-3 の「履歴の保存と列挙」のうち、**マージ提案の記録**を実装した（`tools/sharedacceptance/proposal_record.go`）。決定記録（`.tei/decisions`）と同じ形で、`.tei/proposals` に**内容アドレス・create-only**で保存する。

- `RecordProposal(root, proposal, claimStatus, claimedBy, note)` が提案1件を記録し、workspace相対pathを返す。同じ提案を二度記録しても増えない。**版を記録しない提案は拒否する**（後から現在資格を問えないため）。
- `LoadProposalRecords(root)` が台帳を読む。記録の内容ハッシュがfile名と一致するか検査し、改竄を黙って読まない。
- **claim（`accepted-claimed`）は申告であって検証された事実ではない。** この台帳は権限を解決しない（#4558が決定記録について unresolved としているのと同じ境界）。読み手は claim を**主張として**読む。
- 台帳はauthorityではない:消しても受理状態もSourceも変わらない。

**2026-12-07（追補2）: 書き込みの出口も実装した。** `reference-shared-acceptance record-proposal -workspace DIR -merge-proposal FILE [-proposal-claim proposed|accepted-claimed] [-proposal-actor NAME] [-proposal-note TEXT]` が提案1件を台帳へ記録する（CLI封筒と素のMergeResultの両方を読む。版の無い提案は終了コード1で拒否）。これで台帳の読み書きがCLIから閉じる。

**2026-12-07（追補）: 読み出しの出口を実装した。** `reference-shared-acceptance proposals -workspace DIR` が台帳を列挙する（改竄した記録は終了コード1で拒否）。記録した提案は `revisions` を持つので、読み手は `threeelement.QualifyMergeProposal` にそのまま渡して「どの三文書の上に立つ提案か」を問える（`tools/sharedacceptance/proposals_cli_test.go` が固定する）。

**Owner判断④（2026-12-09）: 保持期間は無期限**（`retention-period-indefinite`）。決定台帳にも失効がなく（コードで確認済み）、寿命をそろえる。方針値はindexの`retention`に挙げる3つの挙動事実と**別の欄**（`retentionPolicy`）で返す——挙動の保証と方針の宣言を混ぜない。

### 4.5 二つの版空間は別の検査である（2026-12-07 実装）

並行編集には**二つの版空間**がある。

| 版空間 | 名指すもの | 動いたとき |
| --- | --- | --- |
| 意味側 | 分析モデル文書3件の指紋（提案の`revisions`、`merge-currentness`が照合） | 提案が`stale`、動いた側を名指す |
| 書き込み側 | WorkspaceのSource木のrevision（候補の`BaseModelRevision`、受理境界が照合） | 候補が`stale`で拒否され、黙って適用しない |

両方とも「基準版が動いたら書き込まない」という同じ規律を守る。**しかし片方の基準値をもう片方に代入してはいけない**: 一方は分析モデル文書の指紋、他方はWorkspace全体のsnapshotであり、このReferenceには分析モデルとWorkspaceを結ぶ宣言された対応がない。結び方こそが残るOwner判断である（§4.3の問い②）。結ばれるまでの正直な答えは「**二つの検査は別であり、一方が他方を意味しない**」——これを`tools/sharedacceptance/parallel_editing_test.go`（`TestTheSemanticAndWriteSideBaseChecksAreSeparateBoundaries`）が固定する。

**2026-12-09（実測・規程ガバナンスとの隙間）**: 二つの版空間が結べないことが具体的に効く場面を測った。他ワークストリームが進める規程ガバナンス（[#8017](https://github.com/hat47x/tei-platform/issues/8017)〜[#8020](https://github.com/hat47x/tei-platform/issues/8020)、[#8125](https://github.com/hat47x/tei-platform/issues/8125)）と運用手順書（[#7965](https://github.com/hat47x/tei-platform/issues/7965)、`internal/businessprocedure`）は、`examples/regulation-governance` のような**TEI SourceのWorkspace**を対象にする。一方この連鎖の入力は**三要素分析モデル文書**である。実測した事実（`tools/sharedacceptance/regulation_governance_boundary_test.go`）:

| 実測した事実 | 何を意味するか |
| --- | --- |
| Workspaceは `governance.regulation`／`clause`／`control`／`exception`／`approval`／`binding` の6つのsemantic Dataを宣言する | 規程の意味はDataとして存在する |
| 同じWorkspaceが `capability`・`effect-rule`・`validation`・`persist` を宣言する | 規程の統制・承認・例外の**判定**はここに載っている |
| 三要素分析モデルの最上位fieldは `dataElements`／`functionElements`／`businessElements`／`crossReferences`／`crudDefinitions` の5つだけで、capability・effect-rule・validation・persistを運ぶfieldが無い | **規程の判定はモデルに入らない**ので、Deltaに現れようがない |
| `MapResolutionToCandidate` は既存Dataの属性追加を `attribute-changes-have-no-operation` で拒否する | 条項の項目追加（規程変更の典型）は表せない |
| 写す側はWorkspaceを読まないので、既存namespaceへのData追加でも `add-data` を作る。受理境界が `NAMESPACE_ALREADY_EXISTS` で拒否する | 責任の所在は受理境界にある（§4.3の制約と同じ） |

**結論**: 規程・手順の変更は「連鎖の最後で拒否される」のではなく、**Deltaに載る表現を持たない**。運ぶには (a) Workspace→モデルの射影を作る、(b) capability/effect-rule/validation/persistを扱うSource水準のOperationを写す側へ足す、(c) 別経路のままにする——のいずれかのOwner判断が要る（[#8166](https://github.com/hat47x/tei-platform/issues/8166) で起票）。この表がその判断の根拠になる。

**2026-12-09（実測・三つ目の版空間）**: 運用手順書（[#7965](https://github.com/hat47x/tei-platform/issues/7965)、`internal/businessprocedure`）は**三つ目の版空間**を持つ。`businessprocedure.Fingerprint` は手順書fixtureの内容のsha256であり、`Project` の出力は `procedureFingerprint` としてこれを運ぶ。**手順書の指紋はSource revisionではなく、書込みを認可しない**（同関数のdocコメントが明示する）。実測（`tools/sharedacceptance/procedure_version_space_test.go`）:

| 実測した事実 | 何を意味するか |
| --- | --- |
| 同じ内容の手順書は同じdigest、内容が変われば違うdigest。`canonical` の主張はdigestに入らない | 内容の指紋であり、受理の状態ではない |
| モデル指紋と手順書指紋は同じ `sha256:<64hex>` の形をし、値は違う | **形が同じことが混同の原因**。どちらも他方の代わりにならない |
| `ReviewResolutionArtifact` のfieldは `schema`／`revisions`／`resolvedFingerprint`／`correspondence`／`aggregation`／`applied` の6つだけ | 手順書の指紋・版を入れる場所が無い |
| `ReviewResolutionCorrespondence` のfieldは `workspaceRevision`／`baseFingerprint`／`verified` の3つだけ | 対応宣言も二つの版空間しか結ばない |

**結論**: 版空間は二つではなく**三つ**ある（モデル文書指紋・Workspace revision・手順書fixture指紋）。三つ目を連鎖に結ぶには、`ReviewResolutionArtifact` に手順書版の欄を足す判断が要る。足すまでは「手順書の変更はレビュー解決の基準版になれない」が正直な答えである。

### 4.5a 規程・手順のSourceの並行編集は経路B（Git統合）を正とする（2026-12-10 Owner判断）

[#8166](https://github.com/hat47x/tei-platform/issues/8166) の3案（射影を作る／Source水準のOperationを足す／別経路のままにする）に対するOwner判断は: **射影は作らない。Operation は、経路Aに載せるべき具体的な変更が出たとき、その変更を一つの Operation として足す（今は作らない）。そして規程・手順のSourceの並行編集は、経路B（GitのブランチとPR、統合後の木を `tei validate -workspace` と必須CIで検査）を正とする。**

この判断の根拠と、判断に至る実測:

| 実測（#8164・#8336・#8356） | それが示すもの |
| --- | --- |
| 規程Workspaceが `capability`・`effect-rule`・`rule`（.tei.md）・`persist` を宣言する | 規程の判定はData宣言の外にある |
| 三要素分析モデルには4宣言種別を運ぶ欄が無い | 案1（射影）は判定まで届かない。取らない |
| 受理境界の入口は元々 `[]Operation` で、`MapResolutionToCandidate` は一部品にすぎない | 案2の前提（Deltaの入力契約の変更）は成り立たなかった |
| 規程の1変更は複数ファイルにまたがる（属性・永続化列・契約・rule） | 種別ごとのOperationは整合の責任を受理境界へ移す。まとめる働きはGitが既に持つ |
| **経路Bの実測**: 型変更ブランチとrule追加ブランチが各単独で `tei validate` を通り、git merge が競合なしで成功し、統合木は `SEMANTIC_VALIDATION_NOT_AFTER_REQUIRES_DATE_ATTRIBUTES` で失敗し新ruleと両属性を名指した（`path_b_semantic_conflict_test.go`） | **経路Bは行ベースマージが通す意味の競合を拾う**。これが経路Bを正とする実測の根拠 |
| **宣言どうしの別の例（[#9502](https://github.com/hat47x/tei-platform/issues/9502#issuecomment-8133843729)）**: 2つのブランチが、別々の操作の公開URLを同じ `/orders` に変えた。各単独で `tei validate` を通り、競合なしでマージでき、統合木は `APPLICATION_PATTERN_INTERACTION_BINDING_ROUTE_DUPLICATE` で失敗した | 拾えるのは型と規則の食い違いだけではない |
| **拾えなかった例（[#9502](https://github.com/hat47x/tei-platform/issues/9502#issuecomment-8119692362)）**: 合計の上限が100の受注で、2つのブランチが別々の明細を40から55に変えた。合計は各単独で95、統合木で110。`tei validate` は統合木も通し、`tei view` だけが規則に反すると答えた | **`tei validate` は行の値を読まない** |

**`tei validate` の合格が言うのは、今の `validate` が検査する宣言の契約に、違反が見つからなかったことまで。** まだ検査していない宣言の意味もあるので、宣言どうしに矛盾がないことの証明ではない。検査の規則も同じ変更に入るとき（例：新しい役割の追加）は、統合後の木から作った `tei` で検査する。古い `tei` は、正しい宣言を断る。初期データなどの行もGitで管理するWorkspaceでは、統合後の木から確認用のDBを作り、規則を使う一覧を `tei view` で読んで、規則の答えも確かめる。アプリが `uses validation` で使うと宣言していない規則は、`tei view` も答えない。運用中のDBへの同時更新は別の問いで、[保証境界](../design/MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)が扱う。

**`rule` は `add-validation` で書けない。** `add-validation` が書くのは `validation <id> <kind> { ... }` ブロックだけで、規程Workspaceの規則は `.tei.md` の `rule <id>:`（operatorの適用）である。_operator 型の validation を `add-validation` で書けるようにもしない（判断2の一部）。

受入条件の改訂（二つから三つへ）: この設計の版空間は**三つ**ある——分析モデル文書の指紋、WorkspaceのSource木のrevision、手順書fixtureの指紋（§4.5の2026-12-09追記）。**三つを互いに代入しない。経路Bの基準はGitの木だけで、TEIは版空間を新設しない。**

見直す条件: 経路Bでは足りない具体例が実測つきで示されたとき（そのとき初めて、その変更を一つのOperationとして足す）。統合木の検証が意味の競合を拾えなかったとき（#8356の実測は陽性。逆転したら経路Bの欠陥として別issueで起票する）。後者には、2026-12-28時点で上の「拾えなかった例」が当たる。[#9502](https://github.com/hat47x/tei-platform/issues/9502)で扱い、経路Bを正とする判断は変えていない。

### 4.6 レビューの役割（Role）は重みにならない（2026-12-07 実装）

レビュー権限の語彙（誰がどのロールで答えられるか）はOwner判断として残る。その決定を待つ間に、**客観的に固定できる境界**が一つある: 集約は権限エンジンではない。

- **集約が生む合意はレビューの`Role`文字列に依存しない。** 二つの回答が一致すれば合意であり、`owner`という役割名は重みを増さず、`assistant`という役割名は重みを減らさない。役割文字列で答えが変わる集約は、与えられていない権限を採点していることになる（`authorityLimits`が禁じている通り）。
- **回答/無回答の区別は選択に従い、役割に従わない。** 権威のありそうな役割のレビュワーが別の識別子に答えても、競合はunreviewedのまま、その回答はExtraDecisionsとして報告される（適用されない）。
- この中立性は`ResolveReviews`まで保たれる: 合意した回答は役割の名乗りに関係なく適用され、適用の記録が持つのは選択と合意であって役割ではない。

`internal/threeelement/review_role_boundary_test.go`（3件）が固定する。`Role`文字列自体は`MergeReview`に記録されたままなので、生のレビュー文書を読んだ人は役割を見られる——集約がそれに基づいて動かないだけである。

**Owner判断⑤（2026-12-09）: レビュー側にはロールの語彙を作らない。** 権限は受理の時点で、#4558 と同じ1か所で扱う。レビューは判断材料であり、Roleは重みにしない（この節の境界を維持する）。

## 5. まだ無いもの（状態）

- **未実装**：変更履歴の「誰が記録したかの権限」（記録の**保存と列挙**は2026-12-07に実装済み: 提案台帳 `.tei/proposals` と `reference-shared-acceptance proposals`／`record-proposal`。ただしclaimは申告であって検証されない。**2026-12-09: 台帳の寿命について保証する3つの事実——自動失効なし・削除は手作業・内容アドレス——をindexの`retention`として機械可読に述べるようにした。** **Owner判断④（2026-12-09）: 保持期間は無期限（`retention-period-indefinite`）——決定台帳と寿命をそろえる。方針値は挙動事実と別の欄で返す**）、**集約結果や`merged`を正本へ適用する経路**（適用そのものは別Issue。**写しを作る前に決めるべき問いは2026-12-09に§4.3として名指し、①②③の判断も同日に確定（§4.3）。写す関数の実装は済み（#7970、§4.3）**）。**2026-12-08: `tei three-element merge -inputs DIR` を実装**——ただしこれは**固定名（`base.json`／`ours.json`／`theirs.json`）のdirectory規約**であって、一般の自動解決ではない。片方だけ欠ければ `INPUT_RESOLUTION_FAILED` で拒否。ハードリンク・シンボリックリンクで二側が同一fileになる場合も `os.SameFile` で拒否する（`internal/threeelement/merge_inputs.go`）。`-model`の自動解決は引き続き未実装。**設計方針（2026-12-09）**: `-model` の解決はworkspace宣言からの三側パス発見であり、`-inputs DIR` の固定名規約とは別の設計が必要——workspaceのSource Indexが三要素分析モデルの宣言位置を知らないため、発見の根拠（modelIdの一致・宣言fileの配置規約・明示的なmodel file登録）を選ぶ判断が要る。`-inputs DIR` の固定名規約で並行編集の最小経路は閉じているため、`-model` の自動解決は優先度が低い。**Owner判断⑤（2026-12-09）: レビュー側にロールの語彙を作らない**——権限は受理の時点で #4558 と同じ1か所で扱う（§4.6）。
- **PRレビュー中**：なし。**変更履歴（[#6785](https://github.com/hat47x/tei-platform/pull/6785)）と複数レビューの集約（[#6807](https://github.com/hat47x/tei-platform/pull/6807)）はどちらも unmerged で closed**で、実装は別の PR で main に入った（`history`: `5db01729a2`、`review-aggregate`: `c604b0cc0b`、`claims`: `f13ca9919a`）。main を基準に読むこと。
- **試験だけ**：マージ規則・履歴・集約・提案の現在資格（いずれも合成モデル文書）。実PostgreSQL・実Source・実Studio・実Windowsは未検証。
- **動く（main）**：`diff`・`merge`のCLI応答（モデル文書を入力にする経路）、自己記述fixtureへの反映。**2026-12-06 追加: `merge`の応答が依拠した三版（`revisions`）を報告し、`tei three-element merge-currentness` が保存した提案の現在資格（`current`／`stale`と動いた側）を答える。2026-12-07 追加: `review-resolve` が合意したレビューを候補案へ適用し、`reference-shared-acceptance proposals`／`record-proposal` が提案台帳の読み書きをCLIから閉じる（READMEに記載）。2026-12-08 追加: `merge` が `-inputs DIR` で固定名directory規約の三側解決を受け付ける。2026-12-09 追加: `MapResolutionToCandidate` が判断①②③に沿って解決済み候補を受理入力へ写す（CLI公開は#8051で実装済み）。**

## 6. 次の変更

1. **~~提案の現在資格を CLI に出す~~（2026-12-06 実装）**：`tei three-element merge-currentness -proposal <merge.json> -base <base.json> -ours <ours.json> -theirs <theirs.json>` で、保存した提案が「いまの三文書の上の提案か」を命令なしで判定できる。**判定結果を既存のAcceptanceへ繋ぐ入口は #8051（map-resolution CLI）と #8056（接続試験）で実装済み**——写されたCandidateは既存のreview/acceptをそのまま通る（書込み権限そのものは #4558 の領域）。
2. マージ結果と集約結果を`documentdraft`の再照合と接続し、`merged`を使う前に「この提案が基づいた版」の現在性を確認する合成試験を書く（#4558の現在資格と組にする）。**2026-12-06: 接続は `internal/documentdraft/three_element_currentness_test.go` として実装（§3.2）。** 注意: `documentdraft`の再照合は構造指紋（`modelFingerprint`）とSourceバイト指紋（`sourceFingerprint`）を見る別物なので、三要素モデル側の指紋と対応づけるときも、単純に「同じ版」と読まない。**再照合の stale を受け取ったあとの手順は実装済み（§3.3）。**
   **2026-12-06（追加）: その手順は `internal/threeelement/remerge_scenario_test.go` が固定した（§3.3）。** 新しい関数は要らない——手順は「stale判定を受け取ったら、動いた祖先で再マージし、新しい提案を再判定する」であり、既存の `MergeModels`・`QualifyMergeProposal` の組合せで閉じる。古い提案は古い祖先を指したまま残る（指紋で区別できる）。
3. 変更履歴の**保存と列挙**を、既存のSource Index・`documentdraft`の再照合と重複しない一経路として設計する。受理された版だけを履歴にする境界を独立Expectedで固定する。**2026-12-06（部分実装）: マージ提案の記録台帳は `tools/sharedacceptance/proposal_record.go` として実装（§4.4）。2026-12-07: 台帳を読む出口（`reference-shared-acceptance proposals`）と `merge-currentness` との照合経路も実装。2026-12-09: 保持期間は無期限と決定（§4.4のOwner判断④）。**
4. レビューの**権限**（誰がどのロールで答えられるか）と、**集約結果を既存Acceptanceの入力へ写す**経路を設計する。`ReviewPacket`に新しい欄を足すのではなく、既存の受理の入口へ寄せる。**2026-12-06: 集約を候補案へ書く部分は `threeelement.ResolveReviews` として実装（§4.2）。** **2026-12-09（Owner判断⑤）: (a) は「レビュー側にロールの語彙を作らない」で確定（§4.6）——権限は受理の時点で #4558 と同じ1か所で扱う。**(b) は写す前に決めるべき問いを§4.3に名指し、①②③の判断も確定——**写す関数 `sharedacceptance.MapResolutionToCandidate` は2026-12-09に実装済み（§4.3）**、(c) CLI への公開は #8051 で実装済み。
5. **並行する書き込み**の側（[#4558](https://github.com/hat47x/tei-platform/issues/4558)の現在資格、`source_accept_lock.go`の協調ロック）と上の三つを、一つの合成試験で結ぶ（**2026-12-06: `tools/sharedacceptance/parallel_editing_test.go` で結んだ。§4.1**）。統合・レビューだけが揃っても、書き込みの競合を拒否できなければ「並行編集に対応した」とは言えない。**意味側の判定を既存Acceptanceの入口へ繋ぐ経路は #8056 の接続試験で実装済み**——写されたCandidateが既存のreview/accept/decisionsをそのまま通ることを固定した。受理境界のadd-dataが既存namespaceを`NAMESPACE_ALREADY_EXISTS`で拒否する設計制約は§4.3に記録済み。
