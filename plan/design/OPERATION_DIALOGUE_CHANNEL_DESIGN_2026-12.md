# 操作契約から対話チャネルを導出する：GUI・CLI・API・自然言語・音声の共通化（2026-12-02）

- **状態**：参照実装あり（`internal/operations/dialogue_channel.go`、`tei operation-dialogue`）。合成Worldと参照Workspaceの実CLIで確認済み。**製品受入・実音声・実NLU・実HTTP接続は未実施。**
- **この文書の役割**：操作一件の契約（`tei.operations.operation-contract/v0`）から、画面・CLI・HTTP API・自然言語・音声の各入口が必要とする材料を**同じ一つの導出**で作る方式を定める。個別の入口実装の設計は各入口の正本へ置き、ここへ複製しない。
- **正本との関係**：意味の正本は既存の `data`／`capability`／`validation`／`persist` のまま。操作面は[操作面の設計](OPERATION_SURFACE_DESIGN_2026-11.md)、操作一件の契約は[標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)と[保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)が持つ。この文書はそれらの**消費者**の設計であり、新しい正本・新しい列挙値・新しい実行権限を作らない。
- **対象範囲**：操作一件を、複数の入口から同じ意味で駆動するために何を導出するか。**対象外**：音声認識・音声合成・意図分類（NLU）の実装、HTTPのroute/method、画面の配置・遷移、認可・実行・確定結果の観測（既存Ownerが持つ）。

## 1. 解決したい問題

TEIの製品原則は、Web・デスクトップ・モバイル・API・MCP・音声操作を、**同じ上位設計から選べる実行先**として扱う（[製品原則 §実行先](../../product/principles/TEI_PRODUCT_PRINCIPLES.md)）。ADR-0048は、同じ操作を複数の入口へ個別に実装すると「検証の成否・権限・診断・版・再送条件が食い違う」として、共通アプリケーションAPIを採用した（[ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)）。

しかし現行の実装が持つのは、操作面（`tei operations`）、操作一件の契約（`tei operation-contract`）、画面材料（`tei operation-form`）までである。**対話的な入口（自然言語・音声）が何を読めばよいかは、どこにも書かれていない。** そのため次の三つが起きる。

1. **入口ごとに別の意味ができる。** 音声UIを先に作ると、その実装が「どの入力が必須か」「どの結果を確定と呼ぶか」を自前で決める。契約が変わっても音声側は追随しない。
2. **入力の名前が入口ごとにずれる。** 画面は`order_id`、APIは`{"order_id": ...}`、音声は「注文番号」、CLIは能力のパラメータ名。同じ値でも、名前の対応表が入口の数だけ増える。**実測ではCLIだけが別名を使う**（§7）。
3. **言えないことを、できないことと混同する。** 明細の集合や不透明なダイジェストは音声では渡せない。これを「この操作は音声で使えない（存在しない）」と読むと、意味のある操作が消える。逆に黙って代替入力を発明すると、契約にない入力が実行へ届く。

## 2. この文書が定めること

- 操作契約から**対話チャネル**（`tei.operations.dialogue-channel/v0`）を導出する規則。スロット名・促し文・発話テンプレート・確定結果の言い方・入口ごとの対応可否を、一つの関数から決定的に出す。
- 入口の間で**名前を一つにする**規則。スロット名は、画面の入力名・API本文の欄名・自然言語／音声が尋ねる名前と同じである。**CLIは能力のパラメータ名を使うため一致せず、それを隠さずに能力IDを名指す。**
- **対応できないことを、対応できないと名指しする**規則。`unsupported` と「操作が存在しない」を混同しない。

定めないこと。

- 音声認識・音声合成・意図分類の実装と評価。これらは入口側の責務であり、この文書は「何を渡せばよいか」だけを決める。
- 画面の配置・遷移・複数操作の合成（保証境界 U8）。
- HTTPのroute・method・認証（ADR-0048 §7 の未決）。
- 実行の可否・権限・確定結果の観測。対話チャネルは**実行権限を持たない**。

## 3. 契約がすでに持っているもの

`tei operation-contract` は、操作一件について次を返す（[保証境界 §3](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)）。

| 欄 | 内容 | 対話チャネルでの使い方 |
| --- | --- | --- |
| `inputs` | 属性ID・型・必須・不変・役割・保存列 | スロットの型・必須・読み取り専用・役割 |
| `businessKey` | 業務キー | 「どの行か」を尋ねるスロットの識別 |
| `rules` | 規則のIDと種類 | 画面と発話の直前に出す注意 |
| `outcomes` | 確定結果の名前とペイロード | 実行後に何と言うか |
| `updateScope` | 更新してよい属性（未導出なら理由） | 編集可能なスロットの範囲 |
| `detailSet` | 明細の関係・対象・防具・確定記録（未導出なら理由） | 集合スロット。音声では渡せないと名指す |
| `authorityLimits` | 実行権限でないことの明示 | そのまま引き継ぐ |

**足りないのは意味ではなく、言い方である。** どの入力をどの順に尋ね、何と言って確認し、何と言って結果を返すかは、契約に無い。これを入口ごとに書くと、上の問題1・2が戻る。

## 4. 導出する型

