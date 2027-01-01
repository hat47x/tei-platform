# 決定表を書く・読む・確かめる

業務の判断を Markdown の表として書き、機械が読める形にするための手引きです。対象は**業務専門家**（業務の決め方を知っている人）で、プログラミングの知識は要りません。

設計の経緯と実装の詳細は [BRMS 決定表の設計記録](../plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md) にあります。この文書は「どう書くか」「どう読むか」「どう確かめるか」だけを扱います。

**この文書の例と出力は、実物の `tei` で走らせて確かめたものです。** 確かめていない主張は書いていません。

## 1. 決定表とは

「この記録は、どの条件に当たるか。そのとき何を答えるか」を、行の集まりとして書いたものです。

```markdown
<!-- tei: decision of sales.discount_rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 10000 | 0 |
| "standard" | 10000 .. | 5 |
| "premium" | 0 .. | 10 |
```

- 1 行が 1 つの決め方です。
- 左の列が**条件**、最後の列が**答え**です。
- 表の上の `<!-- tei: ... -->` が、この表を何と呼ぶか・どう当てるかを書きます。

## 2. 表の上の印の書き方

```
<!-- tei: decision of <演算子> <一致方針> [within <入力> <範囲>]... [answers <型>] [after <演算子> [takes <入力>]]... -->
```

角括弧は省略できます。`within`・`answers`・`after` は**順番を問いません**。

| 部分 | 書くこと | 例 |
| --- | --- | --- |
| `decision of` | この決定の名前（演算子） | `sales.discount_rate` |
| 一致方針 | `unique` か `first`（次節） | `unique` |
| `within` | この決定が答える範囲（入力ごとに 1 回） | `within purchase_amount 0 .. 10000` |
| `answers` | 答えの型（表ごとに 1 回） | `answers text` |
| `after` | 先に決める別の決定 | `after sales.rate` |
| `takes` | その答えを入れるこの表の入力 | `after sales.rate takes band` |

## 3. 一致方針（`unique` と `first`）

行が複数当たったときの扱いを決めます。

| 方針 | 複数の行が当たったとき | 表の順序の意味 |
| --- | --- | --- |
| `unique` | **競合**として報告する（答えは決まらない） | 優先順位ではない |
| `first` | **上から順に見て最初に当たった行**が答え | **優先順位** |

**`first` は重なりを「正しい」とは言いません。** 二つの行が同時に当たるということは、答えが並び順で決まるということです。並び順を見ない読者には、その答えを検証できません。だから `first` の表でも、重なりは**指摘として報告されます**。

`first` を使うのは「上の行ほど優先したい」と業務で決めているときです。なんとなく重なったときではありません。

## 4. 条件の書き方

| 書き方 | 意味 | 例 |
| --- | --- | --- |
| `0 ..< 10000` | 0 以上、10000 **未満** | 下の帯 |
| `0 .. 10000` | 0 以上、10000 **以下** | 両端を含む |
| `10000 ..` | 10000 **以上**（上限なし） | 上の帯 |
| `10000` | ちょうど 10000 | 一点 |
| `"standard"` | 文字。**二重引用符で囲む** | 会員区分 |
| `true` / `false` | 真偽 | フラグ |

- 数値は**誤差のない小数**として比べます。`0.1` のような書き方でも丸めは起きません。
- 文字を引用符なしで書くと、**解析が拒否します**。実際のエラーは
  `condition "standard" is not a range ..., a number, a text in quotes, or the word true or false` です。
  **文字は必ず引用符で囲んでください。**

## 5. 答えの書き方

答えの列は、`answers` で宣言した型に合わせます。宣言しない場合は書いたとおりに扱われます。

```markdown
<!-- tei: decision of sales.band unique answers text -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | "small" |
| 10000 .. | "large" |
```

この表は `tei validate` を**警告なしで通ります**（数だけを読み、上限なしの行で上まで覆っているため）。

## 6. 決定どうしの順序（`after`）

「この決定は、あの決定を先に決めてから当てる」と書きたいときに使います。

```markdown
<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 10000 .. | 2 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 0 ..< 2 | 10 |
| 0 ..< 10000 | 2 .. | 20 |
| 10000 .. | 0 ..< 2 | 30 |
| 10000 .. | 2 .. | 40 |
```

- `after sales.rate` — `sales.rate` を先に決めます。
- `takes band` — その答えを、**この表の `band` 列**に入れます。

この表は `tei validate` を**警告なしで通ります**。

### `band` を `1` と `2` で書かない理由

`band` の行を `1` と `2 ..` と書くと、解析は**「1 と 2 の間を覆っていない」**と指摘します。実際の指摘はこうです。

```
DECISION_GAP  no row of this group applies to a record between 1 and 2;
              the record is purchase_amount = [0, 10000), band = 1.5
```

**数は連続として扱われる**ので、`1` と `2` の間（1.5 など）が残ります。だから `0 ..< 2` と `2 ..` のように、**数直線を隙間なく覆う**ように書きます。

