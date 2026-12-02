# ETLの最初の一巡

この例は、入力TSVを宣言から読んで期待TSVと同じ結果にする、最小の一巡である。

## 1. 中身

```text
examples/etl-first-slice/
├── input/orders.tsv      入力（受注の明細）
├── workspace/            TEIの宣言だけを置いた作業領域
│   ├── tei.workspace.yaml
│   └── semantic/etl/order-row.tei
└── expected/order-summary.tsv  手で決めた期待（実装から独立）
```

## 2. 状態

**未実装：** この例を一続きで実行する手順と試験はまだ無い。入力と期待の fixture だけが
先に置かれている（§8.3 の例の表と同じく、期待は実装から独立に手で決める）。

## 3. 関連する文書

- [実行できる例の入口](../README.md)
- [TEIを動かす](../../docs/getting-started.md)