```go
const DialogueChannelSchemaVersion = "tei.operations.dialogue-channel/v0"

type DialogueChannel struct {
	SchemaVersion   string              `json:"schemaVersion"`
	Effect          string              `json:"effect"` // read-only
	Operation       string              `json:"operation"`
	Kind            string              `json:"kind"`
	Target          string              `json:"target"`
	Title           string              `json:"title"`
	Slots           []DialogueSlot      `json:"slots,omitempty"`
	Utterances      []DialogueUtterance `json:"utterances,omitempty"`
	Outcomes        []DialogueOutcome   `json:"outcomes,omitempty"`
	Projections     []ChannelProjection `json:"projections"`
	AuthorityLimits []string            `json:"authorityLimits"`
}

type DialogueSlot struct {
	Name     string   `json:"name"`   // CLI -input 名・画面の name・API の欄名と同じ
	Label    string   `json:"label"`
	Type     string   `json:"type,omitempty"`
	Required bool     `json:"required"`
	ReadOnly bool     `json:"readOnly,omitempty"`
	Key      bool     `json:"key,omitempty"`
	Values   []string `json:"values,omitempty"`
	Role     string   `json:"role,omitempty"` // detail-set / detail-digest
	Prompt   string   `json:"prompt"`
}

type DialogueUtterance struct {
	Channel  string   `json:"channel"` // natural-language / voice
	Template string   `json:"template"`
	Slots    []string `json:"slots,omitempty"`
}

type DialogueOutcome struct {
	Outcome      string `json:"outcome"`
	Message      string `json:"message"`
	Confirmation string `json:"confirmation"`
}

type ChannelProjection struct {
	Channel       string   `json:"channel"` // gui-form / cli / http-api / natural-language / voice
	Name          string   `json:"name"`
	Support       string   `json:"support"` // derived / unsupported
	Reason        string   `json:"reason,omitempty"`
	DeferredSlots []string `json:"deferredSlots,omitempty"`
}
```

`BuildDialogueChannel(world, applicationID, operationID)` は `BuildOperationForm` の結果だけを読む。Worldを読み直さない。これにより、画面材料と対話材料が**同じ契約の同じ読み**から出ることが型で保証される。

## 5. 導出規則

**決定性。** スロットは`Name`昇順、`projections`は`gui-form`・`cli`・`http-api`・`natural-language`・`voice`の固定順、`utterances`は自然言語→音声の固定順。マップの反復順や宣言順を意味にしない。

**スロット。** `form.fields` を写す。`Prompt` は役割で決める。

| 条件 | Prompt |
| --- | --- |
| `role == "detail-set"` | 明細の集合は画面で指定する（`label`） |
| `role == "detail-digest"` | 明細ダイジェストは画面で指定する（`label`） |
| 値の集合がある | `label` を次から選ぶ: `values` |
| それ以外 | `label` を入力する |

**発話。** 種別ごとの固定文にする。自然言語は「`target` の一覧を表示する」「`target` を登録する」のように目的語を伴い、音声は「`target` の一覧」「`target` を登録」のように短くする。`slots` には、その文が実際に尋ねるスロットだけを列挙する（一覧と登録は空、参照はキー）。

**確定結果。** `form.actions` を写し、`confirmation` は `message + "。よろしいですか"` とする。**契約に無い結果を足さない。**

**入口ごとの対応。**

| 入口 | 名前 | 対応 | 理由 |
| --- | --- | --- | --- |
| `gui-form` | `tei operation-form -operation <id>` | derived | 既存の画面材料 |
| `cli` | `tei view -command <id> -input <name>=<value>` | derived。書込みで束縛された能力が無ければ unsupported | 既存の実行入口。能力が無い書込みは受信者が居ない |
| `http-api` | 操作ID | derived。CLI と同じ条件で unsupported | **要求・応答のスキーマは`tei operation-api`が同じ契約から導出済み**。route/methodは未決（ADR-0048 §7）で、両投影がそれを明記する |
| `natural-language` | 発話テンプレート | derived | 集合・ダイジェストは画面へ委ねる（`deferredSlots`） |
| `voice` | 発話テンプレート | 条件付き | 集合・ダイジェストを1件でも持つなら`unsupported`。書込みで確定結果が宣言されていなければ`unsupported` |

**束縛の無い書込みは、能力の欠落として名指す。** 参照Workspaceの`roster`で実際に観測した。操作面は`roster.create.school.class`を導出するが、その書込みを実行する能力は宣言されていない（`operation-contract`の`binding`が空）。この状態で`cli`／`http-api`／`natural-language`／`voice`を`derived`と報告すると、入口は**受信者の居ない要求**を送ることになる。したがって実行を伴う四入口は`unsupported`とし、理由に「この書込みを束縛する能力が宣言されていない」と書く。操作自体が存在しないのではないので、`gui-form`（何を入力するか）は`derived`のままである。**対応可否は入口ごとの実行到達性であり、操作の存在ではない。**

## 6. なぜ「unsupported」を返すのか

**「音声で使えない」と「操作が存在しない」は別である。** 明細の集合を音声で読み上げて確認するのは、値の取り違えを検出できない。不透明なダイジェストを発話で受け取るのは、桁の聞き間違いを検出できない。だから音声入口は、その操作を**画面へ引き渡す**。引き渡す先は`gui-form`であり、同じ契約から導出されているので、尋ねる内容は一致する。

書込みで確定結果が宣言されていない場合も同じ理由で`unsupported`にする。何が起きたかを言えないまま「完了しました」と言うのは、契約に無い確定を発明することになる。

`unsupported` は空の結果ではなく、理由と、引き渡すスロット名を持つ。読み手は「この操作は音声から駆動できない」と「この操作は存在しない」を区別できる。

## 6.1 会話の手順も契約から導く（ターン計画）

チャネルの対応可否だけでは、入口を実際に動かせない。**どの値を、どの順に尋ね、いつ確認し、何を報告するか**が要る。これも入口ごとに書くと、問題1・2が戻る。そこで同じチャネルから**ターン計画**（`tei.operations.dialogue-turn-plan/v0`）を導く。

| ターン | 内容 | 由来 |
| --- | --- | --- |
| `ask:<slot>` | スロット1件を尋ねる。1ターンに1スロットだけ | 契約の入力。任意スロットも尋ねる（「値なし」も答えであり、無言を「未入力」と読み替えない） |
| `confirm` | 送る前の確認 | 書込みは「入力した内容で実行します。よろしいですか」、読み取りは「入力した条件で読み取ります。よろしいですか」 |
| `report:<outcome>` | 確定結果の報告 | 契約の`outcomes`。宣言が無ければ報告ターンも無い |

