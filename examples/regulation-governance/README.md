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

複数の記録をまとめて当てるときは `-records` に記録のJSON配列を渡します。応答は
既存の `tei.cli.decide/v1` 封筒で、`authorityLimits` には次の非主張が入ります。

- 答えは判断であり実行許可ではない（`isApproval=false`）
- 承認権限・署名・Host認可はそれぞれのOwnerのもの
- 読めなかった記録は `undecided` のままで、「義務なし」ではない

`-records` の入力は**事実**（true/false）です。単一記録からの導出は決定表のmarkの
`derives` に宣言します。評価時点による期間の内外の導出は
[#8221](https://github.com/hat47x/tei-platform/issues/8221)（PR #8389）で実装済みです。
承認日の境界、取消日と承認日の順序、評価時点が取消日より厳密に前であることを
記録導出で検査します。取消日当日から承認は無効です。
要求role等を含むSQL経路との全述語の意味一致は
[#8412](https://github.com/hat47x/tei-platform/issues/8412) の未完了受入です。
実DBの行から事実を導く経路は次の節の `tei view -environment` です。

一つの記録（canonical属性ID→値のJSON）から、決定表のmarkに導出を宣言した
真偽値入力を導くこともできます: `tei decide -record <file>`。記録が値を持たない属性は
**未取得**として `undecided` のまま残り（falseに丸めない）、空文字は**null**として
presence規則を不成立にします。取消日がないと確認できた記録は
`governance.exception.revoked_on` を空文字で渡します。未取得の取消日を未取消とみなしません。同じ入力を `-record` と `-values` の両方で与えると
拒否されます。詳しくは [`docs/decision-table-authoring.md`](../../docs/decision-table-authoring.md)
の「事実の導出を宣言する」「記録から導いて答える」「評価時点を運ぶ属性」。

**評価時点**（`governance.exception.evaluated_on`、保存しない運び手・Owner判断D #8221）
も記録の属性として渡します。期間の内外は2本の規則
（`valid_from` は `evaluated_on` より後に始まらない／`evaluated_on` は `valid_to` を
超えない。当日は両端に含める）から `exception_in_period` として導かれます。
評価時点を渡さなければ両規則は未取得のまま `undecided` を返し、**既定日・暗黙の時計は
使いません**。呼出し側から渡された記録の真正性・最新性・完全性や実運用の認可を
保証するものではありません。

`validate` を通して記録の形を確かめ、`decide` で一枚の記録への答えを見たあと、
複数の記録・規程変更・承認の状態遷移を扱うには参照実装を使います。

```bash
go run ./tools/reference-regulation-governance/cmd/tei-regulation-governance \
  -workspace examples/regulation-governance \
  -mode evaluate \
  -input tools/reference-regulation-governance/testdata/packet.json
```

## 振る舞い仕様（README駆動BDD）

この節は、上の「試す」が示す答えが**決定表の行と独立に一致する**こと、表が証明できない範囲を隠さないことを、実行可能な例で固定する。方法と限界は[README駆動BDD](../../docs/readme-driven-bdd.md)を参照する。次のコマンドで検査する。

```bash
go run ./tools/readme-bdd -readme examples/regulation-governance/README.md
```

| 制約ID | 業務上の制約 | 独立Expectedの由来 |
| --- | --- | --- |
| G1 | 一枚の記録に対する答えは、決定表が名指した行の答えと一致する（例外が承認されていても期間外なら義務は残る） | §決定表の行3と§試すの記述（2026-12-15に実CLIで実測。出力は `governance.exception_coverage<TAB>row 3<TAB>answer "control-required"`） |
| G2 | 三つの値がすべて成立したときは、行1の `exception-covers` を答える | §試すの記述（2026-12-15実測: `row 1	answer "exception-covers"`） |
| G3 | 適用範囲も、宣言した行の答えへ写す（組織単位が一致しなければ `not-applies`） | §決定表の `governance.regulation_applies` の行3と§試すの記述（2026-12-15実測: `row 3	answer "not-applies"`） |
| G4 | 存在しない決定表を尋ねたら、実在する三つを名指して拒否し、既定の答えを作らない | §決定表の表一覧と実測（2026-12-15: 標準出力0行・stderrが `governance.nope` と表一覧を名指す） |
| G5 | 表が数値入力を持たないことは `DECISION_UNPROVED` として警告し、隠さずに `ok` で終わる | §試すの2026-12-09の出力記録と実測（2026-12-15: 警告3件・末尾 `ok`・終了コード0） |

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "G1-exception-in-period-false",
  "constraint": "G1",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "decide", "-workspace", "examples/regulation-governance", "-operator", "governance.exception_coverage", "-values", "exception_granted=true,exception_in_period=false,exception_scope_matches=true"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutEndsWith": "answer \"control-required\"",
    "stdoutContains": ["governance.exception_coverage\trow 3\tanswer \"control-required\""]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "G2-exception-all-true",
  "constraint": "G2",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "decide", "-workspace", "examples/regulation-governance", "-operator", "governance.exception_coverage", "-values", "exception_granted=true,exception_in_period=true,exception_scope_matches=true"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutContains": ["governance.exception_coverage\trow 1\tanswer \"exception-covers\""],
    "stdoutNotContains": ["control-required"]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "G3-regulation-does-not-apply",
  "constraint": "G3",
  "kind": "normal",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "decide", "-workspace", "examples/regulation-governance", "-operator", "governance.regulation_applies", "-values", "subject_kind_matches=true,org_unit_matches=false,regulation_in_period=true"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutContains": ["governance.regulation_applies\trow 3\tanswer \"not-applies\""],
    "stdoutNotContains": ["answer \"applies\""]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "G4-unknown-decision-is-refused",
  "constraint": "G4",
  "kind": "error",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "decide", "-workspace", "examples/regulation-governance", "-operator", "governance.nope", "-values", "exception_granted=true"],
  "timeoutSeconds": 300,
  "expect": {
    "exitNonZero": true,
    "stdoutEmpty": true,
    "stderrContains": ["governance.nope", "governance.exception_coverage"]
  }
}
```

```tei-readme-bdd
{
  "format": "tei.readme-bdd/v0",
  "caseId": "G5-validate-declares-the-gap",
  "constraint": "G5",
  "kind": "boundary",
  "cwd": ".",
  "argv": ["go", "run", "./cmd/tei", "validate", "-workspace", "examples/regulation-governance"],
  "timeoutSeconds": 300,
  "expect": {
    "exitCode": 0,
    "stdoutEndsWith": "ok",
    "stdoutContains": ["DECISION_UNPROVED"]
  }
}
```

G3・G2の `stdoutNotContains` は、答えが**別の行へ落ちていないこと**を固定する。答えの行番号だけを見ると、表の行がずれたときに同じ文字列が別の行で成立し得るため、行番号つきの文字列と、反対の答えの不在を併せて置く。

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
- 実測は2系統あり、**使用したPostgreSQLの版が違う**ことを区別して記録します:
  - ローカル受入: 2026-12-09、ハーネスのローカル使い捨てPostgreSQL（**17.12**）で **PASS**。
  - CI受入: `.github/workflows/tei-regulation-governance-postgres-ci.yml` が同じDB名・DSNで
    **`postgres:16` サービス**に対して実行し、SKIPを拒否する。**PR #8054 のCI Runで
    `--- PASS: TestRegulationGovernanceReadsRealPostgresThroughTheProductCLI`（2.93s、
    SKIPなし）を観測した。**

## 例外の付与と失効を実DBへ書く

`governance_administration` の `command` Pattern は、例外の付与
（`governance.exception.grant`）と失効（`governance.exception.revoke`）を宣言します。
付与は同じ取引で承認を書き（`governance.exception.requires_approval`）、失効は同じ
取引で例外と承認の両方に取消日を書きます（`governance.exception.revocation_withdraws_approval`）。
どちらも**製品の機構**（`command.Invoker` と effect-commit 境界）を**参照実行から**通り、
新しいWriter・Store・Authorityを作りません。**製品CLI（`tei` コマンド）からの書込み入口は
未実装**です——書込み経路を持つのは参照実行の受入だけです。

```bash
export TEI_VIEW_PG_DSN='postgres://<利用者>@localhost:5432/tei_regulation_governance_e2e?sslmode=disable'
export TEI_VIEW_PG_CONFIRM_ISOLATED=tei_regulation_governance_e2e
go test ./tools/reference-regulation-governance \
  -run '^TestRegulationGovernanceEffectAgainstRealPostgres$' -count=1 -v