これは `band` が「1 か 2 のどちらか」という**符号**のつもりでも同じです。機械には「数」としか見えないので、覆っていない間を指摘します。符号として使いたいときは、`answers` を `text` にして文字で答えるか、`0 ..< 2` / `2 ..` のように帯で書いてください。

### `takes` を書かないと、答えは渡りません

順序だけ書いた表では、先の決定は決まりますが答えは入りません。実際に走らせると次のように出ます。

```
before: sales.rate answered 1 (row 1)
sales.final_rate	undecided (not read: band)
```

「値が無い（`no value`）」ではなく「**読まれていない（`not read`）**」と出るのが要点です。順序だけでは値は来ない、ということがここに現れます。

### 循環は答えを出せない

A が B の後、B が A の後、と書くと環になります。環の中の決定は答えを出せません。解析はこれを**指摘**として報告します。

## 7. 答える範囲（`within`）

表が答えられる範囲を業務の言葉で宣言します。

```
<!-- tei: decision of sales.shipping unique within weight 0 .. -->
```

**`within` を書くと、解析は「行が始まる前の穴」も証明します。** 書かないと、表に書いた最初の行より下については「当たる行が無い」と言えません。実際に走らせた結果は次のとおりです。

| 表 | 報告される指摘 |
| --- | --- |
| `within` なし（行は `10 ..< 20`、`20 .. 50`） | 50 より上を覆っていない、だけ |
| `within weight 0 .. 50` あり（同じ行） | 上と同じ**＋「0 から答えると言っているが行は 10 から始まる」** |

`within` は**下側の境界**に効きます。行が閉じた上限で終わっているときの「上を覆っていない」は、`within` の有無にかかわらず報告されます。上の例でも `20 .. 50` は 50 で終わるので、50 より上が指摘されます。**上まで覆うには、最後の行を `20 ..`（上限なし）にします。**

## 8. 確かめ方

### 8.1 全体を検証する

```
tei validate -workspace <workspace>
```

決定表の重複・重なり・抜けが警告として報告されます。問題が無ければ `ok` とだけ出ます。

### 8.2 一枚の記録で試す

```
tei decide -workspace <workspace> -operator sales.band \
  -values purchase_amount=5000
```

出力:

```
sales.band	row 1	answer "small"
```

`-format json` で機械可読にもできます（応答は封筒で、判定の報告は `result` の中にあります。詳しくは §13.3）。

### 8.3 順序のある決定を試す

```
tei decide -workspace <workspace> -operator sales.final_rate \
  -values purchase_amount=5000 -feed sales.rate=band
```

出力:

```
before: sales.rate answered 1 (row 1), fed band
sales.final_rate	row 1	answer 10
```

`-feed 先の演算子=この表の入力` で、先の答えをどの入力へ入れるかを渡します。表に `takes` を書いてあれば、`-feed` は不要です。

### 8.4 記録の集まりで試す

```
tei decide -workspace <workspace> -operator sales.band \
  -records records.json
```

`records.json` は記録の配列です。集まりの中の各記録は**それぞれ独立に**決まります。

**`-records` に書くのは、表が読む入力の値です。** 表に `derives`（§13.7）を書いていても、規則からは導きません。導出の元になる項目（canonical属性ID）を書くと、`the decision reads no input named ...` と断ります。導出が要る記録は、`-record`（§13.10）で1件ずつ当てます。同じ記録が2件あれば、2件として答えます。

**`-format markdown` を付けると、集まりが一枚のページになります。** 件数の要約と、記録ごとの一行（判定・行・答え・補足）を持ちます。`examples/decision-table` の表に3件を当てた実測出力です。

```
$ tei decide -workspace examples/decision-table -operator sales.shipping_band -records records.json -format markdown
# sales.shipping_band

- 定義: `semantic/sales/shipping-band.tei.md`
- 一致方針: `unique`（一つの記録に当たる行はちょうど一つ。二つ当たれば競合として報告する）

## この記録の集まり

3 件を当てました。一致 3 件、当たらない 0 件、競合 0 件、判定できない 0 件。

| 記録 | 判定 | 行 | 答え | 補足 |
| --- | --- | --- | --- | --- |
| #0 | 一致（`matched`） | 1 | `500` | |
| #1 | 一致（`matched`） | 2 | `300` | |
| #2 | 一致（`matched`） | 3 | `0` | |
```

**当たらなかった記録・判定できなかった記録・競合した記録は、補足の列に理由が出ます。** 下は同じページの行の形です（当たらない・未決は上の表と同じ `unique` の表、競合は行が重なる表で実測）。

```
| #2 | 当たらない（`no-match`） | | | この記録に当たる行はありません |
| #3 | 判定できない（`undecided`） | | | 読み取っていない入力（not read）: purchase\_amount |
| #4 | 判定できない（`undecided`） | | | 記録に値がない入力（no value）: purchase\_amount |
| #5 | 競合（`conflict`） | | | 当たった行: 1, 2 |
```

