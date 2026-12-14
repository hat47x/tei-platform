# facet-structure fixture（#4352・#2495・#2544）

`cases.json`は構造族のdescriptor、`expected.json`は**手書きの独立Expected**です。参照ツールの出力をExpectedへ写していません。

- 根拠：#4350のDSF-01〜10表、#2495（Facet）、#2544（演算束縛・矛盾判定）。
- すべて合成descriptorです。実在のSchemaや業務データを含みません。
- `corpusRef`は#2501のPressure Caseを指すための欄ですが、**現在は未設定**です。値を入れる場合は#2501の実際のCase IDだけを使い、同じIDを2ケースへ割り当てないこと（ツールが拒否します）。Pressure Corpusの第二正本は作りません。
- MCT-01〜09は負例です。Core型の要求は`rejected`として返し、採用判断はADRへ戻します。
- DSF-11〜15とMCT-05〜09は、分野横断計画（#4660）の計画構造実証（TA-02、[`tools/reference-planning-cpm`](../../../tools/reference-planning-cpm/README.md)）、統計の観測、Solver（TA-03）と実験計画（TA-04）、物理系（TA-06）をカタログへ還元したものです。`planning`族は**期間の時間単位**と**依存DAGのarity**をchecker自身が要求し（欠けていれば`unit-facet-absent`／`arity-facet-absent`）、`statistics`族は**欠測とnullの区別**を要求します（`presence-facet-absent`）。`solver`族は**実行結果の状態語彙**（feasible/optimal/infeasible/unknown）を要求し（欠ければ`solver-status-facet-absent`）、`doe`族は**実験設計と組合せ列挙の区別**を要求します（欠ければ`design-structure-facet-absent`）、`physics`族は**物理量の単位**を要求します（欠ければ`unit-facet-absent`）。WBS親子と先行関係が別のRelationであることはDSF-11のevidenceとして記録済みで、暦と資源の割当は現行Sourceに場所が無い意味として`unsupported`へ名指されています。DSF-15はモデル時間と実時間を別の時間軸として宣言し、進化法則とソルバー統合器は`unsupported`へ名指されています。

判定語彙・採用先・gapコードは [`tools/reference-facet-structure-check/README.md`](../../../tools/reference-facet-structure-check/README.md) を参照してください。
