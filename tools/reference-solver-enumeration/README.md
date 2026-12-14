# reference-solver-enumeration（#4660 TA-03 の演算）

facet カタログの Solver 族（DSF-13、`tools/reference-facet-structure-check`）に対応する**参照実装**です。整数変数の宣言ドメインを穷举列挙して、制約を満たす割当の中から目的関数を最小化します。

```powershell
go test ./tools/reference-solver-enumeration/ -count=1
```

## 状態語彙（facet カタログの solver-status 要求と同じ閉集合）

| 状態 | 意味 |
| --- | --- |
| `optimal` | 制約を満たす割当があり、目的関数の最小値を確定した |
| `infeasible` | 制約を満たす割当が**存在しない**（実行成功の 0 とは別物） |
| `feasible` | 制約を満たす割当はあるが、最適性は証明していない |
| `unknown` | 判定できなかった |

## 設計の要点

1. **solver ライブラリ不使用。** 変数の宣言ドメインの全組合せを列挙し、制約を満たす割当の中から目的関数を最小化する。
2. **実行成功を最適性と同一視しない（TA-03 の教訓）。** `optimal` と `feasible` は別の状態。
3. **矛盾する制約は `infeasible` で返す。** feasibleCount=0 ではなく status=infeasible——実行成功の 0 と数学的な不可能の 0 を区別する（`TestContradictoryConstraintsAreInfeasibleNotZero`）。
4. **制約と目的関数は Go の関数として宣言する。** facet カタログは制約の「意味」を運び、この参照はその「評価」を宣言側と同じ規約で実行する。JSON は変数の宣言だけを運ぶ。

## 手計算の独立 Expected

- TA-03a（x, y ∈ {0,1,2,3}、x+2y ≥ 4、min(x+y)）: 最適解 x=0 y=2 objective=2、totalCombos=16、feasibleCount=10
- 矛盾制約（x ≥ 2 かつ x ≤ 1）: status=infeasible、best=nil
- 単一変数（z ∈ {3,1,4,1,5}）: z=1

## していないこと

- 実 Solver Provider（外部ライブラリ・外部サービス）の接続
- 目的関数の最大化モード・混合整数計画・連続変数
- facet カタログの facet descriptor からの制約の自動生成
