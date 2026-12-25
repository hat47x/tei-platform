# DSL Surface 判断後の作業手順（2026-12-15）

- **位置づけ**: 提案。Owner判断が入った後の進め方の下書きであり、判断を先取りしない。
- 参照: [判断材料](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)、
  [判断後の下書き](DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md)、
  [Owner判断サマリ](DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md)。

## 0. 判断が入った直後（共通）

1. 判断材料の該当節から**「未判断」を外し**、判断日・判断者・選んだ選択肢を1行で記録する。
2. `TestAcceptanceBriefDecisionsRemainUndecided`の期待を**その判断についてだけ**更新する（他のDは未判断のまま）。
3. 下書きの**独立Expectedを先に書き**、落としてから実装する（期待は実装出力の写しにしない）。
4. 下書きの**置換対象**テストを同時に更新し、**維持**対象を変更しない。

## 1. ブランチとPRの分割（段は下書きの実行順序に従う）

| 段 | ブランチ名（案） | PR単位 | 主な変更 |
| --- | --- | --- | --- |
| 1 | `feat/d5-row-flag-scope` | D5 | 参照loweringの検査＋fixture移行＋診断 |
| 1 | `feat/d6-declaration-namespace` | D6 | 参照loweringの宣言検査＋fixture移行 |
| 1 | `feat/d4-data-table-columns` | D4 | 製品表＋参照表の対称拡張 |
| 1 | `feat/d1-dsl-catalogue` | D1 | JSON envelope＋catalogue＋文書 |
| 2 | `feat/d2-dsl-source` | D2 | 製品Source選択（Language Plugin経路） |
| 2 | `feat/d3-scope-carriage` | D3 | `semantic.Validation`のscope＋生成・画面 |
| 3 | `feat/d7-contract-examples` | D7 | operator宣言の契約例＋照合診断 |

- **同じ段でも同一ファイルを持つDは並列にしない**（D5/D6は`lower.go`、D1/D2/D3は`cmd/tei`）。
- 段2のD3は**D2のマージ後**に開始する（製品入口で受入を測るため）。
- 各PRは`main`へ直接書かず、独立worktree＋実効leaseを使う（[AGENTS.md](../../AGENTS.md)）。

## 2. 各PRの完了条件

1. **変更前後**に`go run ./cmd/tei ael check -root . -format text`が`status: clean`。
2. 追加した独立ExpectedがPASS、置換対象の更新済み、維持対象が不変。
3. `go test ./reference/tei-dsl-surface/... -count=1`・
   `go test ./reference/... -count=1 -timeout 25m`・`go test ./tools/repository-plan-check -count=1` がexit 0。
   （計画索引・大量文書の節索引・相対リンク・plan到達性もここで検査される）
4. evidence（[実行記録](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md)）と
   チェックリスト・brief・サマリの**PASS数が一致**（`TestPassCountIsConsistentAcrossRecords`）。
5. 未実施・失敗・未確認はNOT RUN／UNVERIFIEDとして区別し、成功と書かない。

## 3. 判断の記録場所

- 判断そのもの: 判断材料の該当節（選んだ選択肢と日付）。
- 実装と検証: evidence（§1の実装範囲、§2の受入、§3の「何を主張しないか」）。
- Owner提示用の要約: Owner判断サマリ（判断済みは状態欄を変える）。
