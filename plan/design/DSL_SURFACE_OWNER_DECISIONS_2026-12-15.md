# DSL Surface のOwner判断サマリ（2026-12-15・1ページ）

- **位置づけ**: 判断材料（提案）。採用・受理・catalogue掲載・`.dsl`製品入力化を決めるものではない。
- **正本**: 詳細・根拠・影響・選択肢は
  [DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md](DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md)。
  実行記録は [evidence/P0_4_DSL_SURFACE_2026-12-13](../../plan/evidence/P0_4_DSL_SURFACE_2026-12-13/README.md)（387 PASS）。
- **状態**: D1〜D7は**すべて未判断**。本Surfaceはread-only観測路であり、意味受理・Grant・実DB・
  Stage1→Stage2のいずれでもない。

## 判断一覧（何を決めるか・選ぶと何が起きるか）

| # | 決めること | 選択肢（A／B／C） | 選んだ場合に起きること | 根拠の所在 |
| --- | --- | --- | --- | --- |
| D1 | `tei dsl`を`tei commands`の選択的read-only公開へ含めるか | A: 含める／B: 含めない（現状） | Aは`tei.cli.dsl/v0`のJSON契約を先に固定する必要。Bは「全コマンド一覧ではない」文書記述と整合 | brief §D1 |
| D2 | `.dsl`を製品Workspaceの正式Sourceにするか | A: 採用／B: 参照のみ（現状） | AはLanguage Plugin経路の採用（設計は**評価待ち**・#988）。Bは`.dsl`が製品入力にならない | brief §D2 |
| D3 | row-scopeの`per <relation>`を製品へ運搬するか | A: 製品`Validation`へscope追加／B: 参照のみ（現状） | Aは評価・生成・画面へ波及する大きめの変更。Bは射影でscopeが空 | brief §D3 |
| D4 | Data item tableへ修飾・Relation列を追加するか | A: 両側同時に拡張／B: 現状の5列 | 製品`ParseDataTable`は**5列**（description/display含む）を既に受理し参照も対応済み。Aは両側の独立Expectedが前提 | brief §D4 |
| D5 | `refutes/confirms on some rows`をper-record operatorでも許すか | A: 全行読み入力を必須化／B: 参照の拡張を残す | 製品設計は「行すべてを読む入力を持つOperatorが…」と定義し**Aが設計意図に沿う**。policy自体はrow-scoped実証が残る | brief §D5 |
| D6 | `tei.*`namespaceのoperator宣言をsource内で許すか | A: 宣言idをsource namespaceへ限定／B: 標準名宣言を許す（現状） | 製品は「修飾名は宣言namespace内」。Aは集約fixtureの宣言形を変え、射影拒否は実装未提供へ移る。残る論点は**集約族をReference固有のまま置くか**（#988） | brief §D6 |
| D7 | 例示表の独立執筆と「期待vs実装」不一致の扱い | A: 不一致診断を参照へ／B: 射影層に置く／C: 契約例を宣言へ追加 | A/Bは診断の置き場所。Cは新構文で製品`TEI_OPERATOR_IMPLEMENTATION_MISMATCH`と同じ意味を参照に持たせる | brief §D7 |

## 未判断のまま残る帰結（すべて現状で確認済み）

- 本Surfaceは**read-only観測路**のまま（`tei dsl`は`tei commands`に出ない・製品は`.dsl`を読まない）。
- 製品`tei validate`を通るのは整えた射影Workspaceまで。意味受理・実DB・Grant・Provider選択・
  Stage1→Stage2・`targetgen`は**NOT RUN**。
- 全fixture横断テストが、製品側の拒否を**理由文字列つきで境界として固定**している
  （grouped射影／実装未提供／namespace外宣言／rule 0件／refuteのall-row要求／rules-only fixture）。
- `ProjectabilityBoundaries`とShell`:check-projectability`で、D5/D6に該当する宣言を
  **その場で列挙**できる（判断の対象集合を見ながら決められる）。

## 決めた後にこちらが行うこと

1. 受入条件を**実装から独立したExpected**として書き、該当テストを先に落としてから実装する。
2. 意味受理・実DB・対外公開を伴う場合は、[ADR-0035](../../plan/adr/0035-autonomy-levels-and-verification-packets.md)に従う。
3. 判断を`plan/NOW.md`の到達点（初回利用者の5ステップ）との関係で記録する。
