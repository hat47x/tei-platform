# 規程ガバナンス（regulation-governance）の意味モデル

`examples/regulation-governance` は、組織規程・業務方針・内部統制・適用範囲・
期限付き例外・承認を、TEIの既存の意味モデル（Data・Rule・Decision）で書いた
最小の作業領域です。モデルと決定表の読み取りはGoの開発ツールだけで動きます。
実PostgreSQLの行に対して同じモデルを読む受入だけが、PostgreSQLを必要とします。

**この例で確認すること:** 規程と例外の記録の形を規則で縛り、適用範囲と例外の
被覆を決定表として書き、`tei validate` がその意味を読み、`tei decisions` /
`tei decide` が一枚の記録に表を当てること。さらに `tei view -environment` が
実PostgreSQLの規程・例外の行を読み、**決定表を実DBの行に当てる**こと。

**確認しないこと:** 実承認権限・実署名・実Hostの認可、`tei` のコマンド面への
新しい入口。実行モード（評価・影響分析・事前検証・承認と失効）の参照実装は
[`tools/reference-regulation-governance`](../../tools/reference-regulation-governance/README.md)
にあります。

## 何をモデル化するか

| 意味 | モデル | 問い |
| --- | --- | --- |
| 組織規程 | `governance.regulation` | 版・有効期間・題名を持つ |
| 条項 | `governance.clause` | 規程の中の一つの義務。対象種別・対象参照・組織を持つ |
| 業務方針 | `governance.policy` | 条項を業務の言い方で述べる |
| 内部統制 | `governance.control` | 方針に証拠を付ける。承認roleを持つ |
| 適用範囲 | `governance.scope` | 対象種別・対象参照・組織・期間を持つ |
| 期限付き例外 | `governance.exception` | 条項・範囲・期間・承認・失効を持つ |
| 承認 | `governance.approval` | 誰がどのroleで承認し、いつ失効したか |
| 影響の宣言 | `governance.binding` | 一つの条項がどのTEIのsubject・Consumerへ届くか |

**「期限付き例外」であることは、記録の形の規則が縛ります。**
`governance.exception.valid_to_is_stated` は終了日が無い例外を不成立にします。
期間の順序（開始≤終了）と、承認日時が開始より後でないことを、別の規則が述べます。
例外の被覆（免除するか）は規則ではなく決定表 `governance.exception_coverage` が
述べ、期限切れの例外は「覆わない」と答えます。

## 決定表

モデルは三つの決定表を持ちます。適用範囲と例外被覆は決定的な三つの真偽値から
答えます。文書は意味の説明で、表が正本です。

| 決定表 | 入力 | 答え |
| --- | --- | --- |
| `governance.regulation_applies` | 対象種別の一致・組織の一致・規程の期間内 | `applies` / `not-applies` |
| `governance.exception_coverage` | 例外の承認・例外の期間内・例外の範囲一致 | `exception-covers` / `control-required` |
| `governance.change_reverify` | 変更の種別（文言・対象範囲・有効期間・例外期間・承認失効） | 次に確かめ直すこと |

三つの表は数値入力を持たないため、`tei validate` は「答える範囲を証明できない」
`DECISION_UNPROVED` を警告として返します。**これは表の欠陥ではなく、証明できない
ことの正直な申告です。** 文字の入力の全体は表が書いていない、という意味です。

## 試す

リポジトリのルートから実行します。

```bash
go run ./cmd/tei validate -workspace examples/regulation-governance
go run ./cmd/tei decisions -workspace examples/regulation-governance
```

`validate` の出力（2026-12-09にこのツリーで実行）:

```
semantic/governance/applicability.tei.md:21:23	warning	DECISION_UNPROVED	...
semantic/governance/change-reverify.tei.md:16:23	warning	DECISION_UNPROVED	...
semantic/governance/exception-coverage.tei.md:23:23	warning	DECISION_UNPROVED	...
ok
```

一枚の記録に表を当てます。

```bash
go run ./cmd/tei decide -workspace examples/regulation-governance \
  -operator governance.exception_coverage \
  -values exception_granted=true,exception_in_period=false,exception_scope_matches=true
```

出力は `governance.exception_coverage	row 3	answer "control-required"` です。
例外が承認されていても、期間が外れていれば義務は残る、という表の行3が答えました。
三つの値がすべてtrueなら行1 `"exception-covers"` です。適用範囲は次で試せます。

```bash
go run ./cmd/tei decide -workspace examples/regulation-governance \
  -operator governance.regulation_applies \
  -values subject_kind_matches=true,org_unit_matches=false,regulation_in_period=true
```

出力は `governance.regulation_applies	row 3	answer "not-applies"` です。

