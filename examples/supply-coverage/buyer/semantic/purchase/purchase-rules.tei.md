# 発注数量は正である

発注（`purchase.purchase_request.request`）の数量について、**発注数量は正である**。0個や負数の発注は発注として受理されない——不足がゼロなら発注する行為そのものがない。この規則の宣言は `semantic/purchase/coverage.tei` にある（`validation purchase.purchase_request.quantity_positive positive`）。

## 例

<!-- tei: example of purchase.purchase_request -->
| quantity | purchase.purchase_request.quantity_positive |
| --- | --- |
| 2 | satisfied |
| 1 | satisfied |
| 0 | not-satisfied |
| -3 | not-satisfied |
|  | undecided |

最後の例の行は、数量が空（値なし）のとき回答が**undecided**になることを述べる。`tei validate` はこの行を最後の答えの代わりとして受理する。

### 隣接事項

- 不足の算術（需要−在庫−入荷、引用で減ずる残り）は出荷Operatorにはなく、消費側の業務計算である。入力の既知性（値・NULL・未取得）はTEIの型付き読取が保証し、未取得の入力で不足を0と計算しない規律は `tools/reference-remote-supply` の `Shortage`・`OrderRemainder` が独立Expectedで固定する。
- 遠隔の供給回答の観測と発注の確定（受付と確定の区別）も同ファイルの試験で固定する。