**計画は実行しない。** 最後のターンは報告であり、操作を走らせるターンは無い。実行は既存のコマンド経路（`tei view -command`）が持つ。計画は「確認済みの入力」までで止まる。

**書込みと読み取りの確認文を分ける。** 参照Workspaceで実CLIを動かしたとき、読み取りの確認文が「実行します」になっていた。読み取りは記録を変えないので、これは誤誘導である。「読み取ります」に分け、理由も分けた（`TestDialogueTurnPlanConfirmsAReadAsAQuestion`）。

**unsupportedチャネルには計画を作らない。** 送れないもののために入力を集めさせない。`-dialogue-channel voice`で明細付き一括保存を指定すると、実CLIでは`channel "voice" cannot drive ...: a voice channel cannot supply detail_digest, enrollments; use the screen for those slots`で停止する。

## 6.2 生の値をスロットへ束縛する
発話やフォームから来た生の値は、そのまま実行入力にはならない。**スロットの宣言に照らして受け入れるか拒否するか**を返す（`tei.operations.dialogue-binding/v0`）。

| 条件 | 結果 |
| --- | --- |
| 画面供給のスロット（`detail-set`／`detail-digest`） | 拒否。「画面から供給する」と理由を返す |
| 読み取り専用スロット | 拒否。契約が編集可能入力として出していない |
| 必須スロットに空値 | 拒否 |
| 任意スロットに空値 | 受理（「値なし」は答え） |
| 宣言された値集合に無い | 拒否。宣言値の一覧を理由に含める |
| 宣言された型と綴りが合わない（整数・小数・真偽） | 拒否。型名と値を理由に含める |
| 未知の型 | 受理。型を知らないことは値に反対する証拠ではない |

**値を強制変換しない。** `4.2` を整数スロットへ丸めたり、`yes` を `true` と読んだりしない。束縛は「その値がそのスロットの値になり得るか」だけを言い、業務規則の充足（`rules`）は読み書きの時点で既存の評価が決める。

**尋ねていないスロットへの答えはエラー。** `nextDialogueTurn`は、計画に無いスロット名を無視せず拒否する。誰も尋ねていない答えを保持すると、別のスロットへ束縛されたことになる。

## 6.3 入口が起動時に読む索引（アプリケーション単位）

操作一件のチャネルだけでは、対話入口を起動できない。人はまず発話し、そのあとに操作が決まる。ところが操作一件の導出は**操作IDを引数に要求する**ので、「何が言えるか」を先に知る手段が無かった。

そこで、アプリケーション一つとチャネル一つの組合せに対して索引（`tei.operations.dialogue-index/v0`）を導く。

| 欄 | 内容 |
| --- | --- |
| `entries[]` | このチャネルが駆動できる操作。`phrase`（その操作の言い方）、`slots`、画面供給の`deferredSlots` |
| `ambiguousTargets[]` | 同じ対象を複数の操作が名指す場合。対象・操作一覧・種類一覧・解決手段 |
| `unsupported[]` | このチャネルが駆動できない操作と、チャネルが既に述べた理由 |

**曖昧なのは文ではなく対象である。** 実測した。`reference/model-driven-pattern/workspace` の `roster` と `courses` で、自然言語・音声の両チャネルとも**完全一致の文の衝突は0件**だった（2アプリ×2チャネルで、句は操作と1対1: 15/15・14/14・15/15・14/14）。発話は種別と対象から作られ、操作IDも種別＋対象なので、**句の衝突は構造的に起きない**。したがって句から操作を引いてよい。

一方で**対象は共有される**: `school.student` には4操作（list・read・create・update）、`school.course` には3操作（list・read・save_collection）が名指す。索引は**対象が同じこと**を曖昧として示し、「どの種類か」を解決手段として名指す。

**発話を持たない入口の句は空にしない。** `cli`・`gui-form`・`http-api` は発話を持たないので `phrase` が空になるが、空文字を「句」として扱うと全件が同じ句に見え、句から操作を引く呼び手が誤って一致する。`phraseDerived: false` で「この入口は発話を持たない」と明示する。

**言えないことも索引に残す。** 同じ `roster` で、自然言語チャネルは15操作を駆動でき、10操作を駆動できない（全て束縛能力の無いcreate/update）。索引がこれを落とすと、「このアプリケーションは15操作しかない」と読まれる。

```console
$ tei operation-dialogue-index -workspace reference/model-driven-pattern/workspace \
    -application roster -dialogue-channel natural-language -dialogue-format text
roster / natural-language
  effect: read-only
  言えること:
    - roster.read.school.class
      phrase: キー class_id で school.class を表示する
      slots: class_id
  ...
  曖昧な対象:
    - school.student <- create, list, read, update
      operations: roster.create.school.student, roster.list.school.student, ...
      resolve by: the operation kind (list, read, create, update, save_collection) or the operation ID
  言えないこと:
    - roster.create.school.class (create): no declared capability binds this write, so no channel can execute it yet
```

## 7. 入口の間で名前を一つにする（ただしCLIは別名を使う）

**スロット名は、画面の入力名とAPI本文の欄名と同じ名前である。** これは既存の `operation-form` が使っている規則（属性IDの最後の区切り以降）をそのまま使い、新しい命名規則を作らない。

```text
契約の attribute            sales.order.order_id
  └ スロット名（ローカル名）    order_id
      ├ 画面       <input name="order_id">
      ├ API本文    {"order_id": 1001}
      └ 音声/NL    「orderId を入力する」の対象
```

**CLIはこの名前を使わない。実測でそう分かった。** `tei view -command` の `-command` は**能力ID**を取り、`-input` の名前はその**能力のパラメータ名**である。属性のローカル名ではない。

