# 正値判定規則の形（TEI定義）

正値判定（positive）の規則定義が満たすべき形を、TEIの規則として記述した参照Workspaceです（[#2831](https://github.com/hat47x/tei-platform/issues/2831) M1–M3、[#4583](https://github.com/hat47x/tei-platform/issues/4583)）。

- 定義：[`definition/semantic/tei/positive-rule-shape.tei.md`](definition/semantic/tei/positive-rule-shape.tei.md)。規則IDがあること、対象項目があること、Relationを指定しないことの三規則を書いています。
- 実装の選択：[`definition/tei.workspace.yaml`](definition/tei.workspace.yaml)。出荷済みの存在判定 `tei.presence.is-present`／`tei.presence.is-absent` を選びます。新しい実装は足していません。
- 判定と照合：[`internal/semantic/validationgen/positive_shape_m1_test.go`](../../internal/semantic/validationgen/positive_shape_m1_test.go)。既存のLoaderと評価器で規則候補を判定し、独立に書いた期待値と、goemitの現行判定との一致を確かめます。値を読めなかった項目は「値がない」とせず、判定を保留します。

## goemitでの利用（M2）

goemitの正値判定の形の検査は、この定義から生成したGoで行います。`internal/codegen/goemit/emit.go` に手書きの条件は残っていません。

- 生成：`internal/codegen/goemit` で `go generate` を実行すると、[`ruleshapegen`](../../internal/codegen/goemit/internal/ruleshapegen/main.go)がこの定義を既存のLoaderで読みます。選んだ実装を演算子の例の表と照合した後、goemit自身で三規則をGoへ生成し、[`internal/ruleshape`](../../internal/codegen/goemit/internal/ruleshape)へ書きます。例の表と食い違う実装を選ぶと、何も生成しません。
- 利用：[`shape.go`](../../internal/codegen/goemit/shape.go)は `semantic.Validation` の三項目をこの定義の属性に対応づけ、生成した規則をすべて実行します。拒否するときは、満たさなかった規則IDを診断に書きます。規則の一覧も生成物（`presence_rules.go`）なので、規則を足しても手書きの呼び出しは増えません。
- 照合：[`presence_shape_test.go`](../../internal/codegen/goemit/presence_shape_test.go)は、コミット済みの生成物がこの定義からの生成結果と一致すること、定義を変えると生成物が変わること、goemitが拒否する形が手書きの期待値と一致することを確かめます。

定義だけを変えて再生成しないと照合が失敗し、生成物を手で直すと照合と既存の試験が失敗します。

## 次世代のTEIでの利用（M3）

[`tools/reference-rule-shape-stage-reentry`](../../tools/reference-rule-shape-stage-reentry/README.md)は、同じHEADの作業用worktreeでこの定義を一語変えます。その上で、各StageのTEIが `tei self-build` で再生成とRule→Go生成器の構築・実行を行い、生成器の判定が手書きの期待どおりに入れ替わることを確かめます。Stage2はStage1が作った`tei`で動かします。再生成を省く対照実験では、判定が変わらず不合格になります。

`semantic.Validation` は各項目をGoの文字列で持つため、「項目なし」と「空文字」を区別できません。判定器は空文字を「値がない」と読み、空白は値として扱います。この区別をSource上で保つには、読み取り側の変更が別に必要です。
