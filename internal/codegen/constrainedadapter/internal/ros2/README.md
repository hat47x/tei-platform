# ROS 2 連携（rclc）

TEIの規則をROS 2のノードから使うための参照実装です。ROS 2のQoSやexecutorの意味は規則の外にあり、ノードの側です。

## 三つの責務の分け方

| 持ち主 | 担うもの |
| --- | --- |
| ノード | メッセージ型、QoS、トピック名、違反の意味 |
| TEI | 規則と、その規則が答える三値と理由 |
| このアダプタ | メッセージの値と規則をつなぐ部分 |

判断そのものはROS 2を知らずに済むので、`internal/ros2/ros2_rule_adapter.c` にあります。ROS 2を触るのは `internal/ros2/ros2_rule_node.c` だけで、この二つを分けたのが要点です。ROS 2が入っていない環境でも、規則が怎样に答えるかを試験できます。

## メッセージの一回の読み取り attempt

**一つのメッセージは一つの読み取りです。** ノードは受け取ったメッセージごとにattempt番号を増やし、そのメッセージのすべての属性に同じ番号を渡します。

規則が二つの属性を比べる場合、両方が同じ読み取りから来たことが要ります。ノードが属性ごとにattemptを与えると、比べる規則はすべてのメッセージで「混在」と判断して何も答えません。

この性質はROS 2経路に固有です。一般の表には「attempt不明」と「attemptが混在」という二つの場合がありますが、購読はどちらも起こせません — 一つのメッセージが一つの読み取りなので、attemptは常に知られ、常に同じです。試験はこの二つを理由ごと外しており、外した理由はコードと設計文書に書いてあります。

## 使い方

```c
#include "ros2_rule_adapter.h"

/* ノードのextract関数: メッセージの値を取り出す。 */
static bool extract(void *context, tei_ros2_field * fields, size_t capacity, size_t * count)
{
    const my_message *message = context;
    fields[0].attribute = TEI_ATTR_SALES_ORDER_LINE_QUANTITY;
    fields[0].text = message->quantity_text;
    fields[0].length = message->quantity_length;
    fields[0].absent_state = TEI_PRESENT;
    *count = 1u;
    return true;
}

/* ノードの決定関数: 答えを受けて何をするか。 */
static void decide(void *context, const tei_adapter_outcome * outcome)
{
    if (outcome->status == TEI_OK && outcome->result == TEI_NOT_SATISFIED) {
        /* 規則は「範囲外」と言った。 */
    }
}

tei_ros2_rule rule = {
    .check = tei_rules_sales_order_line_quantity_within_limit_check,
    .extract = extract,
    .decide = decide,
};
```

そしてノードで購読を一つ追加します。

```c
tei_ros2_subscribe(&node, &rcl_node, &executor, &type_support, "quantity",
                    &qos, &message, &rule);
```

## 複数の規則を運ぶノード

一つのノードが複数の規則を運ぶこともできます。**readerの形が同じ規則**（汎用の `tei_check_fn` を取る十進の検査）は、規則ごとに `tei_ros2_rule` を作って `tei_ros2_subscribe` をもう一度呼びます。**readerの形が違う規則**（not-after のような日付の検査は `tei_date_read_fn` を取る）は、date wrapper（`ros2_date_adapter`）を介して検査を直接呼ぶ購読コールバックを書きます。readerの形が違う規則は、購読のコールバックがそれぞれの翻訳を担うのが実のノードの形です。

## 浮動小数点について

ROS 2のメッセージは多くの場合 `float64` を運びます。二進浮動小数点から十進への変換は丸めの判断を含むため、このアダプタは**テキストをそのまま渡す**形にしてあります。`float64` を使う場合は、変換と丸めの判断はノード側の責任で、必要な桁数と丸め方を明示してから渡します。生成された規則は表現できない値を `TEI_DECIMAL_INEXACT` で拒否するので、規則の背後で丸めが起きることはありません。

## 検証したこと

- ノードがrclcの形でコールバックを登録し、コンテキストが規則まで届くこと。
- 一つのメッセージの二つの属性が同じattemptを持つこと、二つのメッセージのattemptが違うこと。
- 共通の手書き表（`internal/codegen/withinexpectations`）の9ケースについて、ノードの答えがGo経路・素のC経路と同じであること。表のうちattempt不明とattempt混在の2件は、購読では起こせないので理由ごと外しています。
- **出荷Workspaceの規則の判定**: shop-catalog の non-negative（#7915）、stock-ledger の on-hand（#7932）、二つの日付規則を一つのノードで運ぶ形（#7989）、**混在束縛（十進と日付のreader）の両購読**（#8180）。
- **date wrapper**: not-after の検査が `tei_date_read_fn` を取ることへの適応（#7961）。メッセージの日付テキストを厳密なYYYY-MM-DDとして読む。

## 検証していないこと

- **実ROS 2のインストールに対するコンパイル。** この環境にはROS 2が無いため、`internal/ros2/stub/` にrclcの宣言を写した物を使ってコンパイルしています。宣言は上流のヘッダ（ros2/rclc, branch rolling）から写したもので、記憶からは書いていません。とはいえ、実ROS 2へのビルドは未確認です。
- **DDS上での通信。** スタブは中継装置ではなく、登録されたコールバックを試験が直接呼ぶだけです。
