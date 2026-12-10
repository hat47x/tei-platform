# reference-statistics-sample（#4660 TA-04 の演算）

facet カタログの統計族（DSF-12、`tools/reference-facet-structure-check`）に対応する**参照実装**です。宣言した観測の標本から記述統計を計算し、**欠測と null を区別**します。

```powershell
go test ./tools/reference-statistics-sample/ -count=1
```

## 設計の要点

1. **欠測（missing）と null を区別する。** 欠測は計算から除外する（ゼロとして扱わない）。null は呼出し元に解決を求める——null はゼロでも欠測でもない。facet カタログの統計族の presence 要求を演算で実行する。
2. **空のサンプルはゼロではなく拒否する。** 実行成功の 0 と数学的な不可能の 0 を区別する。
3. **手計算の独立 Expected** で検収する。

## 手計算の独立 Expected

- 5 観測（2, 4, 4, 4, 6）+ 欠測 2 件: n=5、mean=4.0、stdDev=√1.6 ≈ 1.2649、min=2、max=6、missingCount=2
- 欠測を 10 件に増やしても mean は 4.0 のまま（欠測が統計に影響しないことの固定）
- null を含むサンプル: 拒否（エラーが null を名指す）
- 全件欠測: 拒否（`no computable` を名指す）

## していないこと

- 実DB・実 Provider・実画面。合成サンプルのみ。
- 検定・信頼区間・回帰などの推測統計（記述統計のみ）
- facet カタログの facet descriptor からの分布・検定前提の自動生成
