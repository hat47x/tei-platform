# 制約環境アダプタ（C）

生成したCの規則を、ホストがすでに持っているメッセージへつなぐ参照実装です。ROS 2のサブスクリプション、PLCの周期、Arduinoの`loop()`など、値を自前の形で受け取るホストが、`tei_read_fn`の番号体系を知らずに規則を呼べるようにします。

## 何をするか

- ホストは`tei_adapter_field`を数個並べたレコードを渡す。属性番号・十進文字列・状態（present / null / not-fetched）・read attemptを書く。
- アダプタが各値を`tei_decimal_from_text`で厳密に変換し、規則のコールバック要求に答える。メモリは呼出し側のレコードと`tei_adapter_outcome`だけで、ヒープ・stdio・時計を使わない。
- 結果は`tei_result`（三値）、`tei_reason`（未決定の理由）、`tei_status`（逆転範囲・Read Attempt混在・変換失敗など）と、**読ばれた属性番号の順序**を返す。

## 試験を回すときの注意

このパッケージの試験は、対象のツールチェイン——`arduino-cli`（AVR・ESP32コア）、`arm-none-eabi-gcc`、Cortex-M0+ のエミュレータ（Python + unicorn）——を実際に呼びます。**パッケージ全体の実行時間がGoの既定タイムアウト（10分）を超える**ため、ローカルでは明示的に延ばしてください。

```bash
go test -timeout 20m ./internal/codegen/constrainedadapter
```

CI は `-timeout 60m` で走ります。ツールチェインが無い環境では、それぞれの試験が `t.Skip` または早期 return で飛びます。
## 設計上の決めごと

| 決めごと | 理由 |
| --- | --- |
| 変換は判定の前に全フィールド行う | 値で短絡する規則でも、表現できない上限値を握りつぶさない。遅延変換だと、規則が読まないフィールドの誤りが見えなくなる |
| ホストが渡さなかった属性は`TEI_NOT_FETCHED` | 「読んでいない」と「空だった」は規則にとって別の答えである。アダプタが推測で埋めない |
| Read Attemptは`uint32_t`の不透明値 | 規則は等値関係だけを使う。番号の割り当てはホストの責任 |
| 値と状態が矛盾する入力は`TEI_INVALID_READING` | 例：`text`があるのに状態が`null`。規則の答えではなく評価の失敗として返す |

## 実装

- `internal/stdpart/adapter.h` / `internal/stdpart/adapter.c` — アダプタ本体。生成物の`tei_rules.h`を読む。
  Cのソースをパッケージ直下に置かないのは、Goのパッケージディレクトリに`.c`があるとcgo扱いになり、`go vet`と脆弱性検査がcgo無効のまま読めなくなるため。`go:embed`で取り込む。
- `adapter_test.go` — 生成したCとこのアダプタを同じプログラムにコンパイルし、Go経路とC経路が使っている**同じ手書き11ケース**をアダプタ経由で実行して、結果・理由・状態・読取り列を照合する。
- `cortex_m_test.go` — 生成C・アダプタ・ドライバを **Cortex-M0+ 向けにクロスコンパイル**し、リンクしたイメージを **Unicorn でエミュレートしたARMコア上で実行**して、手書きの24ケースと照合する。対象命令列が期待どおりに判定することを確かめるが、実時間・消費電力・割込みは測らない。
- `testdata/adapter_harness.c` — ホストが書く部分の例。ケース名・規則・フィールドを1行で受け取り、結果を1行で返す。
- `testdata/cortex_m_driver.c` — エミュレータ用ドライバ。**入力表だけを持ち、期待値を持たない**（期待はGoの試験側に手書きする）。
- `testdata/run_on_cortex_m.py` — リンクとエミュレーションの補助。Unicornが無ければ77を返し、試験はskipする。

## ホスト別の接続例

ROS 2・Arduinoそのものとの結合は、出荷Workspaceの規則を通す実証まで済んでいる（この節の例は接続の形を示す参考であり、実行する試験は `ros2_test.go`・`ros2_shop_test.go`・`ros2_stock_test.go`・`cortex_m_*_test.go`・`arduino_test.go` が担う）。

```c
/* ROS 2: サブスクリプションのコールバックの中（rclc は未結合）。 */
static void on_message(const void *message)
{
    tei_adapter_field fields[2];
    tei_adapter_outcome outcome;
    tei_adapter_record record = {fields, 2};

    fields[0] = (tei_adapter_field){TEI_ATTR_SALES_ORDER_LINE_QUANTITY,
                                    message->quantity_text, message->quantity_length,
                                    TEI_PRESENT, message->sequence, true};
    fields[1] = (tei_adapter_field){TEI_ATTR_SALES_ORDER_LINE_MAX_QUANTITY,
                                    message->max_text, message->max_length,
                                    TEI_PRESENT, message->sequence, true};
    if (tei_adapter_evaluate(tei_rules_sales_order_line_quantity_within_limit_check,
                             &record, &outcome) == TEI_OK &&
        outcome.result == TEI_NOT_SATISFIED) {
        /* 規則は「範囲外」と言った。何をするかはノードの責務。 */
    }
}
```

```c
/* Arduino: loop() の中で、String を使わず固定長バッファから読む。 */
static char quantity[16];

void loop(void)
{
    tei_decimal value;
    const size_t length = read_quantity_into(quantity, sizeof quantity);
    if (tei_decimal_from_text(quantity, length, &value) == TEI_OK &&
        tei_adapter_evaluate_decision(
            tei_rules_sales_order_line_quantity_positive_decision, value) == TEI_NOT_SATISFIED) {
        /* 規則は「正でない」と言った。 */
    }
}
```

