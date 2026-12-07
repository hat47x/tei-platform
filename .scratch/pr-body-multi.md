Refs #988。BRMS設計§55.4が未実装として記した「複数の数値入力がある場合の被覆解析」を実装した。

## 変更内容

**複数の数値入力の被覆を、列ごとに証明する**（状態は「試験だけ」）。

これまで数値入力が二つ以上ある決定表は、**被覆を証明せずに** `unproved` で止めていた（「decided for one number input today」）。

- **各数値列を、それ以外の入力すべてでグルーピングして**証明する。他の数値列は**書かれた範囲ごと**にグループを分ける。二つの行が他の数値の違う範囲を書けば、同じ記録に当たらないため。
- 反例は、証明している列を**値**（`quantity = 11`）、他の数値列を**そのグループの書かれた範囲**（`unit_price = [100, +inf)`）で示す。読者はどの行と比べて穴かが分かる。
- `within` で宣言されたDomainは、**宣言された列それぞれ**に適用する（1入力1範囲のままで合成はしない）。

### 何を主張しないか

- **直積の穴は証明しない。** 表は範囲を書くだけで、どの組み合わせが答えかは行が述べない。組み合わせの穴は黙る。
- 列ごとの穴が無いことは、直積の被覆の証明ではない。

## 実走（旧/新の対比）

実Workspace（二つの数値入力・3行）を `tei validate` で読んだ。

| ビルド | 出力 |
| --- | --- |
| 旧 | `unproved` 1件のみ |
| 新 | `gap` 2件（quantity 11／unit_price 101、反例つき）＋`unproved`（文字入力の未書き値） |

新の出力：

```text
semantic/sales/decisions.tei.md:19:16	warning	DECISION_GAP	no row of this group applies to a record above 10; ... the record is member_class = "standard", quantity = 11, unit_price = [100, +inf)
semantic/sales/decisions.tei.md:18:24	warning	DECISION_GAP	no row of this group applies to a record above 100; ... the record is member_class = "standard", quantity = [10, +inf), unit_price = 101
```

## 併せて直したこと

**plan-check（`TestSchemaVersionLiteralsHaveATest`）が失敗していた**（`tei.cli.migration-apply/v0` が「試験に名指しが無い」として）。この定数は出力に使われておらず、封筒が `resultSchemaVersion` で組み立てる同じ値の**未使用の重複**だったため、定数を外した。origin/main でもこの変更後でも検査が通ることを確かめた。

## 検証（実施したもの）

- `go build ./...` PASS
- `go vet ./internal/workspace` PASS
- `gofmt -l internal/ cmd/` 空
- `go test -count=1 ./internal/workspace/...` PASS（既存の決定表試験すべて）
- `go test -count=1 -run 'TestMigrationApply' ./cmd/tei` PASS
- `go test ./tools/repository-plan-check/...` PASS
- 実CLIの実走（旧/新対比）は上記のとおり

独立Expected: `internal/workspace/decision_multi_number_test.go`（3試験）。期待値は表から手で書き、解析の出力を読み返していない。

| 確かめたこと | 期待 |
| --- | --- |
| 二つの数値入力を持つ表 | 旧の「decided for one number input today」が出ない |
| quantity列の穴 | グループ unit_price `0 ..< 100` の中で、10を超える11が`gap` |
| unit_price列の穴 | グループ quantity `0 ..< 10` の中で、100を超える101が`gap` |
| 他の数値の範囲によるグルーピング | 穴のメッセージが行の停止位置を名指す |
| 一方の列だけに宣言したDomain | その列の行より下の記録（1）が`gap` |

## 設計文書

`BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md` に第69節を追加し、§55.4の未接続行に追記した。mainが追加していたStudio表示節との番号衝突を解消し（Studio表示を§68、本変更を§69）、共有ページ節（§66）の内部小見出しが65.xのままだったのを66.xへ揃え、相互参照（第64.4.1節・第67.4節）が実在する節を指すことを確認した。

## 主張しないこと

- 実PostgreSQLの行・実Chrome・生成Goでの確認はしていない。解析とCLIの合成試験と実Workspaceの実走である。
- 応答性能は測っていない。列の数に対する計算量は、列ごとの証明で列の数倍になる。数十列の表での実測はしていない。
