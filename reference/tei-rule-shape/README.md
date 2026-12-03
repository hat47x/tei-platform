# 正値判定規則の形（TEI定義）

正値判定（positive）の規則定義が満たすべき形を、TEIの規則として記述した参照Workspaceです（[#2831](https://github.com/hat47x/tei-platform/issues/2831) M1、[#4583](https://github.com/hat47x/tei-platform/issues/4583)）。

- 定義：[`definition/semantic/tei/positive-rule-shape.tei.md`](definition/semantic/tei/positive-rule-shape.tei.md)。規則IDがあること、対象項目があること、Relationを指定しないことの三規則を書いています。
- 実装の選択：[`definition/tei.workspace.yaml`](definition/tei.workspace.yaml)。出荷済みの存在判定 `tei.presence.is-present`／`tei.presence.is-absent` を選びます。新しい実装は足していません。
- 判定と照合：[`internal/semantic/validationgen/positive_shape_m1_test.go`](../../internal/semantic/validationgen/positive_shape_m1_test.go)。既存のLoaderと評価器で規則候補を判定し、独立に書いた期待値と、goemitの現行判定との一致を確かめます。値を読めなかった項目は「値がない」とせず、判定を保留します。

**現状はM1のみです。** goemitは引き続き `internal/codegen/goemit/emit.go` の手書き分岐で形を判定しています。その分岐をこの定義からの生成へ置き換えるのはM2、次世代のTEIがそれを実際に使うことを示すのはM3です。

`semantic.Validation` は各項目をGoの文字列で持つため、「項目なし」と「空文字」を区別できません。判定器は空文字を「値がない」と読み、空白は値として扱います。この区別をSource上で保つには、読み取り側の変更が別に必要です。