`validate` を通して記録の形を確かめ、`decide` で一枚の記録への答えを見たあと、
複数の記録・規程変更・承認の状態遷移を扱うには参照実装を使います。

```bash
go run ./tools/reference-regulation-governance/cmd/tei-regulation-governance \
  -workspace examples/regulation-governance \
  -mode evaluate \
  -input tools/reference-regulation-governance/testdata/packet.json
```

## 実PostgreSQLの行を読む

`tei view -environment` で、同じモデルを実PostgreSQLの行に対して読めます。

```bash
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/tei_regulation_governance_e2e?sslmode=disable'
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_regulation_governance_e2e
go test ./cmd/tei -run '^TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI$' -count=1 -v
```

- 前提: 空の使い捨てDB `tei_regulation_governance_e2e`。DDLはWorkspaceの宣言から
  `tei desired-schema` で生成し、Seedは
  [`testdata/regulation-governance/seed.sql`](../../testdata/regulation-governance/seed.sql)。
- 期待はSeedとモデルの表から独立に書いている。行ごとの規則の答え（形の不成立・
  `undecided`）と、`governance.regulation_applies`・
  `governance.exception_coverage` の行・答えを照合する。
- **評価に使う6つの真偽値は、Contract Query のSQLが現在の日付・対象・組織の入力から
  導く。** 保存列ではなく、決定表はその結果だけを読む。読めない事実はNULLとして
  返り、決定表は `undecided` を返す（falseに丸めない）。
- 2026-12-09、ハーネスのローカル使い捨てPostgreSQL（17.12）でこの試験は **PASS**。
  CIは `.github/workflows/tei-regulation-governance-postgres-ci.yml` が同じDB名・
  DSNで実行し、SKIPを拒否する。**PR #8054 のCI Runで
  `--- PASS: TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI`（2.93s、
  SKIPなし）を観測した。**

## この例のファイル

| ファイル | 役割 |
| --- | --- |
| `tei.workspace.yaml` | 管理するSourceの起点と、規則が使う演算子の実装選択 |
| `semantic/governance/regulations.tei` | Dataの定義、制約、入力の運び手、効果規則 |
| `semantic/governance/operators.tei.md` | 三つの決定表が読む入力の宣言 |
| `semantic/governance/applicability.tei.md` | 適用範囲の決定表 |
| `semantic/governance/exception-coverage.tei.md` | 例外の被覆の決定表 |
| `semantic/governance/change-reverify.tei.md` | 規程変更の種別ごとの再検証の決定表 |
| `semantic/governance/governance-rules.tei.md` | 記録の形の規則と、規則の例 |
| `databases/governance-core/` | database、persistence、relation-storage、contract、query-realization |
| `applications/exception-register/` | header-detail Pattern、Contract Query の binding、SQL |
| `environments/development/` | database-instance、executor binding |
| `plugins/`・`bundles/` | postgres database provider の参照宣言 |
| [`testdata/regulation-governance/`](../../testdata/regulation-governance/README.md) | 実DB受入のSeedと期待の説明 |

## この例が主張しないこと

- **決定表の答えは業務の許可ではありません。** `applies` も `exception-covers` も
  判断であり、実行の許可・保存・外部効果の成功ではありません。
- **`DECISION_UNPROVED` が出ていることは「表が正しい」の証明ではありません。**
  数値入力が無いため、表が答える範囲を証明できないという意味です。
- **効果規則は宣言です。** `governance.exception.requires_approval` は、例外の成立が
  承認の成立と同じ取引で行われることを宣言しますが、この例はその実行経路を
  接続していません（実DBの書込みもありません）。
- **承認roleは文字です。** 組織図・権限ストア・実署名から解決していません。
- **`governance.binding` のConsumerは宣言です。** 実在・到達性・現在の開示を
  保証しません。
- **実DBの受入は読み取りだけです。** 例外・承認の付与/失効をEffectとして実行する
  経路、実承認権限、Studio、Web、MCPの画面・入口は、この例の範囲外です。

## 関連

- 実行モードと検証の範囲: [`tools/reference-regulation-governance`](../../tools/reference-regulation-governance/README.md)
- 実DB受入のSeedと期待: [`testdata/regulation-governance`](../../testdata/regulation-governance/README.md)
- 実DB受入のCI: [`.github/workflows/tei-regulation-governance-postgres-ci.yml`](../../.github/workflows/tei-regulation-governance-postgres-ci.yml)
- 決定表の書き方: [`docs/decision-table-authoring.md`](../../docs/decision-table-authoring.md)
- 決定表の設計記録: [`plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md`](../../plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md)
- 意味と非主張の設計: [`plan/design/REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md`](../../plan/design/REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md)
