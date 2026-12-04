# 棚卸基準日と入出庫日の規則

棚卸は、ある基準日（`counted_on`）時点の実地数量を数える。基準日より後の入出庫は
その棚卸に含めない。入出庫そのものは消さず、基準日を記録した棚卸と突き合わせる。

## 入出庫日は棚卸基準日より後にならない

```tei
namespace stock

rule stock.movement.moved_on_not_after_counted_on:
  stock.movement.moved_on is not after stock.movement.counted_on
```

<!-- tei: example of stock.movement -->
| movedOn | countedOn | stock.movement.moved_on_not_after_counted_on |
| --- | --- | --- |
| 2026-11-01 | 2026-11-30 | satisfied |
| 2026-11-30 | 2026-11-30 | satisfied |
| 2026-12-01 | 2026-11-30 | not-satisfied |
| 2026-11-10 |  | undecided |

## 棚卸基準日のない入出庫は「判定できない」

最後の例の行は、棚卸基準日（`countedOn`）が空である。棚卸に紐づかない入出庫は、
基準日の前か後かを決められないので、この規則は**判定できない**（`undecided`）と
答える。`tei validate` はこの行の期待を規則の答えと照合する。

比べる相手に値がない記録の扱いは、規則を書く人が次の二つから選ぶ。

| 書き方 | 相手（`counted_on`）に値がない記録 | 読み方 |
| --- | --- | --- |
| `A is not after B` | 判定できない（`undecided`） | 二つの日付がそろって初めて述べる |
| `A is not after B if present` | 成立（`satisfied`） | 相手に値がある記録についてだけ述べる。値がない記録は規則の対象外 |

`if present` は比べる相手（B）だけに掛かる。A（`moved_on`）に値がない記録は、
どちらの書き方でも判定できない。

ここで `if present` を付けないのは、棚卸に紐づかない入出庫を「規則の対象外」と
みなす業務上の理由がないためである。終了日が空なら「続いている」と読める期間の
ように、相手が空であることに業務上の意味がある規則では `if present` を付ける。
付けた場合は、上の空の行の期待を `satisfied` に書き換えないと `tei validate` が
`RULE_EXAMPLE_MISMATCH` を出す。