```console
$ tei view -workspace examples/first-capability-effect -application request_log \
    -pattern request_log.create_request -format json
... "capability":"intake.request.create","inputs":[{"name":"request","type":"intake.request"}]
```

能力 `intake.request.create` のパラメータ名は `request` であり、属性のローカル名（`requestId`、`summary`）とは別である。さらに、導出された操作ID（`roster.create.school.class` など）を `-command` に渡しても拒否される。**導出された操作はCLIの実行単位ではない。**

したがって`cli`の`name`は、能力がある場合はその能力IDを名指し、`reason`で「`-input`の名前は能力のパラメータ名であり、スロット名ではない」と明示する。能力が無い場合は`unsupported`とする（CLIは能力を走らせるのであり、名指す能力が無い）。

| 入口 | 名指すもの | スロット名と一致するか |
| --- | --- | --- |
| 画面 | `name`属性 | **一致する** |
| API本文 | 欄名 | **一致する**（routeは未決） |
| 自然言語・音声 | スロット名 | **一致する** |
| CLI | 能力ID＋能力のパラメータ名 | **一致しない**（能力の宣言が別にある） |

**この不一致は隠さない。** 名前が一致しない入口を「一致する」と書くと、対話側が集めた値をCLIへそのまま渡して失敗する。`unsupported`と理由、または能力名の明示で、読み手が対応表を書けるようにする。

**対応表は宣言から導く。** 能力のパラメータ名と属性の対応は、Command Patternの`input <param> <attribute>`宣言が既に持っている。`DialogueChannel.parameterNames`は、**名前が食い違う組だけ**を「スロット名 → パラメータ名」で返す（一致する組は省く。空の対応表が「名前は同じ」を意味する）。

実測した食い違いの例:

```text
examples/xtea-lowcode/applications/order-entry/patterns/order-record.tei
  input order sales.order.order_id
```

パラメータ名は`order`、属性のローカル名は`order_id`。6つのCommand Patternのうち、この1件だけが食い違う（残り5件は名前が同じ）。**食い違いは例外だが起きる**ので、名前が同じであることを前提にしない。

Command Patternの宣言が無い能力は、そもそもCLIから実行できない。その場合は対応表を返さず、`cli`の対応可否が`unsupported`になる。

## 7.1 会話の状態を持ち、実行入力まで渡す

チャネル・ターン計画・値の束縛が揃っても、**集めた値をどの名前で実行経路へ渡すか**を持つ状態が無ければ、入口は自前で集めるしかない。そこで会話の状態（`tei.operations.dialogue-session/v0`）を導く。

```console
$ tei operation-dialogue-session -workspace reference/model-driven-pattern/workspace \
    -application roster -operation roster.read.school.class \
    -dialogue-channel natural-language -dialogue-answer class_id=C1 -dialogue-format text
roster.read.school.class / natural-language
  effect: read-only
  答えた:
    - class_id = C1
  次のターン: confirm [confirm]
    prompt: 入力した条件で読み取ります。よろしいですか
  実行に渡す入力:
    - class_id = C1
  cli: -input class_id=C1
```

| 規則 | 理由 |
| --- | --- |
| 拒否された値は保持しない | `Accepted` を無視した呼び手が誤った値で走らない |
| 二度目の答えは上書きせず拒否 | 最初に言った値を失わない |
| 尋ねていないスロットへの答えはエラー | 別のスロットへ束縛されたことになる |
| 全スロットが揃うまで`inputs`を返さない | 部分集合は実行可能な要求ではない |
| `unsupported`のチャネルでは開始しない | 送れないもののために値を集めない |
| **操作を実行しない** | `inputs`は既存コマンド経路へ渡すもの。新しい経路を作らない |

対応表（§7）は、全スロットが揃ったときに`inputs`へ適用する。`customer_id`→`customer`の組があれば、`inputs`には`customer`が載る。

**起動時索引（§6.3）の各項目も対応表を運ぶ。** 索引から起動した呼び手が、値をCLIへ渡す名前を知るためにもう一度チャネルを導出し直さずに済む。

## 7.2 五つの入口が同じ契約から導かれることの実測

「共通化」は、五つの入口が**同じ操作集合を知り、制約の分だけ違う**ことで確かめる。参照Workspace（`reference/model-driven-pattern`、application `roster`、導出25操作）で測った。**§7.6（command pattern の要否）の修正後に再測した値である。**

| チャネル | 駆動 | 拒否 | 駆動する種別 |
| --- | --- | --- | --- |
| `gui-form` | **25** | 0 | list 6・read 6・create 6・update 6・save_collection 1 |
| `cli` | **12** | 13 | list 6・read 6 |
| `http-api` | 15 | 10 | list 6・read 6・create 1・update 1・save_collection 1 |
| `natural-language` | 15 | 10 | 同上 |
| `voice` | 14 | 11 | save_collection が外れる |

**読み方。**

- `gui-form` は0件拒否する。**表示は実行の主張ではない**ので、まだ実行できない操作の入力材料も出せる。
- `http-api` と `natural-language` は**完全に一致**する（15）。片方だけが制約を名乗る状態は、実装の不足か過剰拒否である。
- `cli` は3件少ない（12）。実測した追加の拒否は、**束縛された能力に command pattern が無い**書込み3件（`school.student.register`/`save`/`school.enrollment.save_all`）である。`tei view -command` は能力を宣言された pattern を通じて走らせるので、pattern が無い書込みに「実行できる」と報告するのは過剰な derived である（§7.6）。
- `voice` は save_collection が外れる。明細集合とダイジェストを要求し、音声では渡せないため（§6）。
- `http-api`/`natural-language` の拒否10件はすべて**束縛能力の無い書込み**（create/update）。`cli` の拒否13件は、この10件＋pattern が無い3件である。

