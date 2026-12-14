# パフォーマンス計測記録へのTEI適用probe（第3ジャンル実証）

VS Bear Simulator の性能計測ランナー（`tools/dev/perf_baseline.gd`）が出力する計測レポートを、ゲーム領域と同じ三つ組（TEI宣言・規則・独立期待値）で読めるかを確かめるread-onlyの試作です（GAME-18）。
研究上の整理は[ゲームデザイン研究とTEIの対応整理](../../../plan/research/GAME_DESIGN_RESEARCH_CORRESPONDENCE_2026-12.md)にあります。

## このprobeがすること

- 計測レポート（統計集計と予算比較）をTEI宣言で読む。ゲーム（tick と actor）でも執筆（断片と決定）でもない第3の記録形です。
- 計測値の非負（`tei.number.non-negative`）と、p95 が宣言された予算を超えないこと（`tei.number.at-most`）を規則で判定する。
- 予算の宣言が、ランナー自身が報告する `budgets_ms` と一致することを照合する（`BUDGET_MISMATCH`）。
- p95 が予算を超えたプロバイダーを `Finding` として報告する（`P95_EXCEEDS_BUDGET`）。

**fixtureの性格を限定します。** `perfprobe/testdata/perf_baseline_reference.json` は、**実計測の1回の観測**です（2026-12-08、Godot 4.7.2 headless、host class `reference`、i7-8750H／統合GPU）。**計測は本質的に実行ごとに変わるため、このfixtureは再現可能な基準ではなく、そのとき正しかった1回の観測です。** SHA-256（`41522813d0…`）は記録の改変を検出するためのもので、再現性の主張ではありません。

**実測の結果：** 3プロバイダー（`baseline`・`fly_inspired`・`local_typed_hybrid`）の physics tick p95 がすべて4ms予算を超え、ランナーは `hard_failures` を報告しました。宣言した規則が実測値3件すべてに `not-satisfied` を返すのは**規則が問うた問いへの正しい答え**です（このGPUでは基準表の予算が達成不能であり、計測の誤りではない）。規則が予算内の値（4ms）に `satisfied` を返すことは、テストが書いた別の値で確認しています。

## このprobeがしないこと

- 性能の改善・チューニングを行わない。計測値を直す根拠にしない。
- 予算の値を決めない（`docs/PERFORMANCE_BASELINE.md` §3 が定めた値を写すだけ）。
- 製品の意味DSLを変更しない。

## 構成

| パス | 内容 |
| --- | --- |
| `workspace/` | `Measurement`・`Budget` の宣言、`ProviderId`（3値）・`MetricKind`（2値）・`HostClass`（2値）の列挙、p95 非負の規則、p95 at-most 予算の規則2件＋例の表 |
| `perfprobe/perf.go` | レポートの読み取り、予算照合、p95 予算超過の報告 |
| `perfprobe/testdata/perf_baseline_reference.json` | 実計測の1回の観測（SHA-256固定） |

## 実行

```bash
go test ./research/tei-game-domain-probe-2026-12/perf/...
go run ./cmd/tei validate -workspace research/tei-game-domain-probe-2026-12/perf/workspace -json
```

## この実証が示すこと

三つ組は、**統計集計と予算比較**という性能工学の記録形にも適用できます。カタログの7パターンのうち、区間（at-most）・非負（non-negative）・列挙照合（本番コード定数）が第3ジャンルでも成立しました。

**限界：** 予算は計測種別ごとに異なります（physics tick 4ms・encounter finish 33ms）。1つの規則に1つのlimitしか書けないため、種別ごとに規則を分けました。**種別を見て予算を選ぶ操作はDSLで書けません**（[#2510](https://github.com/hat47x/tei-platform/issues/2510)への既知の不足）。

## 未実施

実ゲームプレイ中の計測（`perf_frametime.gd` はFPS表示を要するためheadlessでは取れない）、予算の妥当性判断、3エンジンでの計測同値、perfランナーの上流コミット（現在は未コミットの観測ツールと別物）です。