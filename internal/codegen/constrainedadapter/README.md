# 制約環境アダプタ（C）

生成したCの規則を、ホストがすでに持っているメッセージへつなぐ参照実装です。ROS 2のサブスクリプション、PLCの周期、Arduinoの`loop()`など、値を自前の形で受け取るホストが、`tei_read_fn`の番号体系を知らずに規則を呼べるようにします。

## 何をするか

- ホストは`tei_adapter_field`を数個並べたレコードを渡す。属性番号・十進文字列・状態（present / null / not-fetched）・read attemptを書く。
- アダプタが各値を`tei_decimal_from_text`で厳密に変換し、規則のコールバック要求に答える。メモリは呼出し側のレコードと`tei_adapter_outcome`だけで、ヒープ・stdio・時計を使わない。
- 結果は`tei_result`（三値）、`tei_reason`（未決定の理由）、`tei_status`（逆転範囲・Read Attempt混在・変換失敗など）と、**読ばれた属性番号の順序**を返す。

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

ROS 2・Arduinoそのものとはまだ結合していない。接続の形だけを示す。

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

## 制約

- 生成器（`cemit`）は規則六種別すべて（positive・within・not-after・required-if・relation-unique・no-overlap）をCに落とす。ただし**このアダプタが接続するのは値を受け取る規則**（positive・within・not-after・required-if）である。関係全体を読む規則（relation-unique・no-overlap）は、ホストが関係の行を列挙するreaderを自分で書く形になる。行ごとに鍵や期間を渡すコールバックの形は `cemit/internal/stdpart/unique.h` と `overlap.h` が定める。
- **実機・実ROS 2・実Arduinoでは動かしていない。** WSLのgccでネイティブに実行し、Cortex-M0+エミュレータで対象命令列を実行しただけである（十進・日付・required-if・relation-unique・no-overlap の五経路）。実機へ書き込んではいない。
- `float64`で運ばれる値をこのアダプタへ直接渡さない。二進浮動小数から十進への変換は丸めの判断を含むため、丸めた事実はアダプタの外で記録する責任がある。