（`purchase\_amount` は Markdown の表示都合で `_` をエスケープした生の文字列で、読者には `purchase_amount` と見えます。）

**記録ごとの先行判定（`after` の前段が答えた内容）は、このページには出ません。** 集まりのページは「どの記録が答えられたか、どの記録が答えられなかったか」を述べるもので、記録ごとの前段の内訳は JSON 形にあります。

### 8.5 決定の一覧を見る

```
tei decisions -workspace <workspace>
```

すべての決定を、行・入力・指摘・順序とともに一覧します。

```
tei decisions -workspace <workspace> -operator sales.final_rate -format mermaid
```

で関係の図に、`-format markdown` で共有できる一枚のページになります。

### 8.6 その読みが当てなかった決定を見る

`tei view` は、読んだ行に当てる決定表だけを当てます。**順序を述べる決定は、前段と一緒に当てます**（`after ... takes band` と書いてあれば、前段を先に決め、その答えを `band` に入れてから当てます）。

それでも当てられなかった決定は、**黙って消えません。** 次のように告げます。

```
decision sales.final_rate not-applied (the rows of sales.order_line do not carry the input band,
so this decision was not applied to them)
```

理由は二種類あり、**次にすることが違います**。

| 理由 | 意味 | 次にすること |
| --- | --- | --- |
| `do not carry the input` | その入力は**その行に無い**。別の Data を読めば来るかもしれない | その入力を読む Data を読む |
| `is fed by the earlier decision ... reading the rows cannot supply it` | その入力は**先の決定の答え**なのに、前段と一緒に当てられなかった（行に同じ型の項目が無い等） | 表の `takes` と、行が持つ項目の型を見る |

`-format json` では `decisionNotApplied` に、`-format html` では「当てなかった決定」の節に出ます。**三つの形は同じことを告げます。**

**「当てなかった」は「一致した」ではありません。** 答えが出ていないだけです。

当てた決定の、行ごとの判定・答え・理由は、`-format json` では `decisionPerRow` に、`-format html` では各行の表に出ます。text には出ません。

## 9. 結果の読み方

決定を当てると、四つのうち一つが返ります。**実際の出力**は次のとおりです。

| 結果 | 出力 | 意味 | 次にすること |
| --- | --- | --- | --- |
| `matched` | `row 1	answer "small"` | 当たった行が一つ。答えが出た | — |
| `no-match` | `no row applies to this record` | すべての値を読み、どの行も当たらなかった | 表にその記録を足す |
| `conflict` | `more than one row applies: rows 1, 2` | 二つ以上の行が当たった（`unique`） | 行を分けるか、`first` にするかを業務で決める |
| `undecided` | `undecided (no value: purchase_amount)` | 値が無いので決められない | 値を渡す |
| `undecided` | `undecided (not read: band)` | 値が読まれていないので決められない | 順序なら `takes` を書く／`-feed` を渡す |

**`undecided` は「決められない」であって「当たらない」ではありません。** そして `no value`（その値が無い）と `not read`（誰も読んでいない）は**別**です。次にすることが変わるので、どちらかを見てください。

## 10. 指摘（警告）の読み方

`tei validate` が出す指摘には、性格の違うものがあります。

| 種類 | 意味 | 例 |
| --- | --- | --- |
| `DECISION_GAP` | **証明できた**穴。この記録に当たる行が無い | 行が 1000 で終わり、次が 2000 から始まる。真偽値の組み合わせが一つ書かれていない |
| `DECISION_OVERLAP` | **証明できた**重なり。二つの行が同じ記録に当たる | `0 ..< 1000` と `500 ..` |
| `DECISION_DUPLICATE` | 同じ条件の行が二度書かれている | 同じ行の写し |
| `DECISION_CYCLE` | 順序が環になっている。環の中の決定は答えを出せない | A が B の後、B が A の後 |
| `DECISION_UNPROVED` | **証明できなかった**。穴や重なりが無いとは言えない | 文字の入力を読む表（値の全体が表に書かれていない） |

`GAP` が示す記録には、当たる行がありません。数はそのまま `tei decide` に渡せて、答えは「当たる行なし」（`no-match`）になります。`unit_price = [0, 50)` のような範囲は「0以上50未満のどの値でも」という意味です。示されていない入力は、どの値でも結果が同じです。

`GAP`・`OVERLAP`・`DUPLICATE`・`CYCLE` は「**そうなっている**」という証明です。`UNPROVED` は「**分からない**」であって「問題ない」ではありません。文字の入力を読む表は、値の全体を表が書いていないので、必ず `UNPROVED` になります。これは表の欠陥ではなく、**解析が証明できないことの正直な申告**です。

真偽値の入力は `true` と `false` しか取らないので、全体が分かります。数値の入力が無い表では、次のように調べます。

