# 前提 Skill と能力低下の既存機構（2026-12-16）— 親による実測

- 記録者: lead（P0-3 プラグイン基盤・構成管理側）
- HEAD: `406c69e77c`（branch `feat/p0-3-plugin-cli-matrix`、origin/main マージ後）
- 目的: objective の「前提Skillの自動導入と、未導入時の能力低下も整理してください」
  に対し、**製品契約にそうした概念が在るかを実測で確定する**。
- **委任の記録**: `oss-skill-precondition` へ委任したが、**報告もファイルも残さず
  終了**（`Test-Path` = False）。親が全経路を読み直した。

## 1. 「Skill」は製品契約に存在しない

`internal/plugin` 配下で `skill`（大文字小文字無視）を grep → **0件**。

`type Skill`・`SkillRegistry`・`RequiredSkill`・`skillRef` を `internal/` 全体で
grep → **0件**。

`.tei` 宣言ファイルで `skill` を grep → 2件、**どちらもコメント**で、
いずれも `research/` 配下の試作が `skills/cultural-substrate-weaving/SKILL.md`
（開発時エージェント用スキル）を文中で参照しているだけ。

**したがって「Skill」は製品の Plugin 契約の語彙に無い。** 在るのは
リポジトリ直下の `skills/`（**開発時のエージェントへの手順書**）だけで、
製品の実行経路・Lock・Capability とは無結合である。

## 2. `plugin.Definition` が宣言できる依存は3種類だけ

`internal/plugin/model.go:148-166`:

| 欄 | 型 | 意味 |
| --- | --- | --- |
| `Requires` | `[]Requirement` | **plugin id** で依存を名指す |
| `RequiresCapabilities` | `[]CapabilityRequirement` | **能力**で依存を名指す（実装は resolver が選ぶ） |
| `External` | `[]ExternalRequirement` | 外部（tool など）への依存 |

**Skill を要求する欄は無い。** `model.go:155-163` のコメントが
`Requires`（実装を名指す）と `RequiresCapabilities`（必要を名指す）を
意図的に分けていることを説明しているが、**第三の概念を持ち込んでいない**。

## 3. 自動導入に相当する機構 — **無し**

- `install`・`導入`・`auto-install` に当たる product path は無い。
- `plugin-plan -action install` は**計画を返すだけ**で、適用は無い
  （#2550・#4377 待ち。→ `measure-install.md`）。
- したがって「Skill が無いから自動で入れる」という経路の**部品すら無い**。

**Schema にも Plugin にも Lock にも Skill の概念が無いので、自動導入は
「未実装」ではなく「構造として存在しない」。**

## 4. 能力低下に相当する機構 — **最も近いのは `Level` の語彙**

`internal/plugin/management/inventory.go:154-161`:

```go
// Level statuses. "no-provider" is distinct from "multiple-providers", and an
// unknown provider is never reported as covered.
const (
    LevelProvided          = "provided"
    LevelNoProvider        = "no-provider"
    LevelMultipleProviders = "multiple-providers"
    LevelUnsupported       = "unsupported"
)
```

`Level`（`:166-172`）は `Kind`・`ID`・`Provider`・`Providers`・`Status` を持ち、
**被覆は宣言された能力から導かれ、名前からは導かない**（`:165` のコメント）。

| Status | 意味 |
| --- | --- |
| `provided` | Provider が一意に定まった |
| `no-provider` | **Provider が不在**（＝能力が満たされない） |
| `multiple-providers` | Provider が曖昧（選べない） |
| `unsupported` | 対応していない |

**これが「未導入時の能力低下」に最も近い既存機構である。** ただし:
- 対象は **provider の被覆**であって、Skill の前提ではない
- `Level` は `Kind`（database インスタンスまたは product feature）を
  `ID` で一意に名指すので、Skill のような**手順書**を座標を持てない

## 5. したがって整理された答え

| objective の問い | 実測の答え |
| --- | --- |
| 前提 Skill を宣言する欄はあるか | **無い**（`Definition` は3種の依存のみ） |
| 未導入の Skill を自動導入する経路はあるか | **無い**（install の適用入口自体が無い） |
| 未導入時の能力低下を測る機構はあるか | **Skill としては無い**。最も近いのは `Level` の `no-provider`/`multiple-providers`/`unsupported`（provider の被覆） |
| Skill は製品語彙か | **違う**。`skills/` は開発時エージェントの手順書で、Lock・Capability・Resolver と無結合 |

**導入するとしたら新しい概念が1つ増える**（Skill 型・宣言欄・導入経路・
低下の報告）。objective の「新しい機構の追加を当然視せず」と
#951 判断6「新しい lock・registry・状态は足さない」に照らすと、
**安易に増やすべきではない**。既存の `RequiresCapabilities` + `Level` で
「必要は名指せる・不在は報告できる」は既に成立しており、
Skill を別概念にすべきかは **#951 の Owner 判断**である。

## 6. この監査が確認していないこと

- `skills/` 配下の各 SKILL.md の内容と、製品への参照が本当に無いこと
  （grep は `.tei`・`.go` のみ。Markdown 内の相互参照は追っていない）
- `internal/plugin` 以外（`internal/execution`・`internal/operations` 等）に
  Skill 相当の概念が無いこと（`internal/` 全体の grep は型名のみ）
- Studio・DSL・MCP 入口が Skill を扱っているか
- 非公開 `TEI_MEMBER_WORK_PROMPT.md` が Skill をどう定義しているか
  （本セッションから参照不可）