# DSL Surface Owner提示前の最終チェックリスト（2026-12-15）

- **使い方**: Ownerへ提示する直前に、上から順に実行して確認する。すべて本worktreeで実行できる。
- 入口: [Owner判断サマリ](DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md) ／
  [判断材料](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md) ／
  [実行記録](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md)。
- 以下は**本Surfaceの範囲**の確認であり、意味受理・実DB・Grant・Stage1→Stage2は**NOT RUN**。

## 提示前チェック（10項目）

| # | 確認 | コマンド | 期待 |
| --- | --- | --- | --- |
| 1 | 最新mainへ追随 | `git fetch origin main && git rebase origin/main && go build ./cmd/tei` | behind 0・build成功 |
| 2 | AELがclean | `go run ./cmd/tei ael check -root . -format text` | `status: clean`（findings 0） |
| 3 | reference全体が緑 | `go test ./reference/... -count=1 -timeout 25m` | exit 0 |
| 4 | reference個別PASS数 | `go test ./reference/tei-dsl-surface/... -count=1` | **406 PASS / 0 FAIL** |
| 5 | cmd必須PASSコア | `go test ./cmd/tei -run "TestDsl|TestAcceptedCommandsMatchDispatch|TestSharedFlagNamesFollowTheDispatchTable|TestCommandCatalogReadOnlyDiscovery" -count=1` | PASS |
| 6 | 射影・横断・負例 | `go test ./cmd/tei -run "TestEveryReferenceFixture|TestProjectedOneConceptWorkspaceValidates|TestProjectedWorkspaceValidationRefuses" -count=1` | PASS |
| 7 | 計画索引・リンク | `go test ./tools/repository-plan-check -count=1` | exit 0 |
| 8 | 記録の数値一致 | PASS数一元管理ガードを含むreference個別試験 | 4文書が406で一致 |
| 9 | 判断材料の索引・未判断 | `go test ./reference/tei-dsl-surface -run "AcceptanceBrief" -count=1` | PASS（D1〜D7は未判断のまま） |
| 10 | 文書クラスタのリンク | `go test ./reference/tei-dsl-surface -run "OwnerDocumentCluster|ReliabilityPage" -count=1` | PASS（欠落・引用不実在なし） |

## 提示時に必ず添えること

- **NOT RUN**: 意味受理・Grant・Provider選択・実PostgreSQL読取・`targetgen`・Stage1→Stage2・
  Studio/MCP/Web公開・Musubi全移植・`cmd/tei`全件PASS。
- **UNVERIFIED**: Musubi側仕様（AUTHOR-REPORTED・独立検証なし）。
- 判断材料は**提案**であり、D1〜D7は**未判断**（`TestAcceptanceBriefDecisionsRemainUndecided`が検証）。
- 判断する場合はサマリの「判断を記録する書式（コピー用）」で記録し、
  [作業手順](DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md)の完了条件に従う。
