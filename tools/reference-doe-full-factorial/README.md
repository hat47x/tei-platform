# reference-doe-full-factorial（#4660 TA-04 の演算）

facet カタログの DOE 族（DSF-14、`tools/reference-facet-structure-check`）に対応する**参照実装**です。宣言した因子・水準・反復から全因子実験計画を生成し、ランダム化の種と実行順序を記録します。

```powershell
go test ./tools/reference-doe-full-factorial/ -count=1
```

## 設計の要点

1. **組合せ列挙と実験設計を区別する（TA-04 の教訓）。** designStructure は宣言された facet であり、列挙からの推論ではない。
2. **ランダム化の種を宣言し、実行順序を記録する。** 同じ種なら同じ順序、種が違えば違う順序——実行順序は再現可能で、比較は宣言の変化を意味する。
3. **条件は因子の宣言水準の全組合せ**、実行は条件×反復。

## 手計算の独立 Expected

- 2因子×2水準×2反復: conditions=4、totalRuns=8
- 各条件が反復ごとに 1 回ずつ現れる（`TestEveryConditionAppearsOncePerReplicate`）
- seed 42 → 同じ順序、seed 999 → 違う順序（`TestRandomizedRunOrderIsDeterministicPerSeed`）
- 決定性: 同じ入力は同じバイト列を返す

## していないこと

- 実 DOE Provider・ランダム化法の実装
- ブロック設計・交絡・分割実験
- facet カタログの facet descriptor からの実験計画の自動生成