### 実装で見つけた過剰拒否

当初の`cli`は「能力が無ければ実行できない」と判定し、**25操作中3しか駆動できない**と報告していた。しかし実測すると:

```console
$ tei view -pattern roster.class_roster -format json
{"ok":true, "result":{...}}          ← 能力なしで応答する
```

**読み取りは能力を必要としない。** pattern や Database Contract Query を直接解決するからである。能力が要るのは書込みだけ。この誤りを直した結果、`cli`は3→15になり、他2チャネルと一致した。

**この種の過剰拒否は、入口の実装ではなく導出の誤りである。** 導出が「実行できない」と言えば、入口は正しく従ってしまう。だから整合を測る試験を置く（§9）。

## 7.3 型定義も一つの読み方にそろえる

**宣言された型（`type AttemptCount from std.integer` など、primitiveへの別名）は、入口ごとに解決の仕方が違った。** これは実測で見つけた共通化の欠落である。

`operation-api` は別名連鎖を primitive まで辿って JSON Schema を出す（`internal/operations/operation_api.go` の `primitiveOf`）。一方、画面の control と音声の綴り検査は**宣言された型をそのまま** switch していた。その結果、`std.integer` の別名である `customer.attempt_count` は:

| 入口 | 別名を見たときの読み |
| --- | --- |
| `operation-api` | `integer`（別名連鎖を解決済み） |
| `operation-form`（画面） | `text`（フリーテキスト入力） |
| 音声の値束縛 | 検査なし（`"forty"` が受理される） |

同じ型定義から、入口ごとに異なる意味ができていた。**これは「入口ごとに別の意味ができる」の型版である。**

だから、解決を一箇所にそろえる。`controlFor` と `dialogueSlotFor` は、`operation-api` が使うのと同じ `primitiveOf` で宣言型を primitive まで解決してから読む。別名であっても、画面は number 入力を出し、音声は数値の綴りを検査し、APIは integer を出す。**逆に、宣言された型そのもの（`DialogueSlot.Type`・`FormField.Type`）は別名のまま残す。** 別名はWorkspaceが書いた業務上の意味であり、入口がそれを primitive に読み替えるのは追加の読みであって、意味の置き換えではない。

未解決の型は「証拠でない」として扱う。既存の規則（未知の型に文法を発明して拒否しない）を変えない。未解決のときは画面も text を出し、音声も検査しない。

受入は `TestEveryChannelReadsTheSameTypeDefinition`（`internal/operations/probe_type_shape_test.go`）。宣言型が `std.integer` の別名である属性について、画面のcontrolが `number` になり、音声が `forty` を拒否して `3` を受理することを、3入口を同じWorldから導出して確かめる。`TestTheDeclaredTypeStaysTheDeclaredType` は解決が**別名を置き換えない**ことを固定する（置き換えるとWorkspaceの語彙が消える）。

## 7.4 読み取りが使う画面（pattern）も宣言から名指す

読み取りは `tei view -pattern <id>` で走り、能力を必要としない（§7.2）。しかしチャネル導出は当初、`cli`の名前に `<pattern>` というプレースホルダーを置き、理由に「どのpatternで読むかは呼び手の選択」と書いていた。**これは共通化の残りだった。** Workspaceは既に、どのpatternがどのDataを読むかを宣言している:

```text
reference/model-driven-pattern/workspace/applications/roster/patterns/ranked-students.tei
  pattern roster.ranked_students browse { data school.student ... }
```

だから導出は、**対象Dataを読むと宣言されたpatternを、pattern-ID順で名指す**（`ChannelProjection.viewPatterns`）。実測:

| 操作 | 導出したviewPatterns | 根拠の宣言 |
| --- | --- | --- |
| `roster.list.school.student` | `roster.ranked_students` | browse patternの`data` |
| `roster.list.school.class` | `roster.class_roster` | header-detail patternの`relation`（`school.class.students`が`school.student`へ向く） |

**名指したpatternは実在して走る。** 上の2件を `tei view -pattern <導出値> -application roster` で実行すると、どちらも `ok:true` で view を返す。プレースホルダーだった `name` は、1件目の宣言patternを載せる。宣言が無いDataは理由に「この導出の外で選ぶ」と書き、patternを発明しない。

受入は `TestTheCLIProjectionNamesTheDeclaredReadingPatterns`・`TestTheCLIProjectionReadsThroughThePatternName`・`TestAReadWithoutADeclaredPatternSaysSo`（`internal/operations/dialogue_view_patterns_test.go`）。

## 7.5 実行後の報告の言葉も契約から読む

ターン計画は `report:<outcome>` を持つ（§6.1）が、**入口が実行後に「何と言えばよいか」を読む道が無かった。** セッションは確認済み入力で止まり、実行は既存経路が持つ。実行の答え（`created`・`duplicate` など）を入口が受け取った後、その言葉を契約から読むAPIが要る。

だからセッションに `Report(outcome)` を置く。**契約の確定結果だけを返し、宣言の無い結末は語彙とともに拒否する。** 宣言の無い「完了しました」を言うのは、契約に無い確定を発明することである（§6）。実行の成否を判定するのは既存経路であり、`Report` は言葉を供給するだけである。

**参照実装では、報告は会話の完了後に限る。** 未完了の会話で報告の言葉を言うと、実行が起きたかのように聞こえる。参照UIは実行しないので、全スロットが埋まるまで `-report` を拒否する（`TestReferenceDialogueUIReportsOnlyAfterCompletion`）。

実測（`reference/model-driven-pattern/workspace` の `roster.create.school.student`、音声チャネル）:

```console
$ reference-dialogue-ui ... -say "school.student を登録" \
    -answer "student_id=S9,class_id=C1,full_name=Ada,score=80,status=active" -report created
  cli: tei view -input class_id=C1 -input full_name=Ada -input score=80 -input status=active -input student_id=S9
  報告: created (Student)
```

