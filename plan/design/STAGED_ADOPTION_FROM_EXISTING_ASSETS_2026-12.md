# 既存資産からTEIモデルを作り、段階的に移行する機構（設計・初回切片）

- **状態**：初回切片を実装。`internal/adoption` と `tei adoption-plan` が動く。外部Evidenceの添付もCLIから読める（`-aspect external-evidence -candidate-set`、各行が照合の根拠を名指す）。計画と同じ観測からモデル候補を1つの報告に並べる面もある（`-aspect model-candidate`、§5.6）。保存済みsnapshotからモデル候補を作る入口もある（`tei db-introspect -observed`、§5.5）。Owner意味受理・Source書込み・移行適用は**未実装**。
- **対応課題**：[#6584](https://github.com/hat47x/tei-platform/issues/6584)（移行5段階の進行条件）、[#5877](https://github.com/hat47x/tei-platform/issues/5877)（移行の完了判定）、[#4125](https://github.com/hat47x/tei-platform/issues/4125)（Expand/Backfill/Validate/Cutover/Contract）、[#3394](https://github.com/hat47x/tei-platform/issues/3394)（外部Evidence→候補→三要素レビュー）。
- **実装**：[`internal/adoption/`](../../internal/adoption/)、[`cmd/tei/cli_adoption_plan.go`](../../cmd/tei/cli_adoption_plan.go)。
- **再利用した既存機構**：`internal/database/physical`（観測スナップショット）、`internal/database/persistence.Mapping`（受容済みの物理対応）、`internal/database/schematosemantic.Project`（物理→意味の候補投影）、`internal/ir.World`（受容済みモデル）、`internal/workspace.Load`。**新しい正本・第二Registry・Gate Engineは作らない。**

## 1. この文書を置く理由

「既存のソースコード・DB・設計資料からTEIのモデルを構築し、既存システムを段階的に移行する」には、まず**いまどこまで移行済みか**を一つの機械可読な答えとして出せなければならない。既存repoには素材が揃っている（物理スキーマ観測、候補投影、Persistence Mapping、受容済みWorld）が、それらを**表ごとの移行状態と次の一手**に束ねる入口が無かった。

TEIのNOWが定める状態語は三つだけである（「動く」「試験だけ」「未実装」）。移行の進み具合はその語より細かい区別を要求するため、**計画の語彙を新設するのではなく、既存の観測事実の組合せとして表す**。この文書はその組合せと限界を固定する。

## 2. 何を答えるか（初回切片の契約）

`tei adoption-plan -workspace <ws> -observed <snapshot.json>` は、観測済み物理スキーマの**表ごとに1行**を返す。

| 状態 | 意味 | 判定材料 |
| --- | --- | --- |
| `modelled` | 受容済みMappingがこの表を主張し、そのDataがWorldに受容され、**宣言した列がすべて観測にある**（1本でも、列の重ならない複数本でもよい） | `World.Persistence`＋`World.Semantics[].Data`＋観測snapshot |
| `mapped-with-drift` | Mappingはあるが、**宣言列が観測に無い**（逆方向はdriftではない） | 同上（集合比較） |
| `candidate-only` | 受容済みの主張は無いが、`schematosemantic.Project`が候補Dataを作れる | 投影結果のみ |
| `unexplained` | 決められない（Mappingの対象Dataが未受容／投影が作られない） | 同上＋理由 |

**判定の単位はMappingである**（[#6964](https://github.com/hat47x/tei-platform/issues/6964)、2026-12-10の判定規則）:

- **複数Mappingが1表を指すことは異常ではない。** 人が1つの物理表を複数のDataへ分けるのは、表の分割の宣言である。列が重ならなければ、被覆は**それらの列の和集合**で判定し、`modelled`とする。行は`mappings`に両方のIDを（並べ替えて）持ち、`mapping`は1本のときだけ埋める。
- **同じ列を2本のMappingが主張したら、それは重複宣言である。** `validation`が`DUPLICATE_PERSISTENCE_COLUMN`を返し、`adoption-plan`はその診断で失敗する（後勝ちで片方を選ばない）。判定は計画ではなく検証の側に置く。
- **観測にあってMappingが宣言しない列は、事実であってdriftではない。** `unmappedInMapping`に載せるだけにする。宣言は「この意味が使う列」を言うものであり、使わない列は宣言の不履行ではない。driftは**宣言列が観測に無い**ときだけであり、そのとき`reconcile-mapping`を返す。
- **未宣言Dataを指すMappingは、計画の状態ではなく宣言の誤りである。** `adoption-plan`は`workspace.Load`のあとに既存の`validation`を走らせ、`UNKNOWN_PERSISTENCE_SEMANTIC_DATA`で失敗する。計画が「決められない」と言う前に、製品が背負わない宣言を弾く。

次の一手は閉じた語彙：`author-candidate-key`／`map-data`／`model-table`／`reconcile-mapping`／`none`。

すべての行は`reasons`を持つ。**「モデル化されていない」と「読めていない」を同じ空欄にしない**ためである。

**行は投影自身の診断も運ぶ**（`candidateDiagnostics`）。計画は観測ごとに`schematosemantic.Project`を走らせ、その投影が表ごとの診断（主キーも一意制約も無い表への`no-candidate-key`、参照先が観測に無い外部キーへの`dangling-foreign-key`など）を報告する。**診断は候補についての事実であって、計画についての発見ではない**。受理も拒否も解決もせず、被覆状態・次の一手・`reasons`は変わらない（外部Evidenceの添付と同じ不変性）。投影が診断を報告しない表では欄は出ない。

### 2.1 Relation側の契約（`-aspect relations`）

同じコマンドが`-aspect relations`で、観測済み**外部キーごとに1行**を返す。表とRelationは進む根拠が違う（表が完全に`modelled`でも、その表が持つ外部キーは誰も業務Relationとして受理していないことがある）ので、同じ答えへ混ぜない。

| 状態 | 意味 |
| --- | --- |
| `modelled` | 受容済みDataがRelationを宣言し、Mappingがその結合列を保存している |
| `accepted-not-stored` | 宣言はあるがMappingがRelationを保存していない |
| `stored-not-accepted` | Mappingは結合列を保存しているが、受理済みの宣言が無い |
| `candidate-only` | どちらも無い。既存システムの物理的な関連だけがある |
| `unexplained` | 参照先が観測に無い／キー列数が一致しない |

次の一手：`declare-relation`／`store-relation`／`declare-and-store`／`none`。

**結合列の対応を必須**にした。参照先Dataが一致するだけでは足りない。同じ注文への別列結合は別の関係であり、targetだけの一致で`modelled`にすると過大主張になる。複合キーの一部しか保存していない場合も`modelled`にしない。

### 2.2 移行段階への読み替え（`-aspect stages`）

`-aspect stages`は、上の2つの被覆状態を、**このリポジトリが既に使っている**`releaseplan`の段階語（`expand`／`populate`／`transition`／`rollout`／`contract`／`verify`）へ射影する。段階語を新設しない。表とRelationの両方を1つの一覧にし、「この既存システムは今どこにいるか」を1回で答える。

| 被覆状態 | 段階 | 次へ進むための関門（`gate`） |
| --- | --- | --- |
| `candidate-only`（表・Relation） | `expand` | 受容済みData／Mapping／Relationが存在すること |
| `modelled`だが業務キー未受容 | `populate` | Ownerが業務キーを名指すこと |
| `stored-not-accepted`／`accepted-not-stored` | `populate` | 宣言と保存の両方が揃うこと |
| `mapped-with-drift` | `transition` | 宣言列と観測列を突き合わせ、Mappingを再読取すること |
| `modelled`（表・Relationとも） | `contract` | 残る採用作業が無い（退役・掃除だけ） |
| `unexplained` | **段階なし**（`stage`を出さない） | この観測だけでは段階を決められない |

**`unexplained`の行は段階を持たない**（[#6964](https://github.com/hat47x/tei-platform/issues/6964) C5）。段階は移行の中の位置を言う語であり、位置が決まらない行に`verify`を当てると「検証した」という意味を借りてしまう。代わりに`coverage`が条件を名指し、`next-actions`は`stage`が空の行を`observe`（再読取）として返す。`stageMeaning`は`verify`の行を持たない。集計は`unplaced`として数え、**段階の合計＋`unplaced`＝全行**にする（段階の桶に入れない）。

**段階の行は、投影自身の診断も運ぶ**（`candidateDiagnostics`）。計画が観測ごとに走らせる投影が表ごとに報告した診断コード（`no-candidate-key`、`dangling-foreign-key`など）を、表の行にそのまま載せる。**診断は候補についての事実であって、段階や関門についての発見ではない**。段階と関門は診断なしに決まり、診断は読み手に「投影自身が名指せなかったこと」を知らせるだけである。Relationの行は運ばない（Relationの候補は投影されたDataではなく物理的な外部キーだから）。

### 2.3 既存システムが複数DBにまたがるとき（`-aspect overview`）

既存システムは1つのDBに収まらないことが多い。1つずつ報告すると「このDBはどこまで進んだか」は答えられても「システム全体でどこまで進んだか」を答えられず、呼び出し側は全部見たかどうかも分からない。

`-aspect overview` は `-observed` を**繰り返し**受け取り、DBごとに計画して集計する。

- **DBは混ぜない。** 表名はDBをまたいで対象を識別しないので、DBごとの件数を1つの表一覧へ統合しない。
- **管理外のDBは落とさず報告する。** Workspaceが宣言していない、または `managed-here` 以外の所有権で宣言しているDBは `unmanaged` として表数つきで報告し、**合計から除外する**。TEIの責任に見せないことが共存の表現である。
- `-observed` の繰り返しは `-aspect overview` だけ。他の aspect は1つのDBを記述するので、複数渡すと引数エラーにする（「最初の1つを使う」と黙って解釈しない）。

### 2.4 誰が次に動くか（`-aspect next-actions`）

段階報告は「次は何が足りないか」を言うが、「その作業は誰のものか」を言わない。呼び出し側が作業を予定へ入れるかを決めるには、自分の作業か Owner の決定かが要る。

`-aspect next-actions` が段階報告を4つの行動へ還元する。

| 行動 | 意味 | 意味しないこと |
| --- | --- | --- |
| `observe` | もう一度DBを読む。この観測では決められない | 再読取で必ず進むという約束 |
| `author` | Owner の決定なしに宣言を書ける | 書く権限、書いた内容が正しいこと |
| `ask-owner` | 意味についての決定が次に要る。再読取では閉じられない | Owner が決定したこと |
| `none` | この対象に残る採用作業は無い | 対象が正しい・試験済み・移行済みであること |

**再読取の輪は、戻り先まで名指す。** `next-actions`が`author`／`observe`の宛先として名指す`tei db-introspect`は、呼び出し可能だが以前は空中で終わっていた。この計画が読むのは保存済みsnapshotなので、新鮮な読取は**その出力を`tei adoption-plan -observed <snapshot>`へ戻して初めて輪が閉じる**。`owner[].carries`が戻り先を述べ、`owner[].arguments`が`-observed`を読み先つきで運ぶ（呼び出し側は鎖を自分で導出し直さないでよい）。`ask-owner`の宛先にはこの輪を名指さない。再読取では業務キーは決まらないからである。

**`ask-owner` になるのは `accepted-business-key` だけ**である（他の関門は宣言を書けば閉じる）。`verify`（配置できなかった）は `none` ではなく **`observe`** とする — 次段階も関門も持たないが、それは「残作業が無い」ではなく「この観測では決められない」だからである。この区別を間違えると、決められなかった対象を完了として報告してしまう（実装時にこの誤りを試験が検出した）。

この切片は**順序を発明しない**。影響度で並べるには業務上の重要度が要るが、その観測をこのリポジトリは持たない。

### 2.5 データベースの外にあるEvidence（`AttachExternalEvidence`）

計画の被覆状態はWorldとカタログだけから決まる。既存システムには、解析器等が出した**外部の構造候補**（`reacandidate`の`data-element`／`cross-reference`）もある。それを黙っていると、読み手は「未採用の表には根拠が何も無い」と結論する。

`AttachExternalEvidence(observed, CandidateSet)`が、観測済みの表ごとに外部候補の**参照**を添える。

| 状態 | 意味 |
| --- | --- |
| `none` | 外部候補がこの表を名指していない。欠陥ではない（解析が走っていない表が大多数） |
| `present` | 1件の候補が名指している |
| `ambiguous` | 複数の候補が同じ表を名指している。どれか1つを選ばない（Mappingが複数のときと同じ規則） |

観測に無い表を名指す候補は`unmatched`として報告し、落とさない。照合は`externalIdentity`が修飾済み表名（または一意に解決できる非修飾名）と一致するときだけで、**名前の一致はポインタであって、その候補がこの表を記述している証拠ではない**。

**照合の根拠は、行に書かれる**（`matches[].matchBasis`）。照合の根拠は2つで、閉じた語彙である。`qualified-table-name`（候補の`externalIdentity`が観測表の修飾済み名そのもの）と、`unqualified-table-name`（一意に解決できる非修飾名）。**修飾済み名での一致と、たまたま一意に解決した非修飾名での一致は、証拠の強さが違う**ので、読み手が区別できなければ行の重みを判定できない。`matches[].externalIdentity`は、根拠を判定した相手の名前を**そのまま**運ぶ。3つ目の根拠は無く、無い名前を推測で付けない（`unmatched`の候補には根拠を付けない）。#7232の受入条件「対応付けが**どの根拠で**されたかが、どの出力にも必ず書かれる」の、名前照合の分をこの切片で満たす。ソース位置・明示対応表の根拠は未実装（#7232）。

**この照合が効く範囲は狭い。** 照合が成り立つのは、候補の`externalIdentity`が**観測された表名そのもの**のときだけである。ソースを逆解析した解析器が名指すのは**コード要素**（`orders.Order`のような名前）であって、DBの表名ではない。よって**実際の解析器の出力の多くは、どの表にも一つも付かない**。添付はそれを隠さず、「この表を名指す候補は無い」と「表ではないものを名指す候補は=`unmatched`」に分ける。推測で付けない。

**対応付けの機構は未実装である。** 既存のシステムを実際に採用するには、解析器の要素と物理表を**対応付け**なければならない（ソース位置で、宣言のpathで、あるいは明示的な対応表で）。このリポジトリにはその機構が無く、添付もそれを冒充しない。**何を根拠で結ぶか**は[#7232](https://github.com/hat47x/tei-platform/issues/7232)が持つ。

**外部Evidenceは採用状態もゲートも変えない。** 試験で`Build`の`totals`／`state`／`nextStep`が添付の前後で不変であること、`BuildStages`の各エントリが不変であることを固定している。

**CLIの入口（この切片で足したもの）。** `tei adoption-plan -aspect external-evidence -candidate-set <CandidateSet/v0 JSON>`が、観測スナップショットと解析器の候補集合を**同じ表ごと**に突き合わせる。読み込む候補集合は、既存の型付き reader（`tei three-element rea-compare`が読むものと同じ契約：schemaVersion・effect・試行の来歴・内容fingerprint・権限限界・候補の同一性）を通す。**このコマンド専用の緩いreaderは作らない**——同じファイルに2つの契約があることになる。

- `-aspect external-evidence`は`-candidate-set`を**必須**にする。無いのに「外部証拠は無い」と答えるのは誤りだからである。
- `-candidate-set`は他のaspectでは**拒否**する。読まないファイルを渡したのに読んだと信じられる状態を避ける。
- 応答は封筒`tei.cli.adoption-plan/v0`の`mode: external-evidence`で、報告自身は`tei.adoption.external-evidence/v0`。

これで「DBの観測」と「ソース・設計資料の解析」の**両方の成果物が、同じ表の行に載る**。既存の解析器が候補集合を書き（`tei three-element rea-candidates -output`）、そのファイルをこのコマンドが読む。**候補のレビュー票へ実際に流す経路は依然として未実装**（§6.2／§6.5）。

### 2.6 次の一手の宛先（`owner`）

表もRelationも、`nextStep`が作業を要するときは`owner`に**既存の窓口**を名指す。この機構はレビューを持たず、第二の受理正本も作らない。

| `nextStep` | 窓口 | 引き受けるもの | 引き受けないもの |
| --- | --- | --- | --- |
| `author-candidate-key` | `tei knowledge-data-design-candidate-review`（`business-identity`） | 業務キーが構造的候補のままの受容済みDataと、候補になり得る物理制約 | その候補が業務キーであるという決定 |
| `model-table` | `tei adoption-plan -aspect model-candidate`（計画自身の候補報告。同じsnapshotから状態と候補を並べる）＋`tei db-introspect -observed <snapshot> -semantic-source`（同じ候補をSourceの言語で描画）＋`tei knowledge-data-design-candidate-review`（`business-identity`）＋`tei three-element rea-intake` | **未採用表の投影候補**（観測したカタログの投影。状態と並べて読む）+ 同じ候補のSource形式の描画 + 業務キーの決定をする面 + 外部根拠がある場合の受領 | 投影の受理。候補は根拠であって決定ではない。描画は著述ではない |
| `reconcile-mapping` | `tei db-introspect` | 宣言と観測が食い違うので再読取が要るという事実。**再読取の出力は`tei adoption-plan -observed`へ戻す**（この計画が読むのは保存済みsnapshotなので、戻して初めて輪が閉じる） | どちらが正しいかの決定 |
| `map-data` | `tei db-introspect` | Mappingの無い受容済みDataと、対応する物理表の確認 | Mappingそのもの（計画は宣言を書かない） |
| `declare-relation`／`declare-and-store` | `tei knowledge-data-design-candidate-review` | 物理的に強制されているが誰も宣言していない外部キー | その物理リンクが業務Relationであるという決定 |
| `store-relation` | `tei db-introspect` | Relationを保存していないMappingと、物理列の確認。**再読取の出力は`tei adoption-plan -observed`へ戻す**（表の宛先と同じ輪。#7470） | Relation storageそのもの（計画は書かない） |

`arguments`が、その行が知っているフラグと値を順に並べる。値を渡せないフラグは`valueFrom`で読み先を名指す（例: `-data-design-candidate-fingerprint` は `knowledge-context -disclose data-design → businessIdentityCandidates[].fingerprint`）。**値を推測しない**のが要点で、物理表名しか分からない行では `-subject-id` を入れない（表名から semantic-data の id を推測すると存在しない subject を名指すことになる）。

**宛先は「そのまま実行できるか」まで言う。** `followable`が偽なら`prerequisite`が「先に何をすればよいか」（コマンド・取り出す値・なぜ本計画が渡せないか）を名指す。実測で `tei knowledge-data-design-candidate-review` は `-data-design-candidate-fingerprint` を要求し、本計画は候補fingerprintを計算しないため、宛先どおりに叩くと `INVALID_ARGUMENT` で失敗していた。逃げ道の無い参照は参照が無いより悪い。

実測した到達可能: `tei knowledge-context -disclose data-design` は `businessIdentityCandidates` を fingerprint と `evidenceRequirementFingerprint` つきで出力し、その fingerprint を review に渡すと `mode=review` の票が返る（round-trip 実測）。したがって `prerequisite` は「`-disclose data-design` を付けて候補 fingerprint を読む」という**到達可能な**手順を名指し、`reachableFromCLI` は真になる。**`-disclose` を落とした応答だけを見て「経路が無い」と結論したのが誤りだった**（起票した #6907 は取り下げ済み）。

`nextStep`が`none`の行は`owner`を空にする。「残りの作業は無い」と「作業はあるが宛先を知らない」を同じ表現にしない。宛先のコマンド名は参照であって束縛ではないので、名前が変われば陳腐化する。**名指したコマンドが実在することは試験で固定している。**

**宛先は「候補を持つ面」を名指す。** `model-table`の行が持つ候補は**観測したカタログの投影**であって、Worldの宣言ではない（投影はSourceへ書かれたことがない）。候補レビュー面の候補は**Workspaceのknowledge context**が持つものだから、**未採用表の投影はそこに無い**。そのため`model-table`の宛先は**投影を持つ面**を先に名指す。第一は**計画自身の報告**（`tei adoption-plan -aspect model-candidate`）：同じsnapshotから、計画の被覆状態と投影の候補モデルを1つの報告に並べる（§5.6）。第二は同じ候補を**Sourceの言語で描画した面**（`tei db-introspect -observed <snapshot> -semantic-source`）。どちらも`-observed`の値は「その計画を作ったsnapshotのパス」（呼び出し側のもの）と読む場所を名指す。**存在しない候補のある面だけを名指すと、呼び出し側は答えの無い場所へ行ってしまう。**

各関門は閉じた語彙の`gateKind`（`accepted-data-and-mapping`／`columns-reconciled`／`accepted-business-key`／`accepted-relation-and-storage`／`accepted-relation-declared`／`relation-stored`）で名指し、`gateNeedsOwnerDecision`が「再読取では閉じられない関門か」を表す。真になるのは`accepted-business-key`だけである（他の関門はMappingを書く・宣言を直す・Relationを宣言する変更で次の読み取りが変わるので、再読取で進める）。`gateEvidence`が関門ごとに`wouldCloseIf`（満たすために必要な事実の一覧）と`observableByRead`（再読取で分かるか）を返す。**これは判定ではない** — この報告が基づく観測は「まだ待っている」観測なので、閉じたとは言えない。言えるのは「何が変われば閉じるか」だけである。`observableByRead`と`gateNeedsOwnerDecision`は必ず逆になる（同じ問いに2つの欄が別の答えを返すと、どちらを信じるか分からなくなる）。

**「関門を満たしたか」の真偽値は持たせない**。`nextStage`を持つ行は定義上まだ関門を待っているので常に偽になり、「検査が走った」と誤読させるため。

**段階は位置であって、実行された証拠ではない。** `authorityLimits`が「段階は計画上の位置であり、段階が実行された証拠ではない」「段階ラベルはDDL・DML・Owner受理を許可しない」を常に表明する。`stageMeaning`が、報告が使う各段階について「何を意味するか」と「何を意味しないか」を固定する（`releaseplan.Phases`の全値を網羅することを試験で固定している）。

## 3. 何を主張しないか（境界）

`authorityLimits`が応答本文に常に入る。内容は固定で、入力に依存しない。

- 計画は読み取り専用であり、World・DB・Sourceを変えない。
- `candidate`は物理カタログの投影であって受容済みの意味ではない。
- 表名の一致はOwnerの決定ではない。
- スキーマ一致は読み書きの権限ではない。
- 計画は移行が適用された証拠ではない。

とくに次を混同しない。

| 事実 | 言えること | 言えないこと |
| --- | --- | --- |
| `modelled` | 受容済み宣言と観測が列レベルで一致する | Ownerが業務キー・意味を受理した、実DBで読み書きできる |
| `candidate-only` | 投影が候補を作れる | その候補が正しい、採用してよい |
| 列が一致 | 宣言と観測が同じ集合を指す | 型・NULL可否・制約の業務意味が正しい |
| 表が観測に無い | その表を今回のsnapshotは観測していない | その表が存在しない |

## 4. 共存と部分導入をどう扱うか

**1表ずつ**である。1つの既存DBを一度に全部TEIへ移さない。

- `modelled`の表は**そのまま**動かす。この計画は変更を提案しない（`nextStep: none`）。
- `candidate-only`の表は既存システムが今までどおり動く。TEI側は候補を持つだけで、まだ何も主張しない。
- `mapped-with-drift`は**両側を止める**。宣言を直す前に再読取を要求する（`reconcile-mapping`）。勝手にどちらかを正としない。
- **複数Mappingが1表を主張することは、後勝ちの問題ではない**（[#6964](https://github.com/hat47x/tei-platform/issues/6964) C1、2026-12-10の改訂）。列が重ならなければ和集合で被覆を判定し、`modelled`とする。同じ列を2本が主張する場合だけが重複宣言であり、それは`validation`の`DUPLICATE_PERSISTENCE_COLUMN`が弾く（[#2897](https://github.com/hat47x/tei-platform/issues/2897)のlast-wins拒否は、この検証の側に置く）。
- **Mappingにない観測列はdriftではない**（#6964 C2）。`unmappedInMapping`に事実として載せ、宣言が使わない列を宣言の不履行と読ませない。
- **表の構造をTEIの外で管理する既存DBは`external-observed`と宣言する。** 写像と観測の差を変更として読む`plan-migration`と`database-reconcile`は、`managed-here`以外を拒否する。`managed-here`のDBでも、列を誰が作ったかは版のSourceにも適用履歴にも残らないので、`plan-migration`は写像に無い列を削除の計画に入れず、残したことを知らせる（#6964）。
- Mappingの`table`がsnapshotで一意に解決できる非修飾名なら、**解決する**。解決できない宣言は`mappingsWithoutTable`として**落とさず報告**する。

## 5. 独立した期待で確かめたこと

`internal/adoption/build_test.go`は、実装の出力から期待を作らず、手で書いた小さな既存スキーマ（customers／order_lines／orders／audit_log／customer_archive）と受容済みWorldから期待を書いている。

| 試験 | 固定する事実 |
| --- | --- |
| `TestPlanSeparatesEveryAdoptionState` | 4状態が別の語として出る。2本のMappingが列を分け合う表は`modelled`（和集合） |
| `TestTotalsAlwaysSumToTables` | 状態別件数の合計が表数と一致する（数え漏れ・二重計上を許さない） |
| `TestDeclarationsWithoutPhysicalHomeAreReported` | 観測に無い表を指すMappingが消えない |
| `TestEmptyObservationYieldsAnEmptyPlan` | 空DBで`tables`が`nil`でなく空配列、件数は0 |
| `TestCandidateOnlyNeverClaimsAcceptedMeaning` | 空Worldで`modelled`が0、`semanticData`が空 |
| `TestMappingToUnacceptedDataIsItsOwnGap` | 未受容DataへのMappingはdriftでもmodelledでもない（CLIは検証で拒否する） |
| `TestColumnOrderDoesNotCreateFalseDrift` | 列の宣言順の違いをdriftと誤報しない |
| `TestUnqualifiedMappingTableResolvesUniquely` | 一意な非修飾名を「表が無い」と誤報しない |
| `TestAcceptedDataWithoutMappingIsNotMapped` | 受容済みDataだけではmappedにならない |
| `TestMappedDataWithoutBusinessKeyAsksForOne` | mappedでも業務キー未受容なら`author-candidate-key` |

**#6964の判定規則（2026-12-10）**は、上の試験の期待を書き換えたうえで、CLI側の`cmd/tei/cli_adoption_plan_mapping_unit_test.go`が受入1〜4を実測で固定する：列の重ならない2本のMappingが1表を覆えば`modelled`（`mappings`に両方、`mapping`は空）／同じ列を2本が主張すれば`DUPLICATE_PERSISTENCE_COLUMN`で`WORKSPACE_VALIDATION_FAILED`／観測列がMappingに無いのはdriftではなく`unmappedInMapping`／未宣言Dataを指すMappingは`UNKNOWN_PERSISTENCE_SEMANTIC_DATA`で失敗。**負の対照**：C2のdrift条件を「未宣言列もdrift」に戻す変異と、C3の検証呼出しを無効化する変異の両方で、対応する試験がFAILすることを確認した。

Relation側は`internal/adoption/relations_test.go`が、4状態が別の語として出ること、件数の合計が行数と一致すること、**別の結合列を一致としない**こと、参照先が未観測なら`unexplained`、キー列数不一致も`unexplained`、空スキーマで空配列、複合キーの部分保存を`modelled`にしないことを固定する。

CLI側は`cmd/tei/cli_adoption_plan_test.go`が、封筒の`schemaVersion`と計画自身の`schemaVersion`が**別物**であること、未知のDatabaseを**拒否**すること（「移行0件」と読み違えさせない）、実Workspaceで`candidate-only`へ到達することを固定する。

### 5.1 実DBのカタログから端まで通したこと（2026-12-02）

`cmd/tei/cli_adoption_plan_real_db_test.go`は、**実SQLiteファイル**に既存システムの3表を作り、`tei db-introspect`と同じ`provider.Introspect`で実カタログを読んでから計画を計算する。

| 表 | 実カタログの事実 | 期待 |
| --- | --- | --- |
| `main.customers` | 宣言どおり2列 | `modelled`／`none` |
| `main.order_lines` | 既存システムが後から追加した`discount_pct`がある | `mapped-with-drift`／`reconcile-mapping`、`unmappedInMapping=[discount_pct]` |
| `main.shipping_notes` | TEIが未着手 | `candidate-only`／`model-table` |

観測は本物のDBカタログ読みであり、表名・列名・主キーはSQLiteのカタログから来る。**それでもOwner受理・書込み・移行適用ではない**（`authorityLimits`がそれを表明する）。同ファイルの2件目は、`db-introspect`が書くbyteを`adoption-plan -observed`がそのまま読めることを固定する。間に別のsnapshot型を挟むと両者がずれるため。

`adoption-plan`は`isResultEnvelopeCommand`へ登録した。登録しないと引数誤りがstderrへ出て、封筒の`schemaVersion`を確かめる`TestEveryAdvertisedSchemaVersionIsTheEmittedOne`が失敗する（mainで実際に落ちた）。

`schematosemantic.TableDataID`を追加した。表→Data IDの規則は投影側が持ち、`adoption`が同じ規則を書き直して乖離しないようにするためである。

### 5.2 外部EvidenceのCLI入口の独立期待（2026-12-06）

`cmd/tei/cli_adoption_plan_evidence_test.go`は、**解析器の候補集合を手で書き**、その添付結果も手で書いた期待と照合する。候補集合のfingerprintだけは、入力format自身のchecksumなので契約の関数で埋める（添付の実装の出力ではない）。

| 試験 | 固定する事実 |
| --- | --- |
| `TestAdoptionPlanExternalEvidenceAttachesAnalyzerCandidatesPerTable` | 1件の候補が名指す表は`present`、複数が名指す表は`ambiguous`（選ばない）、名指す候補の無い表は`none`。`unmatched`は観測に無い表を指す候補を落とさない。件数は表数と一致する |
| `TestAdoptionPlanExternalEvidenceRequiresTheCandidateSet` | `-candidate-set`無しでは「外部証拠が無い」と答えず、拒否する |
| `TestAdoptionPlanRefusesACandidateSetOutsideTheEvidenceAspect` | 他のaspectは`-candidate-set`を受けない（読まないファイルを渡したのに読んだと読ませない） |
| `TestAdoptionPlanExternalEvidenceRefusesACandidateSetWhoseFingerprintDoesNotMatch` | 内容とfingerprintが一致しない候補集合は拒否する（緩いreaderを足さない） |
| `TestAdoptionPlanExternalEvidenceRefusesAnUnsupportedCandidateSetSchema` | 受理するschemaVersion以外を読み飛ばさない |

この入口は**合成の入力だけ**を確かめている（候補集合は手書き、観測スナップショットはJSON）。実DBの実カタログとの結合は §5.3 のとおり確かめた。

### 5.3 実DBの実カタログと解析器パイプラインの出力の結合（2026-12-06）

`cmd/tei/cli_adoption_plan_evidence_pipeline_test.go`は、**境界をまたぐ2つの実物**を突き合わせる。

- **実DBの実カタログ**: 使い捨てのSQLiteファイルを作り、`tei db-introspect`と同じ`provider.Introspect`で読む。表名・主キーはSQLiteのカタログから来る。
- **解析器パイプラインの実出力**: REA出力**形式**に書いた文書を、実コマンド`tei three-element rea-candidates`で**候補集合ファイル**へ変換し、そのファイルを`adoption-plan -aspect external-evidence`が読む。

期待は手で書いたもの（表ごとの`present`1件／`ambiguous`2件／`none`0件、件数一致、そして**観測に無い表を指す候補が1件も落とされない**こと。`unmatched`の期待は**生産者自身のファイル**から取るので、添付の実装の出力から期待を作っていない）。

同じファイルの別試験`TestAdoptionPlanExternalEvidenceMatchesOnlyWhenTheAnalyzerNamesTheTable`は、**照合が効く範囲**を固定する。解析器のノード名をコード要素名（`customers.Customer`）にすると**全表が`none`、全候補が`unmatched`**になる。推測で付けないことを固定し、§2.5の「照合が効く範囲は狭い」という記述を裏づける。

**実REA 6.8.0による実測（2026-12-07）**: 実在のREA 6.8.0（`rea-agents@6.8.0`）を実ソース（customers/ordersのJSアプリ）に走らせ、その実出力を実コマンド`rea-candidates`で候補集合（22候補）に変換し、`adoption-plan -aspect external-evidence`が実SQLiteの実カタログに添付する通しを測った。**結果: 22候補すべて`unmatched`、表に一致した候補は0件。** これは§2.5に書いた「照合が効く範囲は狭い」の**実測**である。実解析器はコード要素（`jag_node_*`）を名指すので、名前照合では表に付かない。添付はそれを隠さず、表を名指す候補が無いことと、表でないものを名指す22候補が`unmatched`であることを、実出力で確認した。**対応付けの機構（#7232）がない限り、実解析器の出力がDBの表に載ることはない**——それが実測で確かめられた。
### 5.4 既存DBから作ったモデル候補が読めるところまで（2026-12-06）

「既存DBからTEIのモデルを作る」入口は`tei db-introspect -semantic-source`で、**そのフラグの説明は「`tei validate`が読み込めるWorkspaceのsourceテキスト」**と書いている。**この文面を固定する試験が無く、測定すると成り立っていなかった。**

実SQLiteの実カタログで測ったところ、外部キーを持つ表で**生成されたsourceが`tei validate`に拒否された**。

```
semantic/projected.tei:14:14	error	UNKNOWN_SEMANTIC_RELATION_KEY_TARGET_ATTRIBUTE
  relation sqlite.orders.fk_orders_0 refers to unknown target attribute sqlite.customers.customers_customer_id
```

原因は投影の**規則の不一致**である。投影は属性のIDを「修飾済み表名＋列名」で名指す（`main.customers`の`customer_id`は`main_customers_customer_id`）。一方、外部キーの**参照先属性**だけは、外部キーの生フィールド（`ReferencedSchema`＋`"."`＋`ReferencedTable`）から名指していた。**SQLiteのカタログは参照スキーマを持たない**（`internal/database/providers/sqlite/catalog.go`の`ReferencedSchema: ""`）ので、参照先は`customers_customer_id`となり、**どのDataも持たない属性**を指していた。同じ誤りは**診断にも出ていた**。参照先をスナップショットで解決しきれないときだけ`dangling-foreign-key`を出すつもりだったが、生フィールドで引いていたため、**正しい外部キーでも全部「参照先が無い」**と報告されていた。

直したのは投影の1か所である。**参照先は、解決した修飾済み表名で名指す**（Dataのtargetと同じ規則）。診断の引き当ても同じ名前で行う。

| 試験 | 固定する事実 |
| --- | --- |
| `TestProjectNamesTheResolvedTargetAttributeOfAForeignKey` | 参照スキーマの無い外部キーの**参照先属性ID**は、投影が名指す属性ID（`main_parent_id`）そのもの |
| `TestProjectDoesNotCallAValidForeignKeyDangling` | 正しい外部キーは`dangling-foreign-key`に**されない**。診断が「.parent」のような空スキーマの名を名指さない |
| `TestProjectStillReportsAForeignKeyToAMissingTable` | カタログに無い表を指す外部キーは**依然として**報告される（意味のある診断を消さない） |
| `TestRenderedProjectionLoadsWhenTheProviderReportsNoReferencedSchema` | 参照スキーマの無い形でも、**生成されたsourceがWorkspaceとして読めるところまで**行く（loaderの答えで判定する） |
| `TestDBIntrospectSemanticSourceLoadsAsAWorkspaceSource` | **実SQLite**のカタログから作ったsourceが**実Workspaceとして読めるところまで**行く（`tei validate`が読めるとフラグの説明が言っていることの実測） |

### 5.5 同じ観測から、モデル候補も作る（2026-12-06）

§5.4で、**モデル候補が読めるところまで**直した。残る穴は、**入口が実DBに接続することしかできない**ことだった。

```
tei db-introspect -provider postgres -dsn ... > observed.json     # 観測（実DBに接続）
tei adoption-plan -workspace ws -observed observed.json            # 採用計画（保存済みsnapshot）
tei db-introspect -provider postgres -dsn ... -semantic-source     # モデル候補（もう一度実DBに接続）
```

3行目のsnapshotは**1行目と別物**であり得る。限定された環境で観測したsnapshotから採用計画を作っても、モデル候補は**いまのDB**からしか作れない。**計画が指す表と、モデル候補が表す表が、別の瞬間を表す**ことがある。既存資産と共存しながら1表ずつ採用する手順としては、ここが弱点である。

そこで**同じコマンドに`-observed`を足した**。接続とsnapshotは**排他**で、両方を渡すと拒否する（どちらを読んだか曖昧にしない）。snapshotだけなら**投影が無いと拒否**する（ファイルの写し返しに答えるのは無意味）。

**投影の実装は増やさない。** `schematosemantic.Project`と`RenderSource`をそのまま使い、第二の投影規則を作らない。違うのは**来歴**だけである。

**来歴は観測の種別を名指す。** 投影の`Provenance.Source`は`live-introspection`で固定されていたが、保存済みsnapshotの投影がそう名乗ることは、**モデルが表す瞬間についての嘘**になる。よって`Options.Source`で観測の種別を渡せるようにし、保存済みsnapshotの投影は`saved-schema-snapshot`と名乗る。描画されるコメントもそれに続く（liveの文言は変えない）。

| 試験 | 固定する事実 |
| --- | --- |
| `TestDBIntrospectFromASavedSnapshotMatchesTheLiveProjection` | 保存済みsnapshotの投影は、**そのsnapshotを作ったDBの投影と同じモデル**になる（来歴だけが違う）。内容fingerprintも同じ |
| `TestDBIntrospectFromASavedSnapshotRendersSourceThatLoads` | 保存済みsnapshotから描画したsourceは、**`tei validate`に受け入れられる**。かつ「live-introspection」と名乗らない |
| `TestDBIntrospectRefusesAmbiguousInputs` | 接続とsnapshotの両方は**拒否**、投影の無いsnapshotは**拒否**、読めないsnapshotは**拒否** |

**未実施**：**実PostgreSQLでの往復は未実施**（実SQLiteの実カタログで確かめた）。計画と候補を並べて見せる入口は**§5.6で実装した**（`-aspect model-candidate`）。

### 5.6 採用計画と同じ観測から、モデル候補を1つの報告に並べる（2026-12-06）

§5.5で、保存済みsnapshotからモデル候補を作れるようになった。残っていた穴は、**計画とモデル候補が別々のJSON**であることだった。呼び出し側は2つのファイルを表名で突き合わせるしかなく、fingerprintが一致するかも自分で確かめるしかなかった。

そこで`tei adoption-plan -aspect model-candidate`を足した。**同じsnapshotから、計画が走らせるのと同じ投影**を1回だけ走らせ、観測表ごとに1行を返す。

- **行は計画の被覆状態を運ぶ**（`state`）。2つの報告を1つの報告の中で並べるためであり、呼び出し側がfingerprintを照合する必要をなくすためである。`observedFingerprint`も計画と同じものを報告する。
- **行は投影の候補モデルをそのまま運ぶ**（`data`）。属性・候補キー・関係は、投影が名指したものをそのまま。**受理も書込みもしない**。
- **来歴は投影自身のものをそのまま運ぶ**（`provenance`）。
- **投影がDataを作れない表は、行ごとに「作れなかった」と述べる**（`the-projection-derived-no-data-for-this-table`）。落とさない。

**投影の実装は増やさない。** `schematosemantic.Project`を1回呼ぶだけである（計画も同じ1回と同じoptions）。第二の投影規則・新しい正本は作らない。

| 試験 | 固定する事実 |
| --- | --- |
| `TestAdoptionPlanModelCandidateReportsTheProjectionPerObservedTable` | **実SQLiteの実カタログ**から、2表の行ごとに計画の状態と候補モデルが並ぶ。customers（`modelled`）は2属性1候補キー、orders（`candidate-only`）は3属性1候補キー1関係。関係の列対応は投影が名指した属性IDそのもの（`main_orders_customer_id`→`main_customers_customer_id`）。件数（5属性・1関係）は表の合計と一致 |

**未実施**：実PostgreSQLでの往復（実SQLiteの実カタログで確かめた）。**Ownerがこの報告を見る画面**（Studioは未実装）。


## 6. この切片が次に要るもの（順序）

1. **観測の入口**：`-observed`は保存済みsnapshotを読む。`tei db-introspect -provider -dsn`が既にそのJSONを出すので、実DBからの一気通貫は**呼出しの連結だけ**で足りる。ただしそれは実DB接続の検収ではない（DSNと権限が要る）。
   - **観測の入口**：**保存済みsnapshotからTEIのモデル候補を作る入口も足した**（`tei db-introspect -observed <snapshot.json> [-semantic|-semantic-source]`）。接続とsnapshotは排他で、来歴は観測の種別を名指す（§5.5）。**計画と候補を並べて見せる入口も足した**（`tei adoption-plan -aspect model-candidate`、§5.6）。**残るもの**：**実PostgreSQLでの往復**（実SQLiteの実カタログで確かめた）。
2. **候補のレビュー接続**：各`nextStep`が`owner`として既存の窓口（`tei knowledge-data-design-candidate-review`／`tei three-element rea-intake`／`tei db-introspect`）を名指すところまで実装した。**新しい候補型・第二のレビュー票は作らない**。`owner`は参照であって回答ではなく、`doesNotCarry`が「この参照が引き受けないもの」を明示する。実際に候補を流し込んで受理する経路は未実装。
3. **Owner受理の記録**：`modelled`の`author-candidate-key`を、既存のShared Acceptanceで受理する経路。**第二の受理正本を作らない**。
4. **移行段階（Expand/Populate/Transition/Rollout/Contract）**：`-aspect stages`が既存の`releaseplan`段階語への読み替えと`gate`を返すところまで実装した。ただし**関門を満たしたかどうかを判定する機構は未実装**で、段階の進行条件そのもの（何を観測すれば次へ進めるか）は#6584が持つ。
5. **設計資料からのモデル構築**：外部Evidenceの添付（`AttachExternalEvidence`）まで実装した。`reacandidate`の候補集合を観測済みの表ごとに`none`／`present`／`ambiguous`で添え、`unmatched`で観測に無い表を指す候補を報告する。**外部候補は採用状態もゲートも変えない**（試験で不変を固定）。**CLIの入口も足した**（`-aspect external-evidence -candidate-set`）ので、解析器の候補集合とDBの観測が**同じ表の行**に載る。設計資料（`*.tei.md`）と既存ソースの解析を実際に流し込む経路は未実装。設計資料（`*.tei.md`）と既存ソースの解析は、既存の`reacandidate`（外部Evidence→候補）と`knowledgecontext`（Source Index→根拠）が担う。**同じレビュー票へ合流させる**のが次の縦断である。
   - 残るもの：①~~実ソースを読んだREAの実出力を実DBの実カタログと突き合わせる~~**実測済み（2026-12-07、§5.3）**: 実REA 6.8.0の実出力22候補は実カタログにすべて`unmatched`（名前照合では付かないことが実測で確定）。**次の受入は対応付けの機構そのもの（#7232）**。②**候補を既存のレビュー票へ実際に流す経路**（`owner`は参照のままで、受理は出ていない）。③**表の行と候補の対応をOwnerが見る画面**（Studioは未実装）。

## 7. 停止条件

- `candidate-only`を「移行済み」と読ませた場合は停止する。
- 曖昧なMapping（同一表を複数主張）を入力順で解決した場合は停止する。
- 実DB観測・Owner受理・移行適用を行っていない計画を、それらの証拠として引用した場合は停止する。
- この機構のために第二のモデル正本・第二の受理正本・新しいGate Engineを作った場合は停止する。
