# reference-job-workflow の bounded parallel の実測（2026-12-18）

## 何を測ったか

`tools/reference-job-workflow` の `limits.maxParallel` による依存レベル内 bounded parallel が、同じ4つの独立 step を直列に実行した場合と比べて**このホストで壁時計時間を短くするか**を、同じ入力で測った。正しさ（同時実行・完了時刻・journal・再開）は試験で別に固定している。ここは時間だけの記録であり、制御されたベンチマークではない。

## 環境

- Windows、`go1.27.0 windows/amd64`
- Intel Core i7-8750H 2.20GHz、論理12プロセッサ
- 同一ホストで他の開発作業・CI 待ちが並行していた（負荷あり）
- 実行入口: `go run ./tools/reference-job-workflow/cmd/jobflow run -spec <spec> -journal <jsonl> -run-dir-root <dir>`
- step の実体: 事前に `go build` した小さなヘルパー（`-ms 500` で 500ms sleep して 0 で終了）。4 step は互いに独立。
- 比較する2定義は `limits.maxParallel` だけが違う（`1` と `4`）。

## 生の測定値（秒、終了コードはすべて 0）

| 試行 | 直列（maxParallel=1） | 並列（maxParallel=4） |
| --- | --- | --- |
| 1（ビルド込み、比較から除外） | 38.22 | 1.41 |
| 2 | 3.55 | 1.66 |
| 3 | 3.51 | 2.07 |
| 4 | 4.35 | 2.58 |
| 5 | 11.95 | 1.68 |
| 6 | 12.76 | 2.08 |
| 7 | 16.49 | 3.06 |
| 8 | 5.64 | 1.39 |

ビルド込みの試行1を除く試行2〜8の範囲:

- 直列: 3.51〜16.49 秒（中央値 5.64 秒）
- 並列: 1.39〜3.06 秒（中央値 2.07 秒）

負荷が低かった試行2・3では 3.51〜3.55 秒 対 1.41〜2.07 秒（約2倍）。負荷が高い試行では直列だけが大きく伸び、差が広がった（最大 16.49 秒 対 3.06 秒）。4 step × 500ms の理論下限は 2.0 秒（直列）と 0.5 秒（並列）であり、どちらもプロセス起動・親の待ち合わせを含むため上回る。

## 判定

- この測定では、同じ4 step の壁時計時間は bounded parallel のほうが短かった。負荷の高い時間帯でも並列側の伸びは直列側より小さかった。
- **主張しないこと**: 制御されたベンチマーク、統計的有意性、他ホスト・分散 worker・実DB/EKI を含む性能、製品の性能保証。直列側のばらつきは同一ホストの負荷に由来し、この記録だけでは原因を分離できない。
- 性能を CI の合否条件にはしていない。タイミングに依存する回帰は、プロセス間の barrier と各自の終了マーカーで同時実行と完了時刻を判定する形にしてある（`parallel_test.go`）。

## 再現の手順

1. 500ms sleep するヘルパーを `go build` する。
2. 同じ4つの独立 `command` step を持ち、`limits.maxParallel` だけが `1` と `4` で違う2つの定義を書く（step は `program` にヘルパー、`args` に `-ms 500`、`dependsOn` なし）。
3. 各定義を別の journal・run-dir-root で実行し、外側で壁時計時間を測る。直列は試行ごとに新しい journal を使い、完了 run の再開拒否に当たらないようにする。
4. 試行1はビルドを含むため除外する。

## fanout の item 並列の追記（2026-12-19）

同じホスト・同じ考え方で、`fanout` の `itemsParallel` を測った。`go run` のコンパイル時間を除くため CLI を事前に `go build` し、8 個の item を各 250ms sleep する program で処理する。`itemsParallel=1`（直列）と `itemsParallel=4` を比べる。

- 環境: Windows、`go1.27.0 windows/amd64`、Intel Core i7-8750H、論理12プロセッサ。同一ホストで他の開発作業が並行。
- 方法: 事前ビルドした `jobflow.exe` で、8 item の `fanout` step を別 journal・run-dir-root で5回ずつ実行し、外側で壁時計時間を測った。
- 生の測定値（秒、終了コードはすべて0）: 直列 2.71 / 2.82 / 2.84 / 2.67 / 2.86（中央値 2.78）、4並列 1.02 / 0.94 / 1.04 / 0.96 / 1.01（中央値 0.99）。
- 判定: この測定では直列の約2.8倍短い。ただし理論下限は直列2.0秒・4並列0.5秒で、実測との差は主に item ごとのプロセス起動と待ち合わせである。
- 非主張: 制御されたベンチマーク、他ホスト、分散worker、itemの外部I/O・DB/EKIを含む性能、製品性能。fanout の item 並列は一プロセス内 chunk であり、CI の合否条件にしていない。
## 関連

- bounded parallel の意味と安全性: [#9133](https://github.com/hat47x/tei-platform/pull/9133)（main 統合済み）
- 非業務ワークロードの参照例: [#9154](https://github.com/hat47x/tei-platform/pull/9154)
- 入口とスケジューラの所有者判断: [#8826](https://github.com/hat47x/tei-platform/issues/8826)

この記録は test-only 参照実装の局所測定であり、製品の性能・配備・分散実行の証拠ではない。