- 真偽値だけを読む表は、すべての組み合わせ（3列なら8通り）を行と比べます。書かれていない組み合わせは、一つずつ `GAP` で示します。すべて書かれていれば `GAP` も `UNPROVED` も出ません。同じ条件の行や重なりは、別に `DUPLICATE`・`OVERLAP` で出ます。
- 文字も読む表は、行に書いた文字ごとに真偽値の組み合わせを調べます。書かれていない文字については分からないので、`UNPROVED` も出ます。
- 真偽値の入力が7列以上なら、組み合わせを調べず、`UNPROVED` に理由を書きます。

真偽値の組み合わせの `GAP` が示すのは、値がそろっているのに当たる行が無い記録です。その記録を `tei decide` で試すと「当たる行なし」（`no-match`）になります。値が空の記録や、値を読んでいない記録は「判定不能」（`undecided`）で、`GAP` には含まれません。

数値と真偽値の両方を読む表と、`any` の入力がある表では、真偽値の組み合わせは調べません。`UNPROVED` が出ます。

`CYCLE` は表ではなく**表どうしの関係**の指摘です。環になっている決定は、どれも答えを出せません（§6 の「循環は答えを出せない」）。

## 11. 読者が確かめられること・確かめられないこと

この仕組みが保証すること:

- 表に書いた条件の**重なり・抜け**を、範囲と数値の比較で証明します（標本抽出ではありません）。
- 答えが**どの行から来たか**を、行番号で示します。
- 各行が**なぜ当たった／当たらなかった**かを、条件ごとに示します。
- 決定どうしの**順序と環**を示します。

保証しないこと:

- その表が**業務として正しい**こと。表を書いたのは人で、受理するのも人です。
- `matched` が**操作の許可**であること。決定は判断であって、実行の許可・保存・外部効果の成功ではありません。
- 実データベースの**すべての行**について。読んだ行についての答えです。
- `UNPROVED` が出ていないこと。それは「証明できた」ではなく「証明を試みた範囲では何も出なかった」です。真偽値だけを読む表なら、試みた範囲は全組み合わせなので、どの組み合わせにも行があると言えます。答えが正しいとは言えません。

## 12. うまくいかないときの見どころ

| 症状 | 見るところ |
| --- | --- |
| `is not a usable input name` と言われる | 入力名は小文字で始め、英数字と `_` だけ（`[a-z][a-z0-9_]*`）。`memberClass` は不可、`member_class` にする |
| 文字が条件として読まれない（`a text in quotes` と言われる） | 文字を二重引用符で囲んでいない |
| 「下げられない」と言われる | その表を Go の関数にするときの制限。ページの `- 生成Go:` の行に理由が書いてある |
| 順序は書いたのに答えが来ない | `takes` を書いていない。順序だけでは値は渡らない |
| 下の帯の抜けが指摘されない | `within` で答える範囲を宣言していない |
| 「1 と 2 の間を覆っていない」と指摘される | 数は連続。`0 ..< 2` と `2 ..` のように数直線を隙間なく覆う |
| 「50 より上を覆っていない」と指摘される | 最後の行を `50 ..`（上限なし）にしていない |

## 13. ひととおり試す

小さな作業領域を作り、書く→確かめる→読む、を一度通します。**下の出力は実物の `tei` で走らせた結果です。**

### 13.1 用意するもの

`tei.workspace.yaml`、Data、演算子、決定表の4つです。

```yaml
# tei.workspace.yaml
workspace: walk
formatVersion: 1
sources:
  - semantic
languages:
  - tei.authoring/v1
```

```tei
namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
```

```tei
namespace sales

operator sales.band:
  takes purchase_amount: number
```

```markdown
# 数量の区分

<!-- tei: decision of sales.band unique answers text -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | "small" |
| 10000 .. | "large" |
```

### 13.2 検証する

```
$ tei validate -workspace <workspace>
ok
```

**`ok` は「指摘が無い」**という意味です。この表は数だけを読み、`10000 ..` で上まで覆っているので、穴も重なりも証明されません。

### 13.3 一枚の記録を当てる

```
$ tei decide -workspace <workspace> -operator sales.band -values purchase_amount=5000
sales.band	row 1	answer "small"
```

`-format json` を付けると、**なぜその行か**まで出ます。応答は封筒で、判定の報告は `result` の中にあります（`schemaVersion` は `tei.cli.decide/v1`）。

```json
{
  "schemaVersion": "tei.cli.decide/v1",
  "ok": true,
  "result": {
    "operator": "sales.band",
    "outcome": "matched",
    "row": 1,
    "answer": "\"small\"",
    "reasons": [
      { "row": 1, "applies": true,
        "conditions": [ { "input": "purchase_amount", "stated": "[0, 10000)",
                          "held": "5000", "matched": true } ] },
      { "row": 2, "applies": false,
        "conditions": [ { "input": "purchase_amount", "stated": "[10000, +inf)",
                          "held": "5000", "matched": false } ] }
    ]
  }
}
```

失敗のときは同じ封筒が `ok:false` と `error`（`code`・`message`）を持ち、標準エラーは空です。`-format` を付けない text の出力は従来のままです。`matched`・`no-match`・`conflict`・`undecided` は判定の答えであり、失敗ではありません。

