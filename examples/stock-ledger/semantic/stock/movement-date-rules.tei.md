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

## `if present` を付けない理由

`if present` を付けると、比較する日付に値がない行を**無条件に成立**として扱う
（`internal/semantic/validationeval/not_after_test.go` の `meaning` が
`end == none && ifPresent` を `ResultSatisfied` と決めている）。棚卸に紐づかない
入出庫は、実際には「基準日の前か後か」を決められない。ここでは**判定しない**
（undecided）と答えるほうが正直なので、`if present` は付けない。

参考として、`if present` を付ける書き方は次の形である（この文書では定義しない）。

```text
rule stock.movement.moved_on_not_after_counted_on:
  stock.movement.moved_on is not after stock.movement.counted_on if present
```