未完了では `the conversation is not complete; score is still to answer` で停止する。**これは実音声・実NLU・実実行の観測ではなく、導出された言葉の往復である。**

## 7.6 書込みの実行経路（command pattern）も宣言から確かめる

書込みの `cli` 投影は、**能力が束縛されていれば** `tei view -command <capability>` を名指していた。しかし実測すると、`tei view -command` は能力を**宣言された command pattern を通じて**走らせる（`view -command requires -pattern`）:

```console
$ tei view -workspace reference/model-driven-pattern/workspace -application roster \
    -command school.student.register -input student=... -format json
{"ok":false,"error":{"code":"INVALID_ARGUMENT",
 "message":"view -command requires -pattern: a command is read within its pattern"}}
```

roster アプリケーションは command pattern を1件も宣言していない。つまり `roster.create.school.student` は能力 `school.student.register` に束縛されていても、**CLIから実行する経路が宣言されていない**。この状態で `derived` と報告するのは、§7.2が直した「過剰拒否」の逆の**過剰な derived** である。走らないコマンドを発行させる点で同じ失敗パターンである。

だから、束縛に加えて**実行経路の宣言**を確かめる:

| 条件 | `cli` 投影 |
| --- | --- |
| 束縛あり + command pattern が能力を宣言 | `derived`。`-command <capability>` を名指す |
| 束縛あり + command pattern が無い | `unsupported`。理由に能力IDと「宣言された実行経路が無い」 |
| 束縛なし | `unsupported`（従来どおり） |

**この制約はCLI固有である。** `http-api` は要求・応答スキーマの導出であり route は未決、`natural-language` は発話と材料の導出であり、どちらも command pattern を要求しない。だから3実行チャネルの完全一致は崩れ、§7.2の実測は `cli` 12・`http-api`/`natural-language` 15 になる。**これは入口ごとの実行到達性の違いであり、操作集合の不一致ではない**（整合の試験は cli ⊆ http-api を固定する）。

受入は `TestTheCLIProjectionDemandsACommandPatternForAWrite`（`internal/operations/dialogue_command_pattern_test.go`）。実測した駆動数（§7.2）はこの修正後に再測した値である。

## 8. 防ぐ失敗

| 失敗 | この設計での扱い |
| --- | --- |
| 音声UIが必須入力を自前で決める | スロットの`required`は契約から来る。音声側に既定値を置く場所が無い |
| 入口ごとに入力名がずれる | 画面・API・自然言語・音声はスロット名を共有する。**CLIは能力のパラメータ名を使うので一致しない**が、能力IDを名指しして理由に書く。一致しないことを黙らない |
| 言えない入力を黙って代替する | `unsupported`と`deferredSlots`で名指し、画面へ渡す |
| 確定していない結果を「完了」と言う | `outcomes`が空の書込みは`unsupported` |
| 対話チャネルを実行許可と読む | `authorityLimits`に「実行権限でない」を必ず載せる |
| 画面材料と対話材料が別の意味になる | 対話チャネルは`BuildOperationForm`の戻り値だけを読む |

## 9. 参照実装と試験

`internal/operations/dialogue_channel.go`（チャネル導出）、`internal/operations/dialogue_turn.go`（ターン計画・値の束縛）、`internal/operations/dialogue_session.go`（会話の状態）、`internal/operations/dialogue_index.go`（起動時索引）、`cmd/tei/cli_operation_dialogue*.go`（`tei operation-dialogue` / `-index` / `-session`）、`tools/reference-dialogue-ui`（自然言語入口の参照実装）。

| 試験 | 固定する内容 |
| --- | --- |
| `TestDialogueChannelIsAConsumerOfTheContract` | スキーマ版・effect・スロット名と必須/キー・促し文・確定結果・authorityLimitsが契約の消費者であること |
| `TestDialogueChannelNamesTheSameThingOnEveryChannel` | 5つの入口の固定順、CLI名に能力ID、API名が操作ID、自然言語と音声が`derived` |
| `TestDialogueChannelNamesAnUnboundWriteAsAGap` | 束縛能力の無い書込みで、実行を伴う四入口が`unsupported`と理由を返し、`gui-form`は`derived`のままであること |
| `TestTheCLIProjectionDoesNotRequireACapabilityForARead` | **読み取りは能力なしで`derived`**（`tei view`はpatternを直接解決する）、束縛の無い書込みは`unsupported`のままであること |
| `TestTheCLIProjectionDemandsACommandPatternForAWrite` | **束縛された能力に command pattern が無い書込みは`unsupported`**（`view -command`は能力をpatternを通じて走らせる）。走らないコマンドを発行させない |
| `TestDialogueChannelCarriesTheCapabilityParameterNames` / `...OmitsTheParameterMapWhenNamesAgree` | 名前が食い違う組だけを対応表に載せ、一致する組は省くこと |
| `TestDialogueChannelStatesAVoiceGapForADetailSet` | 明細集合を持つ一括保存で、音声が`unsupported`、自然言語が`deferredSlots`に明細を挙げること |
| `TestDialogueChannelIsDeterministic` / `...RejectsAnUnknownOperation` | 決定性と、未知の操作を空の答えにしないこと |
| `TestEveryChannelDerivesFromTheSameContract` | **5入口が同じ操作集合を知り、実行3チャネルが完全一致し、voiceが真部分集合であること**（§7.2の実測値を期待として置く） |
| `TestTheExecutingChannelsRefuseExactlyTheUnboundWrites` | 実行チャネルの拒否が束縛能力の無い書込みだけであり、駆動する書込みは必ず束縛を持つこと |
| `TestDialogueTurnPlanAsksOneSlotPerTurn` / `...HasNoConfirmForASlotlessOperation` | 1ターン1スロット、確認の後に報告、実行ターンが無いこと。スロットの無い`list`は確認ターンも持たないこと |
| `TestDialogueTurnPlanRefusesAnUnsupportedChannel` / `...RefusesAnUnknownChannel` | 送れないチャネルに計画を作らないこと |
| `TestNextDialogueTurnRefusesAnUnknownSlot` / `...MovesToConfirmWhenEverySlotIsFilled` | 尋ねていない答え・二重回答を拒否し、全スロット充足後に確認へ移ること |
| `TestBuildDialogueBindingRefusesAValueItCannotBind` / `...ChecksTheDeclaredPrimitiveType` | 画面供給・読み取り専用・必須空値・値集合外・型の綴り不一致の拒否と理由、未知型を拒否しないこと |
| `TestDialogueTurnPlanConfirmsAReadAsAQuestion` / `...IsDeterministic` | 読み取りの確認文が「実行します」にならないこと、決定性 |
| `TestDialogueSession*`（7件） | 拒否値を保持しない・二重回答を拒否・部分集合で入力を返さない・対応表を適用すること・スロット無しは開始直後に完了 |
| `TestDialogueSessionReportsTheDeclaredOutcome` / `...RefusesAnUndeclaredOutcome` | 実行後に**契約が宣言した報告の言葉**を返すこと、宣言の無い結末を報告しないこと |
| `TestDialogueIndex*`（7件） | 起動時に何が言えるか、対象レベルの曖昧さ、言えない操作の保持、句の一意性、対応表の運搬 |
| `tools/reference-dialogue-ui` の5件 | 導出が公開した全句がその句を公開した操作へ一致すること、未知の句を代案つきで拒否すること、チャネルごとの句が別であり混ざらないこと、**報告は会話完了後のみで、契約の結末語彙から出ること** |