`stated` が**表に書いた範囲**、`held` が**記録の値**、`matched` が**その条件が成り立ったか**です。業務専門家はこの3つを見て、答えが正しいかを自分で確かめられます。

スクリプトからこの応答を読むときは、**判定状態を数値に落とさない**でください。`matched`・`no-match`・`conflict`・`undecided` はすべて処理成功（`ok:true`・終了コード0）であり、`result.answer` をそのまま金額として読む単純な式は、no-match や conflict を「0円」と誤って解釈します。次の例は、処理の成功と業務の結果を分けて確認する最小の形です（Bash の例。`jq` が無い環境では任意の JSON パーサで同じ順で確認します）。

```bash
tei decide -workspace <workspace> -operator sales.band \
  -values purchase_amount=5000 -format json \
  | jq -e 'select(.ok == true)                      # 処理の成功（終了コード0と二重に確認）
           | select(.schemaVersion == "tei.cli.decide/v1")
           | .result' \
  | jq -e 'select(.outcome == "matched")            # 業務の結果を名前で確認する
           | .answer'                               # answer は表が定めた型の文字列
```

終了コードの非0と `ok:false` は処理の失敗（引数不正、Workspace の読込み失敗など）です。`outcome` 以外の判定状態で金額を補完したり、`answer` の型を推測して数値へ変換するのは、表が定めた意味を上書きするので避けます。#1168 の送料決定表をスクリプトから使う場合も、この順で確認してください。

**`-format markdown` を付けると、同じ一つの答えが、業務の関係者へそのまま渡せる一枚になります。** §13.1 の作業領域（`tei validate` が `ok`）で実際に走らせた出力です。

```
$ tei decide -workspace <workspace> -operator sales.band -values purchase_amount=5000 -format markdown
# sales.band

- 定義: `semantic/band.tei.md`
- 一致方針: `unique`（一つの記録に当たる行はちょうど一つ。二つ当たれば競合として報告する）

## この記録の判定

- 結果: 一致（`matched`）
- 答えた行: 1
- 答え: `"small"`

## 読む値

| 行 | この行が当たるか | 入力 | 表の条件 | 記録の値 | 条件が成り立つか |
| --- | --- | --- | --- | --- | --- |
| 1 | はい | purchase\_amount | \[0, 10000) | 5000 | はい |
| 2 | いいえ | purchase\_amount | \[10000, +inf) | 5000 | いいえ |

## この判定の範囲

- the answer is a judgement, not permission to execute (isApproval=false)
- approval authority, signature and host authorization belong to their owners
- a record the inference could not read stays undecided; undecided is not no-obligation
```

**同じ記録で、判定できなかったときの出力**（`-values purchase_amount=null`、値が無い場合）。

```
$ tei decide -workspace <workspace> -operator sales.band -values purchase_amount=null -format markdown
...
## この記録の判定

- 結果: この記録では判定できません（`undecided`）。
- 記録に値がない入力（no value）: purchase\_amount
```

**読み取っていない入力と、記録に値がない入力は、別の行として出ます。** 前者は「not read」、後者は「no value」です。両方ある記録では両方が出ます。この区別は text と json でも同じです。

`text`・`json`・`markdown` は**同じ一つの推論**から作られます。同じ記録に対して、三つの形の判定状態・行・答えは一致します。**`-records`（記録の集まり）にも `-format markdown` が使えます**（§8.4 に実測出力）。集まりのページは、件数の要約と、記録ごとの一行を持ちます。

**ページが言っていないこと。** `## この判定の範囲` は json の `authorityLimits` と同じ文言をそのまま出しています（日本語ページに英語のまま出るのは、同じ一つの非主張を二か所に書き分けないためです）。このページは、返した答えと、その根拠として返した条件を示すものです。実行の許可・署名・Hostの認可・Ownerの意味受理・表全体の評価完了・DBの全行の被覆は、このページでは示していません。

### 13.4 共有できるページにする

```
$ tei decisions -workspace <workspace> -operator sales.band -format markdown
```

表・入力・行・指摘・順序・生成Goの可否が、一枚の Markdown ページになります。そのまま業務の関係者へ渡せます。

**導出を宣言した表は、その宣言も同じページに出ます。** `derives`（§13.7）を書いた表のページには、`読む値` の後・`判定表` の前に `## 導出する入力` の節が加わります。`examples/regulation-governance` の `governance.exception_coverage` を実物の `tei` で走らせた出力です。

```
## 導出する入力

この表の mark が規則から導出すると宣言した入力です。規則は mark に書いた順です。値は記録ごとに決まるので、このページには出ません（`tei decide` の答えのページに出ます）。

- `exception_granted` の宣言された規則: `governance.exception.approved_on_is_stated`、…（7規則）…
- `exception_in_period` の宣言された規則: `governance.exception.valid_from_not_after_evaluated_on`、`governance.exception.evaluated_on_not_after_valid_to`
```

