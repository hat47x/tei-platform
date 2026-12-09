# 学習用のSkill

このディレクトリは、TEIの作業を生成AIと進めるときに読み込む**タスク別のSkill**を置く場所です。Skillは、特定の作業で守る手順と確認事項をまとめた文書で、リポジトリ共通の規約（[`AGENTS.md`](../AGENTS.md)）を上書きしません。規約とSkillが食い違う場合は、規約と各正本文書が優先です。

## 現在のSkill

| Skill | いつ使うか | 何を守るか | 状態 |
| --- | --- | --- | --- |
| [`yi-tei-modeling`](yi-tei-modeling/SKILL.md) | 既存のWorkspace・モデル・Relation・Sourceを、read-onlyのCLIで発見・検証・追跡するとき | 対象版と診断を保持し、書込み・受理・生成物の配布を暗黙に行わない | 本文は main に統合済み（[#2607](https://github.com/hat47x/tei-platform/pull/2607)）。増分効果・二Harness互換・Owner正式受理は未成立 |
| [`yi-tei-realization-scope`](yi-tei-realization-scope/SKILL.md) | 図表・Rule・Operationからコード生成や実装を依頼する前に、対象と実現方式を絞るとき | 未確定の業務意味や実行権限を生成AIに推測させない。独立Expectedを候補生成の前に固定する | 手順は本文にある。適用結果の測定は未実施 |
| [`ops-manual-review`](ops-manual-review/SKILL.md) | 運用手順書（`*.ops.md`）を知識資産として点検し、設計との双方向整合性・仕様発掘・生成試験・生成AIの根拠を読むとき | 手順書を第二の意味正本にしない。候補・検査・生成試験を受理・実行・欠陥判定として扱わない。宣言と未確認を分けて報告する | 本文はこのPRにあり（[#7965](https://github.com/hat47x/tei-platform/issues/7965)）。参照Workspaceと試験用手順書で実測。規程ガバナンス（`-governance-workspace`）の決定表・規則との照合も追加（[#8125](https://github.com/hat47x/tei-platform/issues/8125)・帳票/媒体は[#8153](https://github.com/hat47x/tei-platform/issues/8153)・復旧/結果不明は[#8157](https://github.com/hat47x/tei-platform/issues/8157)）。実運用の手順書・実DB実行・SHO Writer連携は未確認 |

状態の語は、[実行できる例](../examples/README.md)と同じ三つ（動く・試験だけ・未実装）を基準に、Skillでは「本文が main にある」と「効果が測定済みである」を分けて書きます。**Skillがあることと、そのSkillが作業の質を上げたことは別です。**

## Skillを読む

- Skillの本文は `SKILL.md` です。先頭の front matter の `description` が、そのSkillを使う条件を示します。
- 補足資料は Skill のディレクトリ内（`references/`・`tests/` など）に置きます。本文から相対リンクで辿れるようにしてください。
- Skillは必要なときだけ読みます。すべてのSkillを毎回読み込むと、本来の設計判断が埋もれます。

## Skillを足す・直すとき

- 一つの作業を一つのSkillにします。複数の作業をまとめた巨大なSkillは作りません。
- 本文には、**いつ使うか**、**手順**、**このSkillで決めないこと**、**確認できた範囲**を書きます。確認できていない範囲を、確認済みと読める形で書きません。
- 実行するコマンドは、実際に動かして確かめたものだけを書きます。動かしていないコマンドには、その旨を添えます。
- この一覧の表にも一行足してください。一覧と実体のずれは `tools/repository-plan-check` の試験が検査します（`examples/` と同じ仕組みです）。

## Skill の参照が実在するかを検査する

Skill は読み手を他の文書へ送ります。移送先が動くと、**Skill は今も読み込めて、リンクだけが切れます**。
読み込めるので、道具は何も失敗しません。だから別に検査します。

```bash
python3 -B skills/check-skill-references.py                # すべての Skill
python3 -B skills/check-skill-references.py --skill skills/yi-tei-realization-scope
```

確かめるのは、相対リンク・コードスパンで名指したリポジトリのパスが**追跡された実在のパス**へ解決すること、
リポジトリの外へ出ないことです。値をパスと誤認しないよう、`tei.cli.discovery/v0` や `subject.kind/id` のような
**スキーマID・欄の書き方は対象外**にしています（初回の実行で6件の偽陽性が出たため）。

**この検査が示さないこと**：その参照先が Skill の指す問いに答えているか、Skill の助言が正しいか、
エージェントがそれに従ったか。リンクが解決しても、別の文書を指していれば通ります。
回帰試験は `skills/tests/` にあり、CI の `tei-product-skill-qualification` が実行します。

### 参照先が動いたとき、検査は走るか

上の検査は **CIの `tei-product-skill-qualification` が起動したときだけ** 走ります。
そのworkflowは `paths:` で起動する変更を選んでいるので、**Skillが参照するファイルが `paths:` に無いと、
そのファイルを改名・削除しても検査が走らないまま壊れたSkillが統合されます**。

2026-12-06の実測で、Skillが名指すリポジトリのパスは12件、`paths:` で覆っていたのは6件でした
（`plan/design/AI_GENERATOR_AUTHORING_STANDARD_2026-11.md` など6件が外れていました）。
`tools/repository-architecture-check` が **Skillが名指すパスが `paths:` に無いと落とす** 検査を持ちます。

Skillが参照するパスの一覧は、上の検査自身が出力します（判定は検査側が出し、パスの一覧はstdoutへ出ます）。

```bash
python3 -B skills/check-skill-references.py --list-references
```

**Skill参照が「何参照しているか」の正本は、この検査自身**です。別の検査が同じ判定を別の実装で
書き直すと、両者が別の集合について正しくなりえます。だから別の検査はこの一覧を読みます。

`skills/tests/` は **Skill の試験置き場であり、Skill そのものではありません**。`SKILL.md` を持たず、この一覧の表にも載せません。`skills/` 直下のディレクトリは原則として Skill とみなし、`SKILL.md` の有無を `tools/repository-plan-check` の試験が検査します。共有の置き場を増やす場合は、その試験の除外一覧へ理由つきで加えてください。

## 関連する文書

- [開発エージェント共通規約](../AGENTS.md)：すべての開発エージェントが最初に読む入口
- [エージェント作業ガイド](../docs/agent-development-guide.md)：リポジトリの構成と、作業別の参照先
- [開発知識の蓄積と自律開発](../docs/agent-knowledge.md)：再利用できる知見をどこへ還元するか
- [実行できる例](../examples/README.md)：手を動かして確かめる例



