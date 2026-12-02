# 学習用のSkill

このディレクトリは、TEIの作業を生成AIと進めるときに読み込む**タスク別のSkill**を置く場所です。Skillは、特定の作業で守る手順と確認事項をまとめた文書で、リポジトリ共通の規約（[`AGENTS.md`](../AGENTS.md)）を上書きしません。規約とSkillが食い違う場合は、規約と各正本文書が優先です。

## 現在のSkill

| Skill | いつ使うか | 何を守るか | 状態 |
| --- | --- | --- | --- |
| [`yi-tei-modeling`](yi-tei-modeling/SKILL.md) | 既存のWorkspace・モデル・Relation・Sourceを、read-onlyのCLIで発見・検証・追跡するとき | 対象版と診断を保持し、書込み・受理・生成物の配布を暗黙に行わない | 本文は main に統合済み（[#2607](https://github.com/hat47x/tei-platform/pull/2607)）。増分効果・二Harness互換・Owner正式受理は未成立 |
| [`yi-tei-realization-scope`](yi-tei-realization-scope/SKILL.md) | 図表・Rule・Operationからコード生成や実装を依頼する前に、対象と実現方式を絞るとき | 未確定の業務意味や実行権限を生成AIに推測させない。独立Expectedを候補生成の前に固定する | 手順は本文にある。適用結果の測定は未実施 |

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

## 関連する文書

- [開発エージェント共通規約](../AGENTS.md)：すべての開発エージェントが最初に読む入口
- [エージェント作業ガイド](../docs/agent-development-guide.md)：リポジトリの構成と、作業別の参照先
- [開発知識の蓄積と自律開発](../docs/agent-knowledge.md)：再利用できる知見をどこへ還元するか
- [実行できる例](../examples/README.md)：手を動かして確かめる例