**このページは値を持ちません。** 表のページは記録を持たないので導出の値は出せず、記録を当てたときの値は `tei decide` の答えのページ（§13.10）に出ます。並ぶ規則は **mark が宣言した一覧**（書いた順）であり、**評価した規則の全量ではありません**（短絡した規則は宣言されていても読まれない。評価済みの一覧は #8141 の残件）。

**指摘は同じページに、節として出ます。** 環になっている二つの決定（A が B の後、B が A の後）があるとき、決定 A のページに次の節が加わります。

```
## 検査結果

### 表どうしが互いを待っている（循環）

the decisions wait for each other: sales.a -> sales.b; a decision in a cycle cannot be decided from the tables alone
```

（実物の `tei` で `decisions -format markdown` を走らせた出力の形。§10 の `DECISION_CYCLE` が、ここではページの節として読める形になります。環の中の決定は答えを出せないので、ページを見た関係者は「この表はまだ動かない」とその場で分かります。）

`-format mermaid` にすると、決定と入力の関係が図になります。

### 13.5 この通しで分かること

| 確かめたこと | どこで分かるか |
| --- | --- |
| 表が読める | `tei validate` が `ok` |
| どの行が当たるか | `tei decide` の `row` |
| **なぜその行か** | `-format json` の `result` の `reasons`、または `-format markdown` の `## 読む値` |
| 一枚の記録の答えを関係者へ渡す | `tei decide -format markdown`（§13.3） |
| 表そのものを関係者へ渡す | `tei decisions -format markdown`（§13.4） |

### 13.6 答えが「許可」ではないことの表示

`tei decide`（単一recordと `-records` の両方）のJSON応答は、既存の
`tei.cli.decide/v1` 封筒の `result.authorityLimits` に非主張を出します。

- 答えは判断であり、実行の許可ではない（`isApproval=false`）
- 承認権限・署名・Host認可はそれぞれのOwnerが持つ
- 読めなかった入力は `undecided` のままで、「義務なし」ではない

`undecided`・`no-match` は失敗ではなく判断の答えであり、`ok:true` の `result` に
入ります。値を既定値で埋めないこと、答えを実行許可へ昇格させないことは、
この表示とREADMEの両方で述べます。

