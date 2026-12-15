# orgperson

`decidedbinding.ResolvePerson` が返した `person_id` が、実際の組織モデルに存在するかを確かめる。

## なぜ必要か

`decidedbinding.ResolvePerson` は `person_id` を**不透明な文字列**として保存し、組織Dataを解釈しない（意図的な境界）。組織モデルを所有するのは [#2386](https://github.com/hat47x/tei-platform/issues/2386) のOwnerである。

しかし「存在しない人物へ結び付いている」ことに誰も気づかないまま進むと、所属や権限の判断が**空の人物**に対して行われる。この層は**存在確認だけ**を行う。

## この層が決めないこと

| 決めないこと | 誰が決めるか |
| --- | --- |
| 所属（Membership）・役職・権限 | 既存の認可Store / 組織モデルのOwner |
| 人物の同一性（同じ人物か） | `decidedbinding.ResolvePerson` の決定 |
| 認可 | Hostの現在Grant（#1174） |
| 認証 | IdP（#3412） |

**存在することは許可ではない。** `CheckResult` は `Outcome` と `PersonID` の二つしか持たない。`TestCheckResultCarriesNoAuthority` がそれを固定している。

## 正常と異常の区別

| 入力 | 結果 |
| --- | --- |
| 存在する | `OutcomePresent`。error でない |
| 存在しない | `OutcomeAbsent`。error でない |
| Directory の障害 | 実行エラー。**`absent` にしない** |
| IDが空・空白・改行入り | 実行エラー |
| Directory が無い | 実行エラー |

人事システムの障害が「この人物は組織に居ない」という業務判断に化けないようにする。

## 識別子は正規化しない

`person-0042` / `Person-0042` / ` person-0042 ` は別の識別子である。正規化すると二人の別人が同じものになる。`TestCheckDoesNotNormaliseTheIdentity` が固定する。

## `World` Directory

既存の Semantic World を読む実装。二つを要求する。

1. 組織モデルが `organization.person` Data を宣言していること
2. その Data が `organization.person.person_id` 属性を宣言していること

どちらか欠ければ**実行エラー**。「Person Data が無いから全員不在」と答えると、設定漏れが業務判断に化ける。

`PersonValues` は、実在する人物の集合を供給する口である。Semantic World の宣言は**型**を述べるもので個々の値ではないため、実Data（DBまたは実Source）から供給する。`nil` のままなら構築不備として拒否する。

## 複数IDの確認

`CheckAll` は**一度の読み**で複数を確かめ、`missing` を与えられた順序で返す。途中で組織Dataが変わって「一部だけ存在する」という一貫性のない答えを作らないため（読みの間の変化自体は防げない）。

## 実装済み / NOT RUN

**実装**：存在確認の境界と10件の独立Expected。`TestWorldDirectoryReadsTheRealOrganizationModel` は**実際の `reference/org-headless-workspace`** を `workspace.Load` で読み、`organization.person` / `person_id` の宣言を確認したうえで存在確認を通す。

**NOT RUN**：

- **実Data（DB）からの `PersonValues` 供給**。現在は試験で供給する。
- 組織モデルの複数版・時点（`validFrom`/`knownFrom`）を跨いだ存在確認。現在の `World` は一つの読みの集合を扱う。
- 人事システム（HR）からの同期。
- `decidedbinding.ResolvePerson` との自動合成（呼出側が順に呼ぶ）。組み合わせた経路の試験は未実装。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。
