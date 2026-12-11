# 固定fixtureと #4134 MDT コーパスの対応（MDT-01/03/05/06/07/09）

対象fixture: [`testdata/model-test-cases/fixed-candidates/order-entry-order-line.json`](order-entry-order-line.json)
blob SHA（PR #8167 統合コミット `880a550c80818947a82e40aaf87e6a8b15e1464f` 時点、以後変更しない）: `bc6111363f8ae50f0c50d6457cbb03900526d9cb`

MDT コーパスの出典: [Issue #4134 の案A全文コメント](https://github.com/hat47x/tei-platform/issues/4134#issuecomment-6768779458) 第4節「初期受入コーパス」（MDT-01〜16）。
この対応表は fixture を一切変更しない。coverage拡張（未対応のMDTを足す）は新しいfixture版としてOwner判断を経る。

## ケース単位の対応（13ケース）

| # | fixture ケースID | クラス | MDT | 対応 |
| --- | --- | --- | --- | --- |
| 1 | `order_line.normal` | normal | MDT-01 | **部分対応**（域内の成立。上界・未取得は対象外） |
| 2 | `order_line.boundary.sales-order_line-line_number_positive-1`（line_number=0） | boundary | MDT-01 | **対応**（下界0の拒否。一因子違反） |
| 3 | `order_line.boundary.sales-order_line-line_number_positive-2`（line_number=1） | boundary | MDT-01 | **対応**（最小受入境界） |
| 4 | `order_line.undecided.sales-order_line-line_number_positive-3`（NULL） | undecided | MDT-01 | **部分対応**（明示NULL→判定不能。「禁止NULL拒否」はValue DomainのOwner受理後） |
| 5 | `order_line.boundary.sales-order_line-quantity_positive-1`（quantity=0.00） | boundary | MDT-01 | **対応**（0の拒否。一因子違反） |
| 6 | `order_line.boundary.sales-order_line-quantity_positive-2`（quantity=0.01） | boundary | MDT-01 | **対応**（最小受入境界） |
| 7 | `order_line.undecided.sales-order_line-quantity_positive-3`（NULL） | undecided | MDT-01 | **部分対応**（NULL→判定不能） |
| 8 | `order_line.normal.sales-order-lines-line_number_unique-1`（3行一意・complete） | normal | MDT-03 | **部分対応**（同一order内の明細番号一意） |
| 9 | `order_line.boundary.sales-order-lines-line_number_unique-2`（空・complete） | boundary | MDT-03 | **部分対応**（空の関係は一意が成立） |
| 10 | `order_line.abnormal.sales-order-lines-line_number_unique-3`（重複・complete） | abnormal | MDT-03 | **対応**（同一親の重複明細番号を拒否。一因子違反） |
| 11 | `order_line.undecided.sales-order-lines-line_number_unique-4`（NULL×2・complete） | undecided | MDT-01 / MDT-03 | **部分対応**（キーのNULL→判定不能） |
| 12 | `order_line.undecided.sales-order-lines-line_number_unique-5`（一意・partial） | undecided | MDT-05 / MDT-06 | **部分対応**（Coverage=partial→判定不能＝全件性の保守的表現） |
| 13 | `order_line.abnormal.sales-order-lines-line_number_unique-6`（重複が既観測・partial） | abnormal | MDT-03 / MDT-05 | **部分対応**（既観測重複は部分読取でも拒否。一因子違反） |

## MDT別のサマリ

| MDT | 検証義務 | 対応状況 | 未対応の内容 |
| --- | --- | --- | --- |
| MDT-01 | 値域の上下界/NULL/未取得 | **対応**（ケース2/3/4/5/6/7/11。境界0・最小受入・NULL→判定不能） | 上界（超過。`positive` は上界を宣言しない＝`VALUE_RANGE_NOT_DECLARED`）、未取得（not-fetched）の単一記録ケース、Value DomainのOwner受理 |
| MDT-03 | 業務キーと物理PKの区別 | **対応**（関係ケース8/9/10/13の重複と一意） | テナント跨ぎの同番号、物理PKと業務キーの区別の明示。強属性は推定していない（制約は宣言から取得） |
| MDT-05 | Context全件性 | **部分対応**（ケース12。partial→判定不能） | 「Read R=[A/3,A/3] の行数一致でもunqualified」という重複読み検出の厳密判定 |
| MDT-06 | ページと対象集合 | **部分対応**（ケース12） | top1等のページング実挙動（合成行のためLIMIT経路を踏まない） |
| MDT-07 | OutputとPredicate | **未対応** | SQL出力列とpredicate評価の区別（Holds自己申告の資格化防止）は対象外（#2514 Q07の経路） |
| MDT-09 | 非出力列の実演算 | **未対応** | SQL WHERE+bind・非出力列の実演算は実DB試験（`cmd/tei` の real-db 試験群、#8140 の実DB試験）が担う。本fixtureとの接続は未実装＝Driver Scenario接続（次の一手） |

## 未対応のMDT（明示）

- **MDT-02**（数量・通貨・精度・丸め）: fixtureは単位なしの十進刻みのみ。`#1705` の意味契約とは未接続。
- **MDT-04**（多重度・関数従属性・JOIN行数）: fixtureは1関係のみ。JOIN行数と実体数の区別は対象外。
- **MDT-08**（物理NULLのlineage）: Projection placeholder とDB値NULLの区別は対象外。
- **MDT-10**（結果による情報漏えい・Egress）: Issue側で **NOT RUN** と記録済み。
- **MDT-11〜16**（業務フロー・状態履歴・2Provider整合・再試行・表現型間・Target方言差）: 未実行。

## Mutant検出との関係

- fixture側の期待反転試験（`TestFixedCandidateComparisonDetectsAChangedAnswer` 等、`internal/modelcases/fixedfixture_test.go`）は**比較器の負例**であり、#4134 の意味での Mutant kill ではない。
- 実装側Mutantの注入と検出記録は `internal/modelcases/mutant_test.go`（MUT-POS-001／MUT-UNIQ-001／MUT-UNIQ-002）。fixtureとExpectedは不変のまま、検出case/rule・期待/実測・survived・not-runをCIログへ記録する。
- Driver Scenario経路（実DB行）への接続は未実行。実行時は本表のケースIDとExpectedをそのまま使い、独立Expectedを再生成しない。