記録の日付・承認・範囲から事実を導く宣言は、次の §13.7 の `derives` として
**実装されています**。宣言した真偽値の入力は既存規則の三値評価から導かれ、
`tei decide -record` が記録から答えます。**ページとJSONは、導出した入力について
「宣言された規則（mark に書いた順）」と「導出の値、または判定できない理由」を
述べます**（§13.10 に実測出力）。ただし **宣言が実際に評価した規則の一覧**は
まだ返さず、[#8141](https://github.com/hat47x/tei-platform/issues/8141) が扱います。
短絡した規則は「宣言はされているが読まれなかった」ことがあり、**ページが述べる
一覧は宣言であって評価の全量ではありません**。
実DBの行を読む `tei view -environment` も、同じ宣言から行ごとに導きます（§13.7）。

### 13.7 事実の導出を宣言する（`derives`）

決定表の入力のうち真偽値のものは、**どの規則から導くかを宣言**できます。宣言は
表の mark に書き、新しい演算子や推論器は作りません。

```markdown
<!-- tei: decision of governance.exception_coverage unique derives exception_granted from governance.exception.approved_on_is_stated -->
| exception_granted | exception_in_period | answer |
| --- | --- | --- |
| true | true | "exception-covers" |
```

- `derives <input> from <rule>` は、その入力（`truth`）を既存規則の三値評価
  （`satisfied`／`not-satisfied`／未決）に写します。規則を複数書くとANDです。
- 導出できるのは**表が持つ真偽値の列**だけです。表に無い入力・真偽値でない入力・
  Workspaceが宣言していない規則を名指す宣言は、読み込み時に拒否されます。
  同じ入力に2つの導出を書くことも拒否されます。
- **宣言の無い入力は導出しません。** `-values` で呼出し側が与えるか、未決のまま
  残します。既定値で埋めません。
- 宣言の読み取り・解決と `tei decide -record` による記録からの導出は
  [#8141](https://github.com/hat47x/tei-platform/issues/8141)（PR #8206）で実装済みです。
- **`tei view -environment` も、読んだ行から同じ導出をします。** 導く計算をContract QueryのSQLに
  もう一度書く必要はありません。規則を判定できない行では、入力は決まらないままです。
  JSONの `decisionPerRow` の `derived` と、HTMLの各行の理由に、導いた値か、決まらなかった理由が出ます。
- **規則が読む項目と、入力と同じ名前の項目の両方をSQLが返すときは、二つの値が一致する行だけ決まります。**
  食い違う行と、SQLの値がNULLの行は決まりません。SQLの側だけが見ている条件を、黙って外さないためです。
- **同じ名前の項目の値は、規則の代わりにしません。** 規則が読む項目をSQLが返さなければ、その入力は未決です。
- 規則が別のDataの項目か、関係の全行を読むときは、`view` では導けません。同じ名前の項目がある入力は未決にし、
  どちらなのかと規則の名前を理由に出します。同じ名前の項目も無ければ、その決定は当てません（§8.6）。
- 前段の決定がその入力に答えを渡す（`after … takes`）ときは、前段の答えを使います。導かなかった理由は、JSONの
  `decisionTables` の入力の `derivationNotUsed` と、HTMLの「宣言した規則から導かなかった入力」に出ます。
- 前段の決定（`after`）の表に書いた `derives` は、後段を決めるときには使いません。

### 13.8 順序つきの決定を試す

決定どうしに順序がある形も、同じ通しで試せます。**先の決定が答えた値を、後の決定が入力として受け取る**形です。二枚の表と、二つの演算子を用意します。

```tei
namespace sales

operator rate:
  takes purchase_amount: number

operator final_rate:
  takes purchase_amount: number
  takes band: number
```

```markdown
<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 10000 .. | 2 |

<!-- tei: decision of sales.final_rate unique after sales.rate takes band -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 0 ..< 2 | 10 |
| 0 ..< 10000 | 2 .. | 20 |
| 10000 .. | 0 ..< 2 | 30 |
| 10000 .. | 2 .. | 40 |
```

後の表の印に `after sales.rate takes band` と書いてあるのが順序です。**後の決定は、先の決定が答えた band を入力として受け取る**と、表が述べています。

検証して、後の決定を当てます。**`-feed` は要りません。** 表が `takes` で述べているからです。

```
$ tei validate -workspace <workspace>
ok

$ tei decide -workspace <workspace> -operator sales.final_rate -values purchase_amount=5000
before: sales.rate answered 1 (row 1), fed band
sales.final_rate	row 1	answer 10
```

`before:` の行が、**先の決定が何を答え、どの入力へ渡したか**を示します。金額 5000 なら先の決定は band 1 を答え、後の決定は band 1 で 10 を答えます。金額を 50000 に変えると、先の決定は 2 を答え、後の決定は別の行で答えます。

```
$ tei decide -workspace <workspace> -operator sales.final_rate -values purchase_amount=50000
before: sales.rate answered 2 (row 2), fed band
sales.final_rate	row 4	answer 40
```

呼び出し側が `-feed sales.rate=band` と書いても結果は同じです。**表の `takes` が正本**であり、呼び出し側の繰り返しは答えを変えません。

**先の決定が答えられないとき**、後の決定は答えを出さず、`undecided (not read: band)` と、読まれていない入力の名前を出します（§9・§6）。値を別のところから埋めて答えることはありません。

この形も実物で試せます。rate の行は 0 以上だけを覆うので、**負の金額は先の決定が答えられません。**

```
$ tei decide -workspace <workspace> -operator sales.final_rate -values purchase_amount=-100
before: sales.rate did not answer (no-match)
sales.final_rate	undecided (not read: band)
```

`before:` の行は、先の決定が**答えられなかった**ことと、その理由（`no-match`：値は読んだが当たる行が無い）を示します。後の決定は band を別のところから埋めず、読まれていない入力の名前とともに `undecided` になります。先の決定単独で当てると、同じ記録に対して `no row applies to this record` と答えます。

**下の出力は実物の `tei` で走らせた結果です。**

### 13.9 順序つきの通しで分かること

| 確かめたこと | どこで分かるか |
| --- | --- |
| 順序の述べ方が読める | 後の表の印の `after ... takes` |
| 先の決定が答えた値 | `tei decide` の `before:` の行 |
| 後の決定がそれを受けた答え | `tei decide` の `answer` |
| 先が答えられなかったとき | 後の決定が `undecided (not read: <入力>)` |

**下の出力は実物の `tei` で走らせた結果です。** 順序の意味（表の `after ... takes`）・実DBの行への適用・環になったときの指摘は、§6・§8.6・§10 に載っています。

### 13.10 記録から導いて答える（`tei decide -record`）

決定表のmarkに `derives`（§13.7）で導出を宣言した真偽値入力は、`-values` の代わりに
**一つの記録**から導けます。例えば `record.json` に次の合成記録を用意します。

```json
{
  "governance.exception.valid_from": "2026-04-01",
  "governance.exception.valid_to": "2026-06-30",
  "governance.exception.approved_on": "2026-03-15",
  "governance.exception.approved_by": "suzuki",
  "governance.exception.approver_role": "sales-manager",
  "governance.exception.required_role": "sales-manager",
  "governance.exception.requested_by": "sato",
  "governance.exception.evaluated_on": "2026-05-01",
  "governance.exception.revoked_on": ""
}
```

```bash
tei decide -workspace examples/regulation-governance \
  -operator governance.exception_coverage \
  -record record.json \
  -values exception_scope_matches=true
```

現在の導出は `exception_granted` と `exception_in_period` を記録から求めるため、
`-values` では導出しない範囲一致のみを指定します。この合成記録での期待は
`exception-covers` です（`cmd/tei/cli_decide_record_test.go`）。取消日は取得済みで値がない場合に
空文字を明示し、キー欠落（未取得）とは区別します。取消日が承認より前、または評価時点
以前なら承認事実の導出は不成立です。申請者・承認者が取得済みで値がない場合も不成立であり、
未取得は判定不能のままです（他の規則で不成立が確定する場合を除く）。承認role（`approver_role`）は、
統制が要求するrole（`required_role`）と一致しなければ不成立です。要求roleは統制から読んだ値を渡します。
渡さなければ判定不能のままです。実運用の認可を示す例ではありません。

**`-format markdown` を付けると、どの入力が・どの規則から導かれたかがページに出ます。**
上の記録で旧版の `tei` を走らせた出力の一部です。現在の宣言では
`governance.exception.approved_by_is_stated` の直後に `governance.exception.requested_by_is_stated` が、
`governance.exception.requester_differs_from_approver` の直後に承認roleの2規則が加わります。

```
## 導出した入力

この表の mark が導出を宣言した入力です。規則は mark に書いた順で、値はその導出が決めた値です。

- `exception_granted` の宣言された規則: `governance.exception.approved_on_is_stated`、`governance.exception.approved_by_is_stated`、`governance.exception.requester_differs_from_approver`、`governance.exception.approved_not_after_valid_from`、`governance.exception.approved_not_after_evaluated_on`、`governance.exception.revocation_not_before_approval`、`governance.exception.evaluated_before_revocation`
- `exception_granted` の導出の値: `true`
- `exception_in_period` の宣言された規則: `governance.exception.valid_from_not_after_evaluated_on`、`governance.exception.evaluated_on_not_after_valid_to`
- `exception_in_period` の導出の値: `true`
```

**導出が決められなかったときは、値の代わりに理由が出ます**（取消日を書かない記録で実測）。

```
- `exception_granted` の導出: 判定できない（rule governance.exception.evaluated\_before\_revocation is undecided）
```

これは **mark が宣言した規則の一覧**（書いた順）と、**その導出が決めた値**です。
短絡した規則は宣言されていても読まれないことがあるため、**この一覧は「評価した規則の
全量」ではありません**。評価済みの範囲を返すことは [#8141](https://github.com/hat47x/tei-platform/issues/8141)
の残件です。`-record` を付けない `-values` の答えには、この節は出ません（導出をしていないため）。

- `-record <file>` は **canonical属性ID→値** のJSONオブジェクト一つ（例
  `{"governance.exception.approved_on":"2026-03-15", ...}`）。表が宣言した導出だけを
  評価し、導出の無い入力は `-values` で与えるか未決のまま残す。
- 同じ入力を `-record` の導出と `-values` の両方で与えると拒否される。**入力の出所は
  一つ**（#8018のOwner判断C）。
- 記録の値と規則の評価の対応は、実装と試験（`internal/workspace/derive_test.go`・
  `cmd/tei/cli_decide_record_test.go`）が固定する次のとおり:

  | 記録の状態 | 読み取り | presence規則 | 導出される入力 |
  | --- | --- | --- | --- |
  | 値がある | present | satisfied | `true` |
  | **空文字** | **null** | **not-satisfied** | **`false`** |
  | **キー欠落** | **not-fetched（未取得）** | 判定できない | **undecided（理由付き）** |

  「記録は読めたが値が無い（null）」と「読んでいない（未取得）」は別であり、
  未取得を `false` に丸めない。
- 答えは判断であり実行許可ではない（`authorityLimits`、§13.6）。呼出し側から渡された
  記録の真正性・最新性・完全性は保証しません。

### 13.11 評価時点を運ぶ属性（#8221・Owner判断D）

期間の内外のように「いま」を要する事実は、**評価時点を運ぶ属性**を Data に
宣言し（値は保存しない）、記録の属性として渡します。実DBの行では、Contract Queryが入力の値を
同じ属性で返します（persistence の列は、その値を「読んだ」と扱うための宣言です）。新しいフラグ・
新しい状態・暗黙の時計は作りません。

- `examples/regulation-governance` では `governance.exception.evaluated_on`
  （`std.date`）が運び手です。`tei decide -record` の記録がこの属性の値を運び、
  2本の規則（`valid_from` は `evaluated_on` より後に始まらない／`evaluated_on` は
  `valid_to` を超えない。当日含む）が `derives exception_in_period` として宣言されています。
- **単一供給源**: 評価時点は記録の属性として一度だけ渡す。別の供給源（既定日・時計・
  環境）から補わない。
- **渡さなければ undecided**: 記録が `evaluated_on` を持たなければ両規則は未取得で
  `undecided` を返す（falseに丸めない）。**null（空文字）も undecided** であり、
  `not after` の存在確認（`if present`）とは逆の選択であることに注意:
  この規則は「評価時点が無い」ことを「期間の外」とは読まない。
- **CLI表記の差分**（#8221で調整済み）: 新しい `-as-of` フラグは作らず、
  記録の属性として渡す。`view` 経路の `-input as_of=...`（Contract Query の入力名）とは
  供給境界が違い、`decide` は realization を読まないため、属性IDで直接運ぶ。