```

- 期待は、モデルの7つの例外規則と2つの効果規則、そしてfixtureのOwner契約から
  独立に書いている。認可拒否（行0・版0）、期限の順序・職務分掌・範囲の
  不一致の業務拒否、付与の成功（例外1行と承認1行）、再送（同じOperationIDは
  1記録1行）、失効（両方に同じ取消日）、失効済みの再失効の拒否、失効後の
  再付与が2つ目の例外を作らないことを照合する。
- 実測の版の区別: ローカル受入は 2026-12-09、使い捨てPostgreSQL（**17.12**）で
  **PASS**（9サブテスト）。CI受入は同じworkflowが **`postgres:16` サービス**の同じDBで
  実行し、SKIPを拒否する。
- **認可拒否・業務拒否・不明の区別は参照実行の読み取りです。** 製品の
  `Invoker` は実行器の失敗を `COMMAND_EXECUTION_FAILED` に包むため、参照実行は
  原因鎖をたどって区別しています。製品全体の分類は #8018 が所有します。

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
- **効果規則の実行は参照実行の中だけ。** `governance.exception.requires_approval` と
  `governance.exception.revocation_withdraws_approval` は、同じ取引で承認を書く/
  取り消すことを宣言します。`tools/reference-regulation-governance` の受入は
  fixtureのOwnerルーチンでそれを実行しますが、製品CLIからの書込み入口はまだありません。
- **承認roleは文字です。** 組織図・権限ストア・実署名から解決していません。
- **`governance.binding` のConsumerは宣言です。** 実在・到達性・現在の開示を
  保証しません。
- **実DBの受入の書込みはfixtureスキーマです。** 実運用のスキーマ・Ownerルーチン・
  権限分離・実承認権限、Studio、Web、MCPの画面・入口は、この例の範囲外です。

## 関連

- 実行モードと検証の範囲: [`tools/reference-regulation-governance`](../../tools/reference-regulation-governance/README.md)
- 実DB受入のSeedと期待: [`testdata/regulation-governance`](../../testdata/regulation-governance/README.md)
- 実DB受入のCI: [`.github/workflows/tei-regulation-governance-postgres-ci.yml`](../../.github/workflows/tei-regulation-governance-postgres-ci.yml)
- 決定表の書き方: [`docs/decision-table-authoring.md`](../../docs/decision-table-authoring.md)
- 決定表の設計記録: [`plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md`](../../plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md)
- 意味と非主張の設計: [`plan/design/REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md`](../../plan/design/REGULATION_GOVERNANCE_MODEL_AND_EXECUTION_2026-12.md)

## この例のフィーチャ索引

`semantic/governance/index.tei.md` は、この例の六つの設計資産（型と記録の形、規則、
決定表が読む入力の宣言、三つの決定表）を一つのフィーチャ `governance` としてまとめ、
読み順を `entry` で宣言しています。

```sh
go run ./cmd/tei project-index -workspace examples/regulation-governance
go run ./cmd/tei project-index -workspace examples/regulation-governance -trace governance -format text
```

読み順を `entry` に書いたのは、順序自体が設計判断だからです。所有ファイルから
パス順に導出すると `applicability` から始まり、何を縛る規則なのかが先に来ません。
規則は「記録の形」を、決定表は「判断」を述べ、どちらも同じ単位が所有します。

`-trace governance` の変更範囲には、決定表が `decision of` の印で名指す演算子と、
`derives ... from` で名指す規則が道案内として現れます。この道案内は Markdown の
コメント中のトークンであり、記録された Source Index には入りません。

<!-- project-index:start -->
## 設計資産の読み順

- [規程ガバナンス](semantic/governance/index.tei.md) — 規程・条項・方針・統制・適用範囲・期限付き例外・承認の意味と、例外が義務を覆うかを決める決定表。（読み順 1）
  - 最初に読む: [semantic/governance/regulations.tei](semantic/governance/regulations.tei)
  - 最初に読む: [semantic/governance/governance-rules.tei.md](semantic/governance/governance-rules.tei.md)
  - 最初に読む: [semantic/governance/operators.tei.md](semantic/governance/operators.tei.md)
  - 最初に読む: [semantic/governance/applicability.tei.md](semantic/governance/applicability.tei.md)
  - 最初に読む: [semantic/governance/exception-coverage.tei.md](semantic/governance/exception-coverage.tei.md)
  - 最初に読む: [semantic/governance/change-reverify.tei.md](semantic/governance/change-reverify.tei.md)
<!-- project-index:end -->