**参照Workspaceでの観測（合成ではない）。** `reference/model-driven-pattern/workspace`の`roster`に対して実CLIを実行し、次を確認した。

- `roster.save_collection.school.course`: `detail-set`と`detail-digest`を持つため`voice: unsupported`（理由に両スロット名）・`natural-language: derived`（`deferredSlots`に両スロット）・`gui-form`/`cli`/`http-api: derived`
- `roster.create.school.class`: 束縛能力が無いため実行を伴う四入口が`unsupported`、`voice`は確定結果の宣言が無いことも理由
- `roster.read.school.class -dialogue-channel natural-language`: スロット1件のask、続いて読み取りの確認ターン。書込みの「実行します」は出ない
- `roster.list.school.class`: スロットが無いのでターンも確認も持たない
- `roster.save_collection.school.course -dialogue-channel voice`: `channel "voice" cannot drive ...; use the screen for those slots` で停止し、計画を作らない
- 5チャネルの駆動数: `gui-form` 25・`cli`/`http-api`/`natural-language` 15・`voice` 14（§7.2）

**参照実装での観測。** `tools/reference-dialogue-ui` を実Workspaceに対して動かし、次を確認した。

- 索引の句を言うと、会話が始まり、スロットを尋ね、答えを受けて、既存経路の入力を表示する
- 知らない句は代案つきで拒否する
- 音声チャネルでは `save_collection` が**自動的に**出ない（参照実装はこれをコーディングしていない）

**これは実PostgreSQL・実音声・実HTTPを経由した観測ではない。**

これらは**合成のWorld**または**参照Workspaceの実CLI**に対する局所試験である。実PostgreSQL・実音声・実NLU・実画面での一致は、この文書の成果ではない。

## 10. 効果仮説と撤回条件

**可能になること。** 一つの操作について、五つの入口が同じスロット名・同じ必須・同じ確定結果を読める。入口を増やすときに、意味を書き直さずに「どの入口が対応でき、できない理由は何か」を読める。

**観測。**

| 指標 | 測り方 | 現状 |
| --- | --- | --- |
| 入口ごとの意味の重複 | 同じ操作を2入口へ足すときに書いた意味の行数 | **測定済み（2026-12-06）**: 自然言語入口の参照実装（`tools/reference-dialogue-ui/main.go`、266行）は、Data名・スロット名・促し文・確定結果を1行も持たない（業務語彙のリテラル0行、試験を除く）。5入口を個別に実装した場合に入口ごとに書いていた意味を、この実装は1行も書いていない |
| 名前のずれ | スロット名と`-input`名・API欄名の不一致件数 | 0（試験で固定） |
| 言えないことの可視化 | `unsupported`の件数と、その理由が名指しされているか | **測定済み（2026-12-06）**: 参照Workspaceのrosterで全5チャネルの拒否は49件、理由が空のものは**0件**（`TestEveryChannelDerivesFromTheSameContract` が理由の存在を、`TestTheDriveCountsMatchTheDesignDocument` が件数を固定する） |
| 入口間の同値性 | ADR-0048 §5 のT01〜T13を同じ操作で通せるか | 未実施（§11.4） |

**撤回条件。**

- 五つの入口のうち三つ以上で`unsupported`が常態になり、理由が「画面へ委ねる」だけになる場合は、`projections`を廃止し、スロットと確定結果の導出だけを残す。
- 実装した音声入口が、`deferredSlots`を無視して代替入力を発明する例が出た場合は、`voice`の対応可否を`unsupported`固定にする。
- 固定文言のテンプレートが、多言語化（`std.message`）と両立しない場合は、テンプレートを文言ではなくメッセージIDの参照へ変える。

## 11. 未決

