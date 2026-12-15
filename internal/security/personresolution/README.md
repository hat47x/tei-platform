# personresolution

`decidedbinding.ResolvePerson` の解決と `orgperson` の存在確認を、**一つの答え**にまとめる。

## なぜ一つの関数にするか

二つの層は別々の問いに答える。`decidedbinding.ResolvePerson` は「この認可subjectは誰か」を決め、`orgperson` は「その人物は組織モデルに実在するか」を確かめる。どちらか一方だけを呼ぶと、次の二つの誤りが起きる。

| 呼ばないもの | 何が起きるか |
| --- | --- |
| 存在確認を飛ばす | 退職者・誤登録・削除済みの人物へ結び付いたまま、所属や権限の判断へ進む |
| 解決を飛ばす | 誰の存在を確かめたのかが決まらない |

```
Resolve(subject)
  1. decidedbinding.ResolvePerson — 現在有効な結び付けを一つに決める
  2. orgperson.Check   — その人物が組織モデルに実在するかを確かめる
```

1で決まらなければ2へ進まない（誰の存在を確かめるかが決まらないため）。呼出側は順序を選べない。

## 二つの拒否を区別する（運用者のため）

| 拒否 | 意味 |
| --- | --- |
| `unknown_subject` | 結び付けが無い・失効・期限切れ |
| `person_not_in_organization` | 結び付けはあるが、その人物が組織モデルに無い |

どちらも業務上の拒否であり、実行エラーではない。利用者へは区別せずに返し、ログ・監査でだけ区別する。

`person_not_in_organization` は**設定または組織Dataの不整合**であり、退職・誤登録・削除のいずれでもありうる。どれであっても業務上は「この人物は使えない」である。

## 実行エラーは拒否にしない

- 結び付けStoreの障害 → 実行エラー
- 組織Directoryの障害 → 実行エラー
- 時計・Store・Directoryの欠落 → 実行エラー

人事システムの障害が「この人物は組織に居ない」に化けない。

## `ResolveAll` の扱い

各subjectを独立に判定し、入力順を保つ。一つが拒否されても他は止めない。

**途中で実行エラーが出たら全体を失敗させる**（部分的なリストを返さない）。部分リストは「これらのsubjectには人物が無い」という誤った業務判断に見えるため。

`ResolveAll` は subject ごとに `decidedbinding.ResolvePerson` を読む。`orgperson.CheckAll` のように一度の読みにまとめないのは、subject ごとに結び付けの有無が違い、**存在確認の対象集合が読む前には決まらない**ためである。

## 変異試験で確認したこと

存在確認の条件を無効化する変異（`existence.Outcome != orgperson.OutcomePresent && false`）を入れると、**三つの試験が独立に落ちる**。

- `TestResolveRequiresBothALinkAndARealPerson`
- `TestResolveDistinguishesTheTwoDenialsForOperators/人物が組織に無い`
- `TestResolveAllKeepsOrderAndJudgesEachIndependently`

存在確認が実際に効いていることを、一つの試験ではなく複数の角度から支えている。

## この層が決めないこと

| 決めないこと | 誰が決めるか |
| --- | --- |
| 所属（Membership）・役職・権限 | 既存の認可Store / `security.authorize`（#1174） |
| 人物の同一性 | `decidedbinding.ResolvePerson` の決定 |
| 組織モデルの解釈 | `orgperson` |
| 認可 | Hostの現在Grant（#1174） |

`Result` は `Outcome` / `Reason` / `PersonID` の三つしか持たない。所属・役職・権限を返すフィールドが無い（`TestResultCarriesNoAuthority`）。

## 実装済み / NOT RUN

**実装**：二段の解決と9件の独立Expected（合成Go試験）。

**NOT RUN**：

- **一貫性**：`ResolveAll` は subject ごとに読むため、読んでいる途中で組織Dataが変わりうる。二つの読みを一つのSnapshotに固定する仕組みは無い。
- 実DB・実Host経路。
- 組織モデルの時点（`validFrom`/`knownFrom`）を跨いだ存在確認。
- `security.authorize` への接続（この層は人物識別子を返すだけで、認可を呼ばない）。

設計の全体は [`plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md`](../../../plan/design/IDENTITY_LINK_AND_ORGANIZATION_BINDING_2026-12.md) を参照。
