# 属性操作契約：項目の7つの意味を一つの導出からGUI・CLI・APIへ渡す（2026-12-09）

- **文書の役割**：操作一件の契約（`tei.operations.operation-contract/v0`）に、属性ごとの意味（`tei.operations.attribute-contract/v0`）を加える設計と、その消費者（GUI・CLI・API・対話）への適用規則を定める。7項目は**初期値・導出・必須・編集可否・選択範囲・検査・関連削除（`onDelete`）**である。
- **正本との関係**：意味の正本は既存の `data`（`Attribute`・`Type`）・`validation`・`relation`・`persist`・Database Contract のまま。この文書はそれらを**一つの導出**で読み、消費者が同じ値を読むための契約を定める。新しい正本、新しいDSLキーワード、新しい実行権限は作らない。
- **対象範囲**：一つの操作が取る、または変更しうる属性。**対象外**：画面配置・遷移、実行・確定・権限、物理DBのDDL、EffectRule（capability周辺の副作用）の属性への割当て。
- **現在の結論**：**main に統合済み（試験だけ）**（PR [#7969](https://github.com/hat47x/tei-platform/pull/7969)、merge `a589b62329`、CI 26/26 pass）。`internal/operations/attribute_contract.go` が7項目を導出し、操作フォーム・対話チャネル・API投影・CLIの `operation-form`／`operation-contract`／`operation-api`、およびStudioホストの `ViewOperationForm` が同じ値を読むことを、独立Expected・消費者間一致・宣言変更の負例で固定した。**残る2項目（導出・関連削除）は、Worldに宣言が無いため `not-declared`＋理由として運ぶ**（宣言への接続は [#8011](https://github.com/hat47x/tei-platform/issues/8011)）。`Attribute.Value` は**初期値の提案**と決めた（[A15e-7](LEGACY_LOWCODE_BACKEND_RECEPTION_2026-11.md)の未決の答え）。DDLの `DEFAULT` にも、許容値の検査にもしない。残る適用・整理は §8 のIssueに分けた。

## 1. 解く問題

同じ属性について、画面は「入力部品・必須・初期値」を、APIは「JSON型・必須・既定値・値集合」を、CLIは「引数名・必須」を、それぞれ**別の読み方**で作れる。TEIは意味の正本を一つに保つ方針なので、同じ事実を消費者ごとに導出すると、**宣言が変わったときに一方だけが追随する**。

7項目のうち、既に何らかの欄で運ばれていたのは必須・編集可否（一部）・選択範囲（値集合）・検査（操作の前提規則）だけである。初期値は `Attribute.Value` が宣言として在るのに**どこも読んでいなかった**（A15e-7）。導出・関連削除は**そもそも宣言が無い**。

この文書は、7項目を一つの導出（`AttributeContract`）にまとめ、各項目に**宣言があるか（declared）・無いか（not-declared＋理由）**を明記させる。宣言が無い項目を空配列や `false` で表すと「禁止」「該当なし」と読まれるため、状態を必ず添える。

## 2. 共通の意味定義（読む宣言）

| 項目 | 読む宣言 | 宣言が無いとき |
| --- | --- | --- |
| 初期値 | `Attribute.Value`（nil／空文字／値の三状態） | `not-declared` |
| 導出 | （現行に、値を計算で導出する宣言は無い） | `not-declared`＋理由 |
| 必須 | `Attribute.Required`／操作入力の要求／業務キー | —（三来源を分けて運ぶ。どれも無ければ required=false） |
| 編集可否 | 操作 Kind／`UpdateScope`（derived=falseなら理由）／`Attribute.Immutable`／業務キー | 更新では `UpdateScope` 未導出なら理由つきで編集不可 |
| 選択範囲 | `Type.Values`／`Attribute.MaxLength` | 両方無ければ `not-declared`＋理由 |
| 検査 | 操作が持つ前提規則（`Validation` の ID・Kind・Attribute・Compared・GroupBy） | `not-declared`＋理由 |
| 関連削除（`onDelete`） | `Relation.Keys` で当該属性を key に使う関係と `Relation.OnDelete` | 関係が無ければ `not-declared`＋理由。関係はあるが on-delete が無ければ **その関係ごとに `onDeleteState: not-declared`** |

必須と編集可否は**状態の欄を持たない**（ADR-0051 §2.2、#8534）。答えは bool と出所・理由コードが述べ、宣言の有無と導出判断を同じ `state` に混ぜない。

**導出と関連削除を「無い」と断定しない。** 現行の `Validation` は値を**検査**する宣言であり、値を**計算**する宣言ではない。`EffectRule` は capability 周辺の副作用の宣言であり、どの属性の変更がそれを起こすかを述べない。したがって、この契約は両項目を `not-declared` として運び、**宣言を足すかどうかは別の設計判断**に残す（§8）。

## 3. 導出規則

導出は `internal/operations/attribute_contract.go` の一関数で行い、操作契約の `attributeContract` 欄に載る。属性の集合は、**操作が取る属性（入力）・業務キー・変更しうる属性（導出済み UpdateScope）**の和であり、Dataの全属性ではない（操作が関与しない属性に意味を作らない）。

1. **初期値**：`Value` が nil なら `not-declared`、空文字なら `explicit-empty`、その他は `declared` と値。`value "..."` は**新規入力時の初期値の提案**であり、保存済みの既定値（DDL `DEFAULT`）でも、その値だけを許す制約（`CHECK`）でもない。
2. **導出**：`not-declared`。理由に「規則が値を検査することは、値を計算する宣言ではない」と書く。
3. **必須**：`Attribute.Required`・操作入力の要求・業務キーを出所として並べ、required はその和。**出所を消さない**（「必須である」と「どの宣言が要求したか」を同じ欄に混ぜない）。
4. **編集可否**：「この操作が保存値を書けるか」の意味で導出する。基底は操作種別ごとに閉じた集合で決める（ADR-0051 §2.5）: `create` は操作の入力集合、`update` は導出済み `UpdateScope`（業務キーは書かない）、`save_collection` はヘッダの入力が業務キーと明細集合だけなので**ヘッダ属性を書かない**、`list` と `read` は**常に書かない**。`Immutable` は操作種別を問わず書かない。未知の種別は許可と読まず `unsupported-operation-kind` で拒否する。**read 操作は常に書かない**が、**呼び手がキーを入力することは妨げない**（「編集不可」と「入力欄が読み取り専用」は同じ意味ではない。GUIの `readOnly` は §4 の規則で別に決める）。
5. **選択範囲**：宣言型の `Values`（別名の型が値を持つ場合はその別名の値）と `MaxLength`。値集合と最大長は別の欄に保つ。**値集合が空**と**値集合が宣言されていない**を区別する。
6. **検査**：操作の前提規則のうち、属性を**制約する**ものと、属性の値を**読む**もの（`Compared`・`GroupBy`）を、規則ID・Kind・Roleつきで並べる。操作が前提にしない規則は載せない（操作契約が選択の正本）。
7. **関連削除（`onDelete`）**：所有Dataの関係のうち、属性を source key に使うものを、関係ID・対象・多重度・`on-delete` と、その**宣言状態**つきで運ぶ。`on-delete` は「関連行の削除に対する振る舞い」であり、**更新に対する振る舞いではない**。だから更新の政策を on-delete から読み替えない。facet の名前は読む宣言に合わせて `onDelete` とする（旧 `relatedUpdates` は操作レベルの `relatedUpdateEffects` に当てる）。

### 3.1 理由コード（閉じた集合）

`state` は機械可読な状態、`reasonCode`（複数ありうる欄は `reasonCodes`）は「**どの宣言が無いか**」を表す閉じたコードである。自由文の `reason` は人向けであり、Consumerは散文ではなくコードで分岐する（散文の言い換え・翻訳で分岐が壊れない）。`not-declared` の意味は変えない（「禁止」「該当なし」ではない）。

理由コードの正本は Go の 1 表（`attributeReasonCodeTable`）である。各コードは**コード・意味・群**を持つ。群は二つ: `no-declaration`（宣言が無い）と `edit-refusal`（この操作が書かない）。この文書は表を複製せず、次の 1 行でその表を指す（ADR-0051 §2.5、#8534）。

- 表: `internal/operations/attribute_contract.go` の `attributeReasonCodeTable`（コード・意味・群）。閉集合 `AttributeReasonCodes()` と表の一致は `TestTheReasonCodeSetIsOneClosedTable` が固定する。

コードを足す・改名するときは、その表と独立Expectedを**同じ変更**で更新する。追加のみなら `attribute-contract/v0` のままとし、`state` の `not-declared` の意味は変えない。

### 3.2 作成の入力値：型ごとの規則と、入口ごとの現状（2026-12-26）

入力欄は、人が業務の値（数量・金額・日付など）を打つ欄である。**宣言の中の値は保存でき、同じ値が読み戻せる。宣言の外の値は、書き込む前に項目の所で断る。** 黙って丸めたり、切り詰めたり、空へ変えたりしない。

規則の正本はこの節の1つ目の表、実装は `internal/operations/input_value.go` の `CheckInputValue` だけである。作成の入口はこの関数の答えを使い、型ごとの読み方を自分で持たない。まだ従っていない入口は、下の「時点」の表に書く。

| 宣言 | 受ける値 | 断る値の例 | 保存する値 |
| --- | --- | --- | --- |
| 文字（保存先が `varchar`・`text`） | `max-length` と列の `varchar(n)` のうち、**宣言のある方、両方あれば短い方**まで。文字数は符号位置で数え、末尾の空白も数える | 長さの超過 | そのまま |
| 整数 | 符号と数字。64ビットの範囲 | `1.0`、範囲外 | 同じ数 |
| 小数・金額 | 符号・数字・小数点（`.5`、`5.`、`+1` も）。列に桁の宣言があれば、その整数部と小数部に収まる値。はみ出した桁が0だけなら受ける | `1e3`、`1_000`、`1,000`、全角の数字、`NaN`、宣言の桁を超える値 | 同じ数 |
| 真偽 | `true`、`false` | `maybe` | 同じ真偽 |
| 日付 | `YYYY-MM-DD`。0001〜9999年 | 実在しない日 | 同じ日 |
| 日時 | 時差つき。秒の小数は6桁まで（7桁目から先が0だけなら受ける）。UTCで0001〜9999年 | 時差なし（宣言した作成ページは、宣言した時間帯で補ってから渡す）、7桁以上の秒 | 同じ瞬間（UTC） |
| 時刻 | 時と分 | `24:00` | `HH:MM`（`9:05` は `09:05`） |
| 値の集合がある型 | 宣言した値（§3の5）と、下の「空」の行の空 | 集合にない値 | そのまま |
| 空 | 文字は、空文字のまま保存する。文字以外は、列がNULLを許せばNULL | 値が必須の項目。文字以外で、列がNULLを許さない項目 | 左のとおり |

この節が決めるのは、値の意味と、**Studioと宣言した作成ページの実行入口**の読み方である。この2つの入口への作成の要求は、操作の入力をすべて文字列で送る。項目がないものと `null` は断る（空文字とは別である）。`0` と `false` は値であり、空とは扱わない。

`max-length` は意味の上限、`varchar(n)` は保存先の幅であり、別の事実である。列が幅を書かなければ、DDLは `max-length` から幅を作る（`WithSemanticVarcharWidths`）。`text` の列は幅を持てないので、DBは `max-length` を守らない。どちらの場合も、入口が同じ上限で断る。列を自分で選ぶ入口は、`HoldToDeclaredLength` で同じ上限を得る。

断る時点は3つあり、後ろの2つは画面を通らない値への備えである。

```mermaid
sequenceDiagram
  actor 人
  participant 画面
  participant 入口 as 入口（Host）
  participant DB
  人->>画面: 値を打つ
  Note over 画面: ①打つ時：TypingPattern に合わない文字を入れない。直すまで保存を止める
  画面->>入口: 作成
  Note over 入口: ②保存の前：CheckInputValue。断れば0行で、項目名と理由を返す
  入口->>DB: 1行を書く
  Note over 入口,DB: ③書く直前：Adapterが日付・日時の正準形を確かめる
```

| 時点 | Studioの作成 | 宣言した作成ページ（生成Web） | 更新 |
| --- | --- | --- | --- |
| ①打つ時 | `FormField.typing` を使う | 止めない（別の変更。[設計](https://github.com/hat47x/tei-platform/pull/9399#issuecomment-8081522124)） | 止めない。保存済みの古い値が、今の宣言に収まらないことがある |
| ②保存の前 | `CheckInputValue`。数の前後の空白と `TRUE` などは、この入口で読み替えてから渡す | `CheckInputValue`。保存の計画（`checkInput`）から呼ぶ | 宣言した更新は、同じ計画で**送られた項目だけ**を検査する。読んだ時の値と同じ文字列なら、長さと桁だけを見ない（型は見る）。文字以外の空は断る（保存済みの値を消すことになるため）。Studioの更新は、入口では書く値の型・長さ・桁を見ない。版の書き方、読んだ値の有無、必須の項目を空にしていないかだけを見る（[標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)の7.1）。型は③で見る |
| ③書く直前 | [#9425](https://github.com/hat47x/tei-platform/pull/9425) | `saveunit` が型だけを確かめる（長さと桁は見ない） | #9425。比べる値（`expected:`）は §3.3 |

`TypingPattern` は②が受ける値をすべて通すので、`typing` がある欄では、画面だけで断られる値はない。打つ途中では決められないもの（実在する日か、UTCで何年か）は②で断る。

- **必須と更新**：「値が必須の項目」は、属性の `required` で決まる。列が `NOT NULL` であることとは別で、`required` でない文字の項目は `NOT NULL` の列にも空文字を保存できる。更新では、**変えた値**が空なら断る。保存済みの空文字をそのまま送り返す更新は通す（ほかの項目を直せるように）。同じ値かどうかは、送られた `expected:` と文字が同じかで見る。読んだ値を述べない更新は、保存済みの値が空でも断る。
- **値の集合**は `CheckInputValue` の外で検査する。Studioは入口（`validateDerivedCreateInputs`）、宣言した作成と更新は `checkValueDomains`。省略できる文字の項目の空は、どれも受ける。更新でも受けるのは、空で作った行をそのまま送り返せるようにするためである。操作が決める固定値（状態の遷移など）は、空も集合と照合する。
- **断る文に、送られた値を入れない**（#8350、[#9505](https://github.com/hat47x/tei-platform/pull/9505)）。入口は断る文を呼んだ側へ返すが、どの値が秘密かは宣言にないためである。保存の計画、版の不一致の拒否、宣言した更新が従う（`TestInputRefusalNeverRepeatsTheValue`・`TestInvokeRefusesTwoVersionsWithoutRepeatingThem`）。次の文は、まだ値を含む：対話の検査の理由（数と真偽）、値の集合の拒否（`checkValueDomains`）、参照用の保存先（メモリ）で動かした更新と削除が、対象の行がないと断る文。保存機構（`saveunit`）の失敗の文も、列に入らない値、行のキー、データベースの文を含むことがあり、コマンドライン（`tei view -execute`）はそのまま表示する。宣言した作成と更新の入口は、保存の失敗（`SaveError`）の文を返さない。
- **残る重複**：対話の `dialoguePrimitiveRefusal` は、数と真偽を自分で読む。Studioの作成はこの節の検査も通すので、広く受けることはない。ただし、値が必須の文字の項目に空白だけを入れると、`CheckInputValue` は受けるが、対話の検査が断る（宣言した作成は受ける）。対話だけの入口では、桁・日付・日時を見ない。
- **API文書（`operation-api`）の値**：実行入口が受ける形をそのまま書く。入口の方を文書に合わせて広げない。どの項目を載せるかは[操作の導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)の2.2が決める。書き方は、**要求を誰が受けるか**で分かれる。

  | 要求を受ける所 | 見分け方 | 値の書き方 |
  | --- | --- | --- |
  | TEIのHost（作成・更新） | 経路の宣言（`bind http-api`）がない。または、操作を動かす `record` のパターンがある | すべてJSONの文字列。1つ目の表の「受ける値」を `pattern`・`format`・`maxLength` で書く。作成で空を受ける項目は `""` も載せ、受けない文字の項目は `minLength: 1` とする |
  | 相手側のサーバー | 経路の宣言があり、`record` のパターンがない（例：`examples/remote-supply`） | 意味の型のJSON。整数は数、真偽は真偽、小数・日付・識別子は文字列 |

  保存集合の要求と、データの項目を返す応答は、相手側のサーバーの行と同じ書き方である。経路を宣言した作成・更新をTEIのHostが受ける時の応答は、データではなく結果を返す（[操作の導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)の2.1）。識別子は、保存する列が整数でも、どの行でも文字列とする。`expected` は読んだ文字列をそのまま送るので、この書き方の対象にしない（§3.3）。文書では書けず、Hostが断るものは、64ビットを超える整数、宣言の桁を超える小数、7桁以上の秒である。試験は `TestTheRequestSchemaAdmitsWhatTheEntranceTakes`（検査の関数と）と `the published request is what the Host takes`（実際のHostと）。後の試験は、受けるか、何が保存されるかの期待値を、1つ目の表から手で書く。文書とHostが同じ誤りをすると、互いの一致だけでは気づけないためである。この規則は [#1127](https://github.com/hat47x/tei-platform/issues/1127#issuecomment-8088084215) で決めた。
- **対象外**：`json` の列（画面は従来どおり `maxlength` で止めるので、絵文字などを短く数える）、文字の列に置いた数や時刻の長さ（DBが断る）、PostgreSQL以外のDB、明細の集合。
- **「読んだ時の値」の渡し方**は、型付きの `ExpectedState` と予約名 `expected:<属性>`（完全名・局所名）の3通りある。どれで渡しても②の答えは同じである。型付きと予約名が同じ項目で食い違えば断る。この値は、書く時に保存済みの行とも比べるので、違う値を渡して長さと桁の検査を外しても書き込まれない。省くのは検査だけである。送った値がすべて保存値と同じ時に書くかどうかと、版の進み方は、[標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)の2.1が決める。
- **試験**：`TestTheSharedValueCheck`（値ごとの期待。①が②より狭くないことも見る）、`TestAnInputIsHeldToTheDeclaredLengthOfItsAttribute`（2つの長さ）、`TestAnUpdateChecksOnlyAChangedValueAgainstItsColumn`（更新で見る範囲）、`TestEverySpellingOfAReadValueKeepsAnOldValueOnRealPostgres`（渡し方）、`TestThePostgresExecutorStoresTruthsAndEmptyOmittableValues`（保存される値）。

### 3.3 書く値・比べる値・表示・同値／不変（2026-12-26 統合）

§3.2 は**書く値**の正本である。次は目的が別であり、同じ「通る／通らない」の言葉で混ぜない。

**比べる値（`expected:`）** は、画面を開いた後に行が変わったかを見つけるためだけに使い、書かない。**書ける範囲には縛らない。** 断るのは、読み方が一つに決まらない値だけである。書き込む値の規則は §3.2 の表を指す。

| ID | 保存済みの値 | 書く値として | 比べる値として | 今できていない所 |
| --- | --- | --- | --- | --- |
| D1 | 0001〜9999年の日付 | §3.2 | `YYYY-MM-DD`。作成済みのアプリが送る `YYYY-MM-DDT00:00:00Z` も受ける | Studioと明細の集合は、文字では `YYYY-MM-DD` だけを受ける |
| D2 | 0001〜9999年の外の日付（紀元前を含む）、`infinity` | 断る | 受ける（正しい日付へ直せるように） | Studioは文字では断る。明細の集合（digest）は `infinity` を断る。紀元前は未実測 |
| D3 | `05/11/2026` のような書き方 | 断る | 断る（DBの設定で別の日になる） | — |
| M1 | UTCで0001〜9999年の日時 | §3.2 | 同じ瞬間なら、時差の書き方が違っても一致する | 現地の年が10000になる書き方（`10000-01-01T08:59:59+09:00`）を断る。時差に秒が付く日時（日本では1887年以前）は、画面の文字が別の瞬間になる（[#9473](https://github.com/hat47x/tei-platform/issues/9473)） |
| M2 | UTCで範囲の外の日時、`infinity` | 断る | 受ける対象だが、文字で送る入口はまだ断る | 明細の集合は10000年以降を含むと保存できない。`infinity` の時刻の書式は未定 |

- 上の表は C01 の [仕様表](https://github.com/hat47x/tei-platform/pull/9425#issuecomment-8086446939) に MIMO-06 の反証（[8086520861](https://github.com/hat47x/tei-platform/pull/9425#issuecomment-8086520861)）と C01 の訂正（[8086664626](https://github.com/hat47x/tei-platform/pull/9425#issuecomment-8086664626)）を反映したもの。`9999-12-31 23:59:59+00` を日本時間で表した `10000-01-01T08:59:59+09:00` は **UTC年は9999（M1）で範囲内**だが、現地の綴り年が10000なので比較で断られる（比較・表示側の残る不具合）。D2 の「直せる」は同値の省略（C13の委譲）ではなく、新しい日付を書いて `expected` を `saveunit` が比べる経路で実測された。
- **表示**は別。画面が示す文字列をそのまま書ける値と見なさない。画面が示す日付 `…T00:00:00Z` を書く値として送ると400になる件は #9466 が直す。現地の年が0001〜9999の外になる日時と時差に秒が付く日時の表示は、#9473 で扱う。
- **同値・不変**の規則は §3.4 に置く（#8363）。`immutable` は「変えてよい項目か」、`expected:` は「読んだ後に他の人が変えていないか」、版は「同じ版か」を答え、どれも別である。同じ値とは書き方の違いを超えた値の意味が同じことで、§3.2 の「保存する値」で決まり、ここで定義し直さない。更新の幅・桁の免除は「変更なし」と分かった後の検査の省略であり、不変判定とも別である。
- **調べる順**：対象の範囲（`updateScope`）→ `immutable` → 書く値の正準化。順を変えると、変えられない項目への書込みが、書き方の誤りとして返る。
- **読み値の予約名（#9481、CLI入力map）**：`expected:<属性>` は読み値、`expected_null:<属性>` は「値がなかった（NULL）」の読み値で、値は空。`expected:<属性>=`（空文字）は空文字のtextを読んだ値であり、NULLではない。この2つは §3.2 の保存値の区別（textの空は `""`、非textの空はNULL）と一致させる。名前が capability の入力名と衝突する場合は断る。`expected_version`/`expectedVersion` は版、`workspaceRevision` はモデル版で、いずれも読み値 `expected:` ではない。キーの書き方（§3.5）とは別の層（キーは行選択・認可、expected は読み値の比較）。

### 3.4 変更不可の項目：何を「変更」と見なすか（2026-12-26、#8363）

`immutable` の項目は、一度値が入ったら変えられない。比べるのは**値の意味**であり、書き方ではない。型ごとの「同じ値」は §3.2 の「保存する値」が同じことをいい、ここでは定義し直さない。

| 保存済み | 送られたもの | 扱い |
| --- | --- | --- |
| 値がある | 項目を送らない、そのままにすると伝える | 変更なし |
| 値がある | 同じ値（書き方が違ってもよい） | 変更なし |
| 値がある | 違う値、型として読めない値 | 断る。1行も書かない |
| 値がある | 空にする（NULL） | 断る。1行も書かない |
| NULL | 値、またはNULL | 受ける（最初の1回の設定） |

書き方が違う同じ値の例：日付 `2026-12-01` と読み戻しの `2026-12-01T00:00:00Z`、日時 `00:00Z` と `09:00+09:00`、小数 `1.50` と `1.5`、整数 `7` と `007`。文字は、大文字と小文字、末尾の空白も区別する（`char(n)` の埋め草だけは除く）。

| 入口 | 判定する所 | 項目名が送られたとき |
| --- | --- | --- |
| `tei view -postgres-store`、実行計画 | `saveunit` の `CheckImmutableChange` | 上の表 |
| 宣言した更新のHost（HTTP） | `operations` の `DeriveDeclaredUpdate` と、Hostの要求の検査 | 値を読まずに断る。Capabilityがその項目を入力に求める宣言では、Hostが起動しない |
| 明細の一括保存 | `standardadapter` の `CollectionAdapter` | 上の表 |
| Studioの一行更新 | `standardadapter` の `Adapter` | 値を読まずに断る（契約がその項目を入力に出さないため） |
| 参照実行（メモリ。業務データを書かない） | `command` の `ReferenceDataExecutor` | 文字が保存済みと同じかだけで比べる。書き方の違う同じ値も断る（上の表との差） |
| `saveunit` の `Save` を直接呼ぶコード | 呼ぶ側 | `Save` は `immutable` を見ない。先に `CheckImmutableChange` を呼ぶ |

`expected:`・版との役割の違いは §3.3 にある。どれか一つが断れば書かない。

**画面で作るときに空のままにした変更不可の項目は、画面の更新では後から入れられない。** 最初の1回の設定ができるのは、上の表を使う入口だけである。必ず要る項目は `required` にして、作るときに入れさせる。

`CheckImmutableChange` は、書込みとは別の文で、書く前に読む。NULLの項目に2人が同時に最初の値を入れると、2人ともこの判定を通る。後の人を断るのは、更新の文が比べる版か読んだ値（NULL）である。どちらも述べない更新は、先に入った値を上書きする。述べる義務は[標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)の2.1（版）と5.2のN-1127-03（読んだ値）が決める。`CheckImmutableChange` を呼ぶ入口は、版も読んだ値も述べない更新を、この判定より前に断る（版のないデータについては [#9481](https://github.com/hat47x/tei-platform/pull/9481) から）。だから上書きが残るのは、どちらも渡さずに `Save` を直接呼ぶコードだけである。

明細の一括保存がロックするのは見出しの行で、明細の行はロックせずに読んで比べる。**だから、見出しを先にロックしない書き手とはすれ違う。** 一括保存は、その書き手の確定を待たされても読み直さず、待つ前に比べた結果のまま行全体を書く。先に入った変更不可の値も、ほかの項目の変更も上書きし、両方の書き手に成功と答える。

| 明細の書き手 | 一括保存とすれ違うか |
| --- | --- |
| 同じ見出しの、別の一括保存 | すれ違わない。後の方が待ち、`conflict` になる |
| TEIの1行の書込み | [#9487](https://github.com/hat47x/tei-platform/pull/9487) が入るまではすれ違う。入った後は、1行の書込みも先に見出しをロックするので、一括保存が待ち、`conflict` になる |
| 見出しをロックしない、TEIの外の書き手 | すれ違う |

#9487がロックするのは `detailGuard` を宣言した見出しだけだが、一括保存は `detailGuard digest` を宣言した操作しか動かないので、宣言のない見出しの分は穴にならない。待つ条件の細部と例外は[saveunit](../../internal/saveunit/README.md)の「明細の集合の照合」にある。

保存済みの日時は瞬間で比べる。Hostの時間帯では時差つきの文字に正しく書けない日時（現地の年が0001〜9999の外、時差に秒がある）も、違う瞬間と取り違えない。

### 3.5 行を指す値（キー）：どの書き方が同じ行か（2026-12-26、#8563）

キーの値は、行を選ぶだけではない。同じ文字列を次の3つに使う。**同じ行を指す書き方は、3つのどれでも同じ行でなければならない。** 1つでもずれると、1行を2行と数える。

```mermaid
flowchart LR
  V[送られたキーの値] --> M[保存先の型で書き方をそろえる]
  M -->|そろえられない| X[書く前に断る]
  M --> K[キーの文字列]
  K --> A[行を選ぶ]
  K --> B[1回の保存で、同じ行を2度書かないかを見る]
  K --> C[行ごとの認可の資源名]
```

どの属性がキーになるかは[標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)、キーの文字列の作り方は[saveunit](../../internal/saveunit/README.md)が正本で、ここでは値だけを決める。

| 保存先の型 | 同じ行とみなす書き方 | そろえた後の文字列 | `main` の実装 |
| --- | --- | --- | --- |
| 整数 | 数が同じ（`1`、`01`、`+1`） | `1` | **そろえている**（2026-12-24から） |
| 文字 | 文字がすべて同じ。`1` と `01`、大文字と小文字、末尾の空白の有無は、別の行 | そのまま | 規則どおり |
| 小数 | 数が同じ（`1.0`、`1.00`、`+1`） | `1` | そろえない |
| 日時 | 同じ瞬間（`00:00Z` と `09:00+09:00`） | UTC、秒の小数6桁 | そろえない |
| 日付 | `YYYY-MM-DD` だけ。ほかは断る | そのまま | そろえず、断らない（DBは `20261201` も読む） |
| 真偽 | `true`・`false`。明細の行では `t`・`1` なども同じ値とみなす | `true`・`false` | そろえない（DBは `yes` なども読む） |

「そろえない」型では、行は正しく選ぶが、資源名が2つに分かれ、1回の保存で同じ行を2度書けて成功する。

**そろえる場所は1つ：`internal/command` の `keySpelling`。** 行の選択、重複の検査、資源名は、ここを通った後のキーを読む。製品のコードで `EncodeKey` を呼ぶのは `internal/command` の3か所（操作の対象、明細の行、認可の対象）だけで、3つとも `keySpelling` を通る。そろえた文字列は、明細の照合が使う `detaildigest.CanonicalValue` が正本で、キー用の規則を別に作らない。

- **`saveunit` ではそろえない。** `EncodeKey`・`DuplicateKeys`・`KeyResource` は列の型を受け取らないので、値が同じかを判断できない。直接呼ぶ側が、そろえた値を渡す（[saveunit](../../internal/saveunit/README.md)の契約）。MIMO-06が測った `7` と `07` の2度書きと別の資源名は、そろえていない値を直接 `EncodeKey` に渡した結果で、製品の入口からは起きない。
- **この保証は製品の入口を通る呼び出しに限る。** `EncodeKey`・`DuplicateKeys`・`KeyResource` を直接呼ぶ埋め込みコードは、契約を守らず生の綴りを渡せる。そういう経路には正準化の保証がなく、`k=01` のような名前も作れる（MIMO-06 8096195799）。新しい入口が直接 `saveunit` を呼ぶ場合も、呼ぶ側で `keySpelling` 相当を通すこと。
- **入力の検査は書き方を変えない。** 更新の `CheckInputValue` が `07` をそのまま返すのは §3.2 のとおりで、キーはその後でそろえる。
- **入口で受ける書き方は、同じではない。** 更新の入力の検査は、`t`、前後の空白、`20261201`、`1e3` をキーでもすでに断る（§3.2）。だから更新では、日付と真偽の名前は1つに決まっていて、2つに分かれるのは小数と日時だけである。`keySpelling` は、検査を通らない入口（明細の行、直接の呼出し）のために、どの型でもそろえるか断る。
- **そろえられない値は、書く前に断る。** DBだけが読める書き方（`20261201`、`yes`、`1e3`）を通すと、同じ行の別名を見落とす。
- **仮決め：小数と日時は、断らずにそろえる。** 前の版の「1つの書き方だけを受ける」は取り下げる。画面は `numeric(10,2)` の `1` を `1.00` と読み、日時を接続の時間帯で読む。1つの書き方だけを受けると、画面で選んだ行を保存できない。
- **`json` は、キーに使わない。** 同じ値かどうかを決める規則がない。

#### 書き方をそろえるときの、既存の許可

行ごとの許可は、資源名が完全に一致したときだけ効く。そろえた後は、古い書き方の名前（`rate=1.00`）に付けた許可も拒否も効かない。**許可を移し忘れると、書けなくなる。拒否を移し忘れると、書けるようになる。** 広い許可に行ごとの拒否を重ねる認可や、組み込むHostの確認（`hostEffect`）が名前で断る場合がそうで、Hostのログにも残らない。許可が足りずに断った資源名は、ログに残る。

```mermaid
flowchart TD
  A[古い書き方の名前を持つ許可と拒否を洗い出す] --> B{今、効いているか}
  B -->|いいえ| N[移さない。要るなら、新しい許可として決める]
  B -->|はい| C{そろえた名前で、同じ役割と操作に、許可と拒否の重なり、または許可同士のスコープ差があるか}
  C -->|ある| P[人が決めるまで切り替えない]
  C -->|ない| D[同じ役割・同じ操作のまま、そろえた名前を足す。拒否を先に]
  P --> D
  D --> E[未確認の保存を確かめ終える]
  E --> F[Hostを切り替える]
  F --> G[古い書き方の名前を消す]
```

- **自動で書き換えない。** 役割や操作をまたいで1つの名前へまとめると、読取りだけの相手に書込みを与え得る（MIMO-06の反例）。許可と拒否は、役割と操作ごとに1件ずつ移す。
- **拒否を先に足す。** 許可を先に足すと、拒否が古い名前にしかない間、`1` と送った同じ行を書ける。洗い出しには、許可の表だけでなく、組み込むHostの確認が持つ名前も含める。
- **そろえた許可を先に足しても、書ける行は増えない。** 同じ相手は、同じ操作で、すでにその行を書けるからである。古い名前は切替えの後まで残すので、戻すこともできる。
- **効いていない許可は移さない。** 整数の `01` の名前は、製品の入口（`keySpelling` 後）では2026-12-24に効かなくなった（#8563で決定済み）。今から `1` へ移すと、止まっている許可を復活させる。**「効いていない」は製品の入口限定の定義**で、契約を破る直接 `EncodeKey` 呼び出しでは `k=01` が生まれ得る。
- **許可同士のスコープ差も衝突として扱う。** 同じ名前へ読取りだけの許可と書込みの許可を集約すると、和集合で権限が広がる（MIMO-06 8094695985）。許可と拒否の重なりだけでなく、**許可同士のスコープが異なる場合も人による判断**まで切り替えを止める。
- **未確認の保存を先に確かめる。** 保存の記録は、そろえる前のキーを持つ。切替えの後は、そろえると文字列が変わるキー（`1.00`）の保存だけが、元のタブからも別のタブからも記録なしになり、「未確認の保存を探す」にも出ない。変わらないキー（`2`、整数、文字）の保存は、確かめられる。前のHostへ戻すと、前の保存は再び確かめられる。逆に、切替えの後にした保存は、戻すと記録なしになる。手順は [COMMAND_BOUNDARY_SAFETY](COMMAND_BOUNDARY_SAFETY_2026-11.md) §14（#9433）の「画面を作り直すとき」と同じである。記録はキーを送られた書き方のまま持つ（MIMO-06 8088761033）が、確認を終えた記録は、書き換えも棚卸しも要らない。照会はキーを文字列で比べるので、書き方が違えば記録なしになるだけで、別の行を確定と答えることはない。
- **完了条件**：古い書き方の名前を持つ許可と拒否が0件で、切替え前の未確認の保存が残っていない。

**実装の順序**：小数・日時・日付・真偽は、案の枝 `claude07/key-one-spelling-20261226` にあり、`main` には入っていない。日付をキーにする画面は、読取りが `YYYY-MM-DD` を返す #9466 の後に入れる。それまでは、宣言した更新のキーに小数・日時・日付・真偽を使わない。整数と文字は使える。

試験は `TestSpellingsOfOneIntegerKeyNameOneRow`（1回の保存の中の重複と資源名。案の枝では全部の型）、`TestADetailRowKeyHasOneSpelling`（明細の行。案の枝だけ）、`TestTheNormalHostAuthorizesOneIntegerKeyInEverySpelling`（Hostの認可。案の枝では全部の型と、移し忘れた許可・拒否）、`TestThePostgresExecutorAddressesACompositeKeyHoldingAnyText`（文字のキー）。

## 4. 消費者の適用

| 消費者 | どのように読むか | 適用規則 |
| --- | --- | --- |
| GUI（操作フォーム） | `FormField.attributeContract` に**契約のfacetをそのまま**載せる。Studioの描画計画（`cmd/tei-studio/assets/operation-form.mjs`）は、初期値・最大長・検査・編集可否の理由・関連削除の宣言状態をfacetから写し、`main.js` は初期値を **placeholder（入力候補）** で示し、入力の上限は、作成では `typing`（§3.2）、それ以外では `maxlength` で設定する。画面はラベル・部品・必須・読み取り専用を従来どおり使いつつ、初期値・選択範囲・検査・関連削除を自前で導出しない | `readOnly` は「書き込み可」の否定ではなく、**書き込み操作（create/update/save_collection）で編集不可のとき**だけ立てる。read のキーは入力可能なまま。初期値を `input.value` に入れない（送信値として黙って補完しない） |
| 新規入力の画面（[宣言した作成](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md)の §4.2、`tei view -environment … -format html`） | 属性の `value` を、「初期値」と注記して欄に入れる（`applicationview.InitialFill`） | 新しい1件だけを扱うので、初期値が保存済みの値を隠すことはない。人に見えている値だけを送り、初期値を送信時やHostで補わない。参照先の行から写す対象の欄には入れず、欄に入れられない値は注記で示す |
| CLI | `tei operation-form`（フォームJSON）・`tei operation-contract`（契約JSON）・`tei operation-api`（API文書）が、いずれも同じ契約値を出力する | CLIは新しい導出を持たない。`operation-form` のフィールドは契約のfacetを重複して運ぶが、**値は契約と同一**（一致を試験で固定） |
| API | JSON Schemaの `default`（初期値・createのみ）・`enum`（選択範囲）・`maxLength`（最大長）と、標準キーワードに無いものの `x-tei-editable`／`x-tei-editability-reason`／`x-tei-checks`／`x-tei-on-delete` 拡張。加えて `x-tei-operation.attributeContract` に**契約のfacetをそのまま**（由来と同じ `state`・`reasonCode(s)` で）載せる | **`readOnly` を使わない**：OpenAPIの要求側の `readOnly` は「呼び手が送ってはならない」の意味になり、「この操作は書かない」と混ざるため。整数の初期値はJSON numberへ変換し、変換できない値は `x-tei-initial-value` と `unresolved` に分ける。**update/readの要求に初期値を提案しない**（初期値は新規レコードの値だから） |
| 対話チャネル | `DialogueSlot` に `default`・`initialValueState`・`maxLength`・`checks`・`onDelete` と、`attributeContract`（契約のfacetをそのまま）を載せる | 宣言がある項目だけをスロットへ出す（`not-declared` を全スロットへ繰り返さない）。初期値は create のスロットだけに出す。Consumerは `attributeContract` の理由コードで分岐する |

**`not-declared` を空で表さない。** フォーム・契約JSON・API拡張は状態 (`state`) と理由 (`reason`) を運び、APIは表現できない項目を `unresolved` に計上する。読み手が「空配列＝選択肢なし」「false＝禁止」と読む経路を残さない。

## 5. 権限限界

`AttributeContract.authorityLimits` に次を固定する（実装と試験で一致を確認）。

- `attribute-contract-is-derived-from-the-same-world-as-the-operation-contract`
- `attribute-contract-is-not-execution-authority`
- `initial-value-is-an-input-suggestion-not-a-stored-default-or-an-allowed-value`
- `not-declared-states-that-no-declaration-exists-not-that-the-facet-is-forbidden`
- `reason-codes-are-a-closed-set-and-free-text-reasons-are-not-a-machine-contract`
- `related-row-policy-is-declared-intent-not-proof-that-a-provider-enforces-it`
- `related-update-effects-are-declared-intent-not-proof-that-a-provider-ran-them`

すなわち：初期値は画面・APIの入力候補であり、保存値の既定でも許容値の制約でもない。関連削除の `on-delete` は宣言された意図であり、DB・Providerが強制している証拠ではない。属性契約は実行権限ではない。

## 6. A15e-7 の決定：`value "..."` は初期値の提案である

A15e-7 は「`value` は (a) DDLの`DEFAULT`、(b) 値域の検査、(c) 表示・初期値の提案のどれか」を未決としていた。本設計は **(c) 初期値の提案**を採る。根拠は次の性質である。

- `value` は**属性の意味の宣言**であり、DBが何を作るかは `persist` の宣言が持つ。意味から物理の既定値を導出すると、`persist` が述べていない `DEFAULT` を作ることになる（`REQUIRED_NOT_CARRIED_BY_STORAGE` と同じ「意味と物理の分離」）。
- `value` を**唯一の許容値**（CHECK）と読むと、`tei validate` が受理済みのWorkspaceの書き込みを新たに拒否することになり、既存の意味を変える。A15e-7 の観測では値域検査は `Type.Values` を見ており、`value` は見ていない。
- 残る意味は「新規入力の初期値の提案」であり、画面・APIの `default` として使える。ただし**保存値の既定でも、許容値の制約でもない**ことを権限限界に明記する。

**まだ実装していないこと（この決定が主張しないこと）**：DDLへの `DEFAULT` 出力、`value` を許容値として検査する物理制約（ほかの値をDBが拒否すること）、`value` を読む実行時検査は、いずれも未実装である。決定したのは**契約上の意味**であり、DBの強制ではない。

### 6.1 宣言値の妥当性は `tei validate` で一度だけ検査する（#8132 判断5・実装済み）

`value` は初期値の提案だが、提案がその型の値でなければ、画面・API・DDLがそれぞれ違う判断で直すことになる。そこで**意味の層で一度だけ**検査する（`internal/validation/attribute_value_clause.go`）。

- 宣言型が値の語彙を述べているとき（別名の継承を含む。`semantic.EffectiveTypeValues`）、`value` はその語彙のいずれかでなければならない。診断 `ATTRIBUTE_VALUE_OUTSIDE_DECLARED_VOCABULARY`。
- `max-length` を述べているとき、`value` はその文字数（Unicodeの符号位置）以内でなければならない。診断 `ATTRIBUTE_VALUE_EXCEEDS_DECLARED_MAX_LENGTH`。
- 別名が自分の値を持つなら、基底の語彙を混ぜない。継承は「別名が値を述べていない」ときだけ行う。この読取りでは空のValuesを未宣言として扱い、許容値が明示的に空集合であることは表現しない。
- 診断の重さは **error**。リポジトリ内のWorkspace（`reference/workspace`・`reference/model-driven-pattern/workspace`・`examples/xtea-lowcode`・`testdata/model-test-cases/workspace`）を `tei validate` で確認し、`value` 句の範囲外は0件だった（判断5の条件）。リポジトリ外のWorkspaceは未確認。

この検査は**提案値の妥当性**であり、属性がほかの値を保存できないことを意味しない。許容値の物理制約（CHECK）と、DDL `DEFAULT` への運搬は引き続き未実装である。

## 7. 受入

- **独立Expected**：`internal/operations/attribute_contract_test.go` の `TestTheAttributeContractIsDerivedFromTheDeclarations` が、手書きのWorld宣言から7項目の期待を書き、実装のfacetと照合する。初期値・必須の出所・編集可否の理由・選択範囲・検査（制約/読取の別）・関連削除（on-deleteの宣言状態）を含む。
- **消費者間の一致**：`TestTheSameAttributeContractReachesTheFormTheAPIAndTheDialogue` が、同じWorldからフォーム・API・対話を導出し、フォームのfacetが契約と同一であること、APIの `default`／`enum`／`maxLength`／`x-tei-editable` がfacetに追随すること、対話スロットの `default`／`maxLength`／`checks` が追随することを確かめる。`cmd/tei/cli_attribute_contract_surfaces_test.go` は、**出荷する3コマンド関数**を実行して同じ一致を確かめる。
- **宣言変更の負例**：`TestAnInitialValueDeclarationMovesTheFacetTheFormAndTheAPI` が、`value` 句を1つ消すと、契約・フォーム・APIのすべてから初期値が消えることを確かめる（どれかが自前で持てば落ちる）。
- **APIの独立Expected**：`internal/operations/testdata/operation_api_reference_update.json` に、更新の業務キーが編集不可であることとその理由を手書きで加えた。
- **宣言値の独立Expected**（§6.1）：`internal/validation/attribute_value_clause_test.go` が、語彙内・語彙外・継承・狭めた別名・明示空文字の初期値・`max-length`（符号位置）・値句なし・違反した規則ごとに1診断を、手書きの型と属性から固定する。`internal/semantic/effective_type_values_test.go` は継承の読み（自分の値を優先・空のValuesは未宣言として継承・循環で止まる）を固定し、`internal/operations/inherited_value_vocabulary_test.go` は同じ継承値が属性契約・フォーム・APIへ届くことを確かめる。
- **GUI側の一致**：`internal/studiohost/operation_form_attribute_contract_test.go` が、Studioホストの `ViewOperationForm` を実行し、返る各フィールドの `attributeContract` が参照Workspaceの操作契約のfacetと**JSONバイト一致**することを固定する（画面がfacetを独自導出する経路を閉じる）。ただしStudioの**描画計画**への適用はまだで、[#8010](https://github.com/hat47x/tei-platform/issues/8010) に分けた。
- **画面の初期値の5状態**：`cmd/tei-studio/test/operation-form.test.mjs` の `the initial-value column keeps the five answers distinct` が、宣言値・明示空・宣言なし・適用対象外（create以外）・facetなしを区別し、宣言値以外は入力へ補完しないことを固定する（#8132 PR3）。
- **統合**：PR [#7969](https://github.com/hat47x/tei-platform/pull/7969) のCIは全26チェックpass（`repository-health` 18m12s、`reference-self-build` 7m51s、実PostgreSQL 4ジョブ、WebView2 smokeを含む）。`mergeStateStatus: CLEAN` を確認してmainへ統合した（merge `a589b62329`）。
- **状態**：上記は**試験だけ**の確認である。実PostgreSQL・実画面での表示、実Providerの強制、実クライアントの受領は**未確認**（この契約は読取り専用の投影であり、実行を主張しない）。

## 8. 未決と次の担当

残る作業は、既存の親Issueへ接続する子IssueまたはSpec Issueとして起票済みである（2026-12-09）。**属性契約の意味（`not-declared` は「宣言が無い」）を変えずに進める。**

| # | 残る作業 | 起票先 | 境界 |
| --- | --- | --- | --- |
| 1 | 導出（仮想項目）・関連更新（更新時ポリシー／EffectRule）の宣言への接続。**導出は未宣言のまま**（§8.1）。**その「宣言が無い」ことをモデルと構文の閉包試験で機械化**（§8.2）。**EffectRuleは操作レベルの`relatedUpdateEffects`として最小実装済み**（PR #8053） | [#8011](https://github.com/hat47x/tei-platform/issues/8011)（[#1129](https://github.com/hat47x/tei-platform/issues/1129) 子） | 新しいRule Engine／Hook Engineを作らない。実行順序・原子性・実DB副作用は #1129 の受入のまま |
| 2 | Studioの描画計画へ7項目のfacetを写す（初期値のヒント・maxLength・検査・編集可否の理由・関連削除の宣言状態）。**初期値の欄は5状態（宣言値・明示空・宣言なし・適用対象外・facetなし）を区別する**（PR3 実装済み） | [#8010](https://github.com/hat47x/tei-platform/issues/8010) | 画面側で再導出しない。初期値を保存値の既定として自動入力しない |
| 3 | `not-declared` の理由を閉じたコード集合にし、Consumerの分岐を散文依存から外す | [#8012](https://github.com/hat47x/tei-platform/issues/8012) | `not-declared` の意味と自由文は変えない。追加のみの互換性判断を明記する |
| 4 | 設定表・メッセージ表のセル宣言と属性契約の7項目の関係（初期値・必須・編集可否の同名の意味を混ぜない） | [#8013](https://github.com/hat47x/tei-platform/issues/8013)、[#7160](https://github.com/hat47x/tei-platform/issues/7160) へ連絡済み | 設定設計の未決（結び付け記録・訳文委譲）を先取りしない |
| 5 | 物理への運搬（初期値のDDL `DEFAULT`、`required` とNOT NULL、`on-delete` と外部キー、候補キーとUNIQUE） | 既存の`REQUIRED_NOT_CARRIED_BY_STORAGE`・`ON_DELETE_NOT_CARRIED_BY_STORAGE`・`CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE`警告と、`on-delete`のDDL運搬を進める並行作業 | 属性契約は**宣言側の読み**であり、物理側の強制を主張しない |
| 6 | CLIの独立コマンド `tei attribute-contract` | 現時点では**作らない**（`operation-form`／`operation-contract`／`operation-api` が同じ値を運ぶ） | 必要になったら `tei commands` の広告・契約表との整合を伴って足す |

このうち 1 と 5 は、属性契約の外側（宣言の意味と物理強制）の設計判断であり、属性契約のschemaVersionや `not-declared` の意味を変えない。2〜4 は属性契約の消費者・語彙の整理であり、どれも既存の契約値を読む側の変更である。

### 8.1 導出・関連更新の宣言への接続（設計判断と最小実装、2026-12-09、#8011）

**導出（`derivation`）は `not-declared` を維持する。** 値を計算で導出する宣言は現行のWorldに無く、属性へ「計算で値を産む」宣言を足すかはDSLの意味追加（#4359/#1129）の設計判断である。`Validation` は値を検査する宣言であって計算の宣言ではない。`Attribute.Value` は初期値の提案である。したがって、この契約は導出の宣言が入るまで `not-declared`＋`no-derivation-declaration` を正しく返し、推測で `declared` にしない。

**関連更新は、既存の `EffectRule` を操作レベルの宣言として読む（最小実装）。** `EffectRule` は「どの能力の周辺で、どの段階に、どのDataへ、どの能力を介して、失敗時にどうするか」を宣言している。操作の `binding` が能力を名指すとき、`OnCapability` がその能力と一致する規則は、その操作が起こす**関連更新の意図**として読める。属性契約に `relatedUpdateEffects`（`tei.operations.attribute-contract/v0` の追加欄）として次を運ぶ。

- `state`: `declared`／`not-declared`。宣言が無い場合は理由コード `no-bound-capability`（操作にbindingが無い）または `no-effect-rule-for-operation`（bindingはあるが規則が無い）。
- `rules`: `ID`・`OnCapability`・`Stage`・`EffectKind`・`EffectData`・`ViaCapability`・`OnFailure` を宣言から写す。
- 権限限界: `EffectRule` は**宣言された意図**であり、実行されたこと・受領されたことの証拠ではない。`integration-surface` の既存投影と同じ宣言を読み、実行の観測を主張しない。

**`on-delete` と update policy を混ぜない。** 属性ごとの `onDelete` は Relation の `on-delete`（関連行の**削除**の政策）だけで、更新時の振る舞いを `on-delete` から読み替えない。更新時の関連行ポリシー（cascade／preserve／restrict）は、宣言が無い限り `not-declared` であり、文章で「こう動くはず」と補わない。

**物理層への運搬との境界（実測）。** `Relation.OnDelete` の宣言は DDL へ運ばれない。2026-12-09 に最小Workspaceで実測した: (1) 意味の関係に `on-delete cascade` を書き、persistence に `foreign-key` を宣言しない場合、`tei desired-schema -format sql` は `FOREIGN KEY` も `ON DELETE` も出さない。(2) 物理の `foreign-key ... on-delete cascade` を宣言した場合だけ `ON DELETE CASCADE` を出す。コード上も `internal/database/persistence/realize.go` は `ForeignKeyMapping.OnDelete` だけを `physical.ForeignKey` へ写し、`semantic.Relation.OnDelete` を読む経路は無い。したがって属性契約の `onDelete` は**宣言の読み**であり、物理制約が存在する・強制されることを主張しない（`AuthorityLimits` に固定済み）。意味の `on-delete` を物理へ運ぶ作業は未統合（旧PR [#8124](https://github.com/hat47x/tei-platform/pull/8124) はclose）であり、**物理強制の有無は未確認**。統合後は同様の実測をこの節へ追記し、属性契約側の欄は変えない（宣言と物理は別の資格）。

**受入（設計と最小実装）:** `examples/stock-ledger` の実Worldで `relatedUpdateEffects` が `declared` と規則を返すこと、bindingや規則を外した変異で `not-declared` と理由コードになること、属性契約の他の6項目が変わらないこと。実DB・実行・受領は未確認（宣言の読みのみ）。

### 8.2 「宣言が無い」ことの実測と閉包試験（2026-12-09、#8011）

§8.1 の「導出・更新時関連行ポリシーは `not-declared`」を、**推測ではなく受理された語彙の実測**として固定する。追加した試験は `internal/semantic/derivation_and_update_policy_absence_test.go` で、**本番コードは変更しない**。

**実測したこと。**

| 対象 | 実測 | 帰結 |
| --- | --- | --- |
| `semantic.Attribute` の宣言欄 | `ID`・`Symbol`・`Description`・`Display`・`TypeRef`・`Required`・`Immutable`・`Role`・`Value`・`MaxLength` の10欄だけ。計算を宣言する欄は無い | `derivation` は `not-declared` のまま |
| `semantic.Relation` の宣言欄 | `ID`・`Symbol`・`Target`・`Cardinality`・`Keys`・`OnDelete`・`JoinTable` の7欄だけ。**削除**の政策 `OnDelete` はあるが、更新時の政策は無い | 属性ごとの `onDelete` は `on-delete` だけを読み、update policy を読み替えない |
| `semantic.EffectRule` の宣言欄 | `ID`・`OnCapability`・`Stage`・`EffectKind`・`EffectData`・`ViaCapability`・`OnFailure` の7欄だけ。**どの属性の変更で起こるか**を述べる欄は無い | 操作レベルの `relatedUpdateEffects` は宣言できるが、属性レベルのトリガーは `not-declared` |
| 構文（属性のoption） | 受理するのは `description`・`display`・`value`・`required`・`max-length`・`immutable`・`role`。`derived`・`computed`・`virtual`・`formula "..."`・`expression "..."` は解析エラー | 著者が計算を書く語が無い |
| 構文（Relationのpolicy） | 受理するのは `on-delete` だけ。`on-update`・`update-policy` は解析エラー | 更新時ポリシーの語が無い |

**参照した既存整理。** `internal/semantic/derivationref` はパッケージ冒頭で「実験的・隔離された契約圧力試験であり、Canonical model でも汎用式言語でも受理済みAPIでもない」と明記されている。`plan/design/DATA_DERIVATION_REFERENCE_CONTRACT.md` は「検証案」であり、属性には静的な性質（型・Facet・NULL・保存性・**仮想属性**）を置き、**計算式の本文と実行順序は別の場所（Table Script／Data Rule）へ置く**整理を提案している（#1637/#1640/#1641）。どちらも、いま属性の「計算」を宣言する受理済み構文ではない。

**試験の効き方（負例で確認）。** 閉包試験は次の2つの変異で落ちることをローカルで確認した（変異はrevert済み）。

1. `semantic.Attribute` に `DerivationRef` 欄を足す → `semantic.Attribute fields=...; a field was added or removed, so the attribute contract's facets must be re-read`。
2. `semantic.Relation` に `OnUpdate` 欄を足す → `... an update-time related-row policy would change what the attribute contract may state`。

**決定。** 導出・属性ごとの更新時関連行ポリシーは、**受理済みの宣言が無い限り `not-declared` を維持する**。推測で `declared` にせず、新しいDSLキーワードもこの契約の都合で足さない。将来、宣言を採用する場合は [#4359](https://github.com/hat47x/tei-platform/issues/4359) のDSL統合設計（または #1637／#1640／#1641 の承継先）で意味を決め、**その変更はまず閉包試験を落とす**——落ちた時点が、属性契約の §8.1 と `authorityLimits` を読み直す合図である。新しいRule Engine／Hook Engineは作らない。

**未確認。** この閉包は「受理済み構文に語が無い」ことの確認であり、将来の構想や別DSL（`derivationref` の実験）を否定しない。実DB・実行・受領は未確認。

## 9. 既存設計との関係

| 文書 | 関係 |
| --- | --- |
| [操作契約から対話チャネルを導出する](OPERATION_DIALOGUE_CHANNEL_DESIGN_2026-12.md) | 対話チャネルは本契約の消費者。スロットの名前・必須・値集合の規則を変えず、宣言のあるfacetを追加で読む |
| [標準CRUDの導出](DERIVED_CRUD_OPERATION_DESIGN_2026-11.md) | 操作契約の型（入力・業務キー・規則・更新範囲）の正本。本契約はその属性側の半分 |
| [保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md) | 契約は実行権限ではない、の原則を属性契約にも適用する |
| [X-TEA受容設計](XTEA_LOWCODE_RECEPTION_ARCHITECTURE_2026-11.md) | 旧実装が`TypeOptions`/`FieldOptions`の文字列に混ぜていた値域・編集可否・初期値・導出を、宣言の軸ごとに分けて読む |
| [旧LowCodeバックエンドの受容](LEGACY_LOWCODE_BACKEND_RECEPTION_2026-11.md) | A15e-7の未決に (c) 初期値提案として答え、意味と物理の分離を保つ |
| [Data導出の契約](DATA_DERIVATION_REFERENCE_CONTRACT.md) | 初期値・Draft・保存前・確定の評価時点を分ける既存整理。本契約はその「項目の静的Facet」を操作一件の読みとして具体化する |
| [設定の表と値の持ち主](SETTINGS_TABLE_AND_OPERATION_DELEGATION_2026-12.md) | 設定セル・メッセージ列の「初期値」「必須」「編集可否」は**別の契約面**。同名の語の意味を混ぜない（同文書 §4.10・[#8013](https://github.com/hat47x/tei-platform/issues/8013)） |