どちらの例も、**規則の判定はメッセージの解釈から分ける**。トピックのQoS・executor・再送、スケッチの周期やI/Oはホストの責務であり、規則の意味には入らない。

### 関係規則の接続例: ホストがreaderを書く

関係全体を読む規則（relation-unique・no-overlap）は、`tei_adapter_field` のレコードでは足りない。ホストは**関係の行を列挙するreader**を書き、規則の検査に渡す。鍵を受け取る規則のreaderは次の形である（`cemit/internal/stdpart/unique.h`）。

```c
/* ROS 2: 受け取った行のリストから鍵を列挙する reader。
   呼び出し側は、規則が読むたびにこの関数を呼ぶ。行の所有はホストにある。 */
typedef struct {
    const char *const *keys;  /*各行の鍵の文字列。NULLは鍵が空であることを示す*/
    const size_t *lengths;
    size_t count;             /*読み取れた行の数*/
    size_t cursor;            /*次に返す行。0から始める*/
    bool complete;            /*全部の行を読み取れたか。途中で止まったらfalse*/
} line_keys;

static tei_unique_read_state read_line_keys(void *context, uint32_t relation,
                                            uint32_t attribute,
                                            tei_unique_key *out, bool *coverage)
{
    line_keys *rows = context;
    if (rows->cursor >= rows->count) {
        *coverage = rows->complete;
        return TEI_UNIQUE_DONE_KEYS;
    }
    if (rows->keys[rows->cursor] == NULL) {
        out->state = TEI_NULL;
        out->text = NULL;
        out->length = 0;
    } else {
        out->state = TEI_PRESENT;
        out->text = rows->keys[rows->cursor];
        out->length = rows->lengths[rows->cursor];
    }
    ++rows->cursor;
    *coverage = rows->complete;
    return TEI_UNIQUE_MORE_KEYS;
}

static void on_lines(const char *const *keys, const size_t *lengths,
                     size_t count, bool complete)
{
    line_keys rows = {keys, lengths, count, 0, complete};
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;

    if (tei_check_relation_unique(read_line_keys, &rows,
                                  TEI_ATTR_SALES_ORDER_LINES,
                                  TEI_ATTR_SALES_ORDER_LINE_LINE_NUMBER,
                                  &result, &reason, &about) == TEI_OK &&
        result == TEI_NOT_SATISFIED) {
        /* 規則は「鍵の重複がある」と言った。 */
    }
}
```

readerを書くときの決めごとは三つ。**鍵の文字列は規則の判定の間生きていなければならない**（readerは鍵のコピーを作らない。判定が終わるまでバッファを解放しない）。**途中で読み取りを止めたら `coverage` にfalseを返す**（「全部読んだ」と偽ると、未読の行の重複を見逃す）。**鍵が空の行は `TEI_NULL` で返す**（値がない行と、読んでいない行は規則にとって別の答えであり、`TEI_NOT_FETCHED` は読み飛ばした行にのみ使う）。

期間を読む規則（no-overlap）のreaderも同じ形で、`tei_overlap_row` に行の始まり・終わり・グループを入れて返す（`cemit/internal/stdpart/overlap.h`）。

## 生成から対象までの経路

スケッチやノードに載せるCは、Workspaceの著者が書いた規則から次の経路で出ます。

```
Workspace ──(tei target -target c)──> 公開世代（.h/.c + 入力記録 + codegen-manifest）
             または reference-rule-c-generator -workspace ... -out ... -artifact-out ...
```

- `tei target -target c` はGo経路と同じ公開手続き（入力記録・codegen-manifest・前回からの差分）でC束縛を公開する。`-target c` は `-build` を実装しない。対象のツールチェインでのコンパイルは呼び出し側の手続きである（#7710）。
- Workspaceのmanifestに `limits:` 節（`uniqueMaxKeys:`・`overlapMaxRows:`）を書くと、関係規則の記憶域上限が生成物に反映される（#7660）。制約対象のRAMに合わせた上限は、生成器の呼び出し側ではなくWorkspaceの著者が知っていることが多い。
- 出荷例がこの経路を通ることを確かめている：stock-ledger（non-negative×2・not-after）と shop-catalog（non-negative×2・std.integer）は `tei target -target c` で生成・公開でき、生成したCはgccとArduino AVRコアでコンパイルでき、Cortex-M0+のエミュレータで共有期待値表どおりに動く（#7731・#7775・#7832・#7852・#7874）。

## 制約

- 生成器（`cemit`）は規則七種別すべて（positive・within・not-after・required-if・relation-unique・no-overlap・non-negative）をCに落とす。ただし**このアダプタが接続するのは値を受け取る規則**（positive・within・not-after・required-if・non-negative）である。関係全体を読む規則（relation-unique・no-overlap）は、ホストが関係の行を列挙するreaderを自分で書く形になる。行ごとに鍵や期間を渡すコールバックの形は `cemit/internal/stdpart/unique.h` と `overlap.h` が定める。
- **実機・実ROS 2では動かしていない。** WSLのgccでネイティブに実行し、Cortex-M0+エミュレータで対象命令列を実行した（六経路＋出荷例二件）、実Arduino AVRコアでコンパイルした（出荷例の混在束縛を含む）。実機へ書き込んではいない。
- `float64`で運ばれる値をこのアダプタへ直接渡さない。二進浮動小数から十進への変換は丸めの判断を含むため、丸めた事実はアダプタの外で記録する責任がある。