1. **HTTP route/method**。`http-api`の`Name`を操作IDに留めている。routeを決めるのはADR-0048 §7の未決であり、この文書は決めない。**要求・応答のスキーマは`tei operation-api`（`tei.operations.operation-api/v0`）が同じ契約から導出しており、`http-api`の理由文はそこを指す。** スキーマが導出済みであることと、routeが決まっていることを混同しない。
2. **発話テンプレートの多言語化**。現在は日本語の固定文。`std.message`のメッセージIDへ移すか、入口側の翻訳に委ねるかは未決。
3. **実音声・実NLUの接合**。どのASR/TTS/NLUを前提にするかを決めていない。決めるまでは、この文書の`voice`対応は「発話で渡せるか」の判定に留まる。

   **音声チャネル向けの対話を参照CLIで確認した（2026-12-06）。** リポジトリのルートから次のコマンドを実行すると、`roster` の登録操作について、入力値と契約から導出した結果文が表示される。

   ```console
   $ go run ./tools/reference-dialogue-ui -workspace reference/model-driven-pattern/workspace \
       -application roster -channel voice -say "school.student を登録" \
       -answer "student_id=S9,class_id=C1,full_name=Ada,score=80,status=active" -report created
     cli: tei view -input class_id=C1 -input full_name=Ada -input score=80 -input status=active -input student_id=S9
     報告: created (Student)
   ```

   句の照合、スロットの質問、値の束縛、実行に渡す入力、結果文は操作契約から導出する（§10）。この例では `-report created` で結果を与えている。実際の登録、DBへの保存、ASR/TTS/NLUとの接続は引き続き検証対象である。
   句の照合・スロットの質問・値の束縛・実行入力・報告の言葉が、**すべて導出から来て、入口側の業務語彙は0行**である（§10）。だから未決は「ASR/TTS/NLUをどれにするか」に純化した。決めるまでは、この往復を音声入口の材料として使える。

   **変換器の選定に先立つ、導出側から課せる契約（2026-12-07）。** どのASR/TTS/NLUを選んでも、対話チャネルが公開する材料を壊してはならない。導出が意味の正本である構造を保つため、音声変換器は次の3つを満たさなければならない:

   | 条件 | 導出側の根拠 | 変換器が守ること |
   | --- | --- | --- |
   | 値をそのまま渡す | スロットの束縛（§6.2）が生の値を宣言に���らして受理か拒否する | ASRが聞き取った値を正規化・言い換え・型変換せず、束縛に渡す。`"80"` を `80` に数値化するのも、`シーエフ` を `C1` に直すのも入口側の発明である |
   | 句を勝手に決めない | 索引（§6.3）が曖昧な対象を「尋ねる」と決めている | NLUの意図分類が導出した句と一致しない入力を、近似で操作へ割り当てない。代案を言って拒否する（参照実装の振る舞い） |
   | 報告を置き換えない | 確定結果（§5）が「何と言うか」を契約から返す | TTSが報告の文言を要約・整形せずそのまま読む。`created (Student)` を「登録しました」に読み替えるのは契約に無い確定の発明である |

   この3つは変換器の**制約**であり、特定製品への依存ではない。どの製品を選んでも、この3つを満たす Adapter を書く仕事が残る。逆に、3つのうち1つでも満たせない製品は、その範囲で`unsupported`を名乗ることになる（§6と同じ考え方）。**参照実装が3つを守ることは、`TestTheReferenceSpeechEntryKeepsTheConverterContract`（`tools/reference-dialogue-ui/main_test.go`）が1つの試験で固定する。**
4. **入口間の同値性の受入**。ADR-0048 §5のT01〜T13を、この対話チャネルに対してどう適用するかは、実HTTP Adapterと実音声入口ができてから決める。

   **次の着手の判断材料（2026-12-07）。** 未決1・3・4はいずれも実Adapter（実HTTP・実音声変換器）が前提であり、単独では着手できない。着手可能な順序は次のとおりである:

   1. **実音声変換器の選定**（未決3）: §11.3の3条件（値の透過・句の照合・報告の文言）を満たす製品・Adapterの選定。選定結果は3条件のうち満たせない範囲を`unsupported`として名指す形で記録する。
   2. **実HTTP routeの決定**（未決1）: ADR-0048 §7の未決と一体であり、CAPI-3（#3421）の親課題で決める。**対話チャネル側の依存は `operation-api` が導出済みの要求・応答スキーマのみ**であり、route決定に導出の変更は不要である。
   3. **同値性の受入**（未決4）: 実HTTP Adapterと実音声入口の両方が動いた後に、T01〜T13の適用範囲を決める。

   **導出の共通化として残っている作業はない。** スロット名・型の解決・実行経路・報告・対応表は、いずれも1つの導出から読め、試験で固定されている。次の変更は入口の実装であり、その都度この文書の対応可否の導出が正しいかを測り直す。

## 12. 既存設計との関係

| 既存 | 関係 |
| --- | --- |
| [操作面の設計](OPERATION_SURFACE_DESIGN_2026-11.md) | 操作の集合と未解決を読む。対話チャネルは操作一件の契約から導く |
| [標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md) | 契約の型（入力・業務キー・規則・更新範囲・確定結果）の正本 |
| [保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md) | U8（画面生成）は未接続のまま。この文書は画面の配置ではなく、入口をまたぐ名前と対応可否を扱う |
| [ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md) | 共通アプリケーションAPIの方針。この文書はその「発見と拡張」を、対話入口まで具体化する |
| [`operation-api`](../../internal/operations/operation_api.go)（`tei.operations.operation-api/v0`） | 同じ契約からOpenAPI形の要求・応答スキーマを導出する別の消費者。routeは導出せず、`x-tei-transport`がその理由を明記する。`http-api`の理由文はこの投影を指す |
| [標準表現型と媒体時間軸](STANDARD_REPRESENTATION_TOPOLOGY_AND_MEDIA_AXES_2026-11.md) | 音声を表現媒体として扱う条件（軸・変換・同期）。この文書はその入力側の名前だけを扱う |
| [Semantic Action Affordance](SEMANTIC_CONTEXT_ACTION_AFFORDANCE_2026-11.md) | UI表示と実行許可の分離。`unsupported`は表示の可否であり、実行可否ではない |
