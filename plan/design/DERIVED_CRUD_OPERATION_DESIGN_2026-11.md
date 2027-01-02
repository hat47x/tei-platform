# Data-first から標準CRUD・検索・保守画面までの導出（設計候補）

- 状態: **提案中（未採用）**
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)（Critical Product Gap: Data-first から標準CRUD/検索/保守画面までの即時実行）
- 前提: [操作面の導出と、操作ごとの自律区分](OPERATION_SURFACE_DESIGN_2026-11.md)（以下「操作面の設計」）
- 関連: [Application Pattern v1](APPLICATION_PATTERN_V1_DESIGN.md)、[業務副作用の段階・確定後効果](BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md)、#1129、#1130、#1640（D2）、#1124（統合モデラー）、#1803（設計成果物）
- この文書の役割: #1127の「初期デモ」と「受入」を、実装できる粒度まで決める。操作面の一般規則は操作面の設計に置き、ここでは標準CRUDに固有の決定だけを書く。

## 1. 現在できていないこと（2026-11-01 時点の main で確認）

`order_entry` には次の宣言がある。

```tei
pattern order_entry.order_record record {
    data sales.order
}
```

この宣言は「アプリケーションが `sales.order` を一件として扱う」ことだけを意味し、[Application Pattern v1](APPLICATION_PATTERN_V1_DESIGN.md) が明記するとおり、項目・入力規則・更新可能性・遷移・押せる操作を持たない。Workspace Validation は参照先の存在と種別ごとの field の可否だけを検査する（[`internal/validation/application_pattern.go`](../../internal/validation/application_pattern.go)）。したがって現在は、次のどれも宣言からは決まらない。

- 一覧に出す項目、並び順、件数の上限
- 一件参照のキーと、キーが無い場合の振る舞い
- 登録・更新の入力項目と、更新してよい属性
- 同時更新の検出方法
- 削除してよいか、廃止（状態変更）にすべきか
- 一覧から参照へ、参照から更新へ進む遷移

この状態では、データを定義しただけでは、一覧も入力画面も出ない。一覧を出すには Query とパターンの宣言を別に書き、入力画面はさらに実行先の実装を要する。TEIの最初の利用者価値（データを書いたら業務画面が動く）が、もっとも早い地点で止まる。

## 2. 何を導出するか

`data`、`persist`、`candidate-key`／`primary-key`、`validation`、アプリケーションのデータソース別名から、次の標準操作を導出する。導出は読み取り専用であり、正本を増やさない。

| 操作 | 導出条件 | 入力 | 効果 | 自律区分の初期値 |
| --- | --- | --- | --- | --- |
| `list` | `persist` があり、データソースが読取り可能 | なし（上限のみ） | なし | `unattended` |
| `read` | `persist` と、候補キーまたは主キーがある（候補キーを優先） | キー属性 | なし | `unattended` |
| `create` | `persist` があり、データソースが書込み可能で、キーが生成可能または入力可能 | キー以外の必須属性 | create | `attended` |
| `update` | `persist` とキーがある（同時更新は期待状態の比較を既定とする。仮説H1） | キー＋更新可能属性 | update | `attended` |
| `retire` | 状態属性と、廃止に対応する `capability` の効果が宣言されている | キー＋理由 | update（状態） | `attended` |

導出の細部。

- **一覧**は `read` と同じキーの昇順、既定の上限（例: 200件）で返す。検索条件・並び替え・集計は導出しない（#1640 D2の担当）。上限に達した場合は「打ち切った」ことを結果に含め、空の結果と区別する（CLI C1の `summary` と `full` の区別と同じ規律）。
- **一件参照**はキーが一意であることを要求する。主キーも候補キーも無い場合は `missing-semantics` の gap とし、行の全列一致で代用しない。
- **登録**の入力は、パターンが束ねた入力である（[2.2](#22-要求で送る項目作成と更新)）。束ねた入力がなければ、`persist` にある列のうち、キーが自動生成でないものを必須、`optional` の列を任意とする。`validation` は対象データまたは属性に結び付いているものを前提として付ける。
- **更新**は、同時更新の検出方法を要求します。PoCの仮説H1として、**期待状態の比較を既定**とします（[PoCの仮説](../workstreams/POC_HYPOTHESES_2026-11.md)）。呼出し側はキーと、読んだときの値を送り、一致した場合だけ書きます。版属性による比較は、`persist` が版を宣言したデータで期待状態の比較に加えて働きます（[2.1](#21-同時更新の守り方版を宣言したデータ)）。どちらも無い状態を「後勝ちでよい」と解釈しません。
- **廃止**は削除ではない。`data` に状態属性があり、その状態へ遷移する `capability` が `effect update` を持つ場合だけ導出する。削除は、依存する `data` が無く、かつ削除を明示した場合に限る。依存がある場合の削除は `conflict` として返す（参照整合性を暗黙に壊さない）。
- **論理削除・監査列・採番**は導出しない。#1129の効果規則で宣言する（3章）。

導出の手順（疑似コード）。順序まで決めておくと、実装と試験の期待値が一致します。

```text
for each application A:
  for each datasource alias a in A:                       # a.access: read | write | read-write
    db = database definition bound by a.target
    for each data D with a persistence entry p in db:
      if a.access == "write": gap(list, conflict); continue   # 書込み専用から読めない
      key = first candidateKey of D, else p.primaryKey
      emit list(D)                                        # unattended
      if key == null: gap(read, missing-semantics)
      else:           emit read(D)                        # unattended
      if a.access == "read": continue
      emit create(D)                                      # attended
      if key != null and concurrencyMethod(D) != null: emit update(D)
      else:                                            gap(update, missing-semantics)
      dependents = datas in any db that declare a foreign key to D,
                   plus relations whose target is D
      if dependents is not empty and lifecycle(D) == null: gap(retire, missing-semantics)
      if lifecycle(D) != null:                             emit retire(D)

sort operations by (target, kind rank)   # kind rank: list < read < create < update < retire
```

`emit` は操作面へ追加することを意味し、正本を変更しません。`gap` は理由付きで未解決へ追加します。

- キーは、業務上の識別子である候補キーを優先し、無い場合に物理の主キーを使います。どちらを使ったかを `basis` に残します（両者は同じものではないため）。
- `dependents` は `persist` の外部キーと `relation` の両方から求めます。片方だけを見ると、参照整合性の検査が抜けます。

### 2.1 同時更新の守り方：版を宣言したデータ

版は、`persist` の宣言（`version <属性>`、`persistence.Mapping.VersionAttribute`）で選ぶ。宣言したデータの版は**保存する側の持ち物**であり、呼出し側は読んだ版を `expectedVersion` で述べるだけで、次の値を決めない。宣言しないデータは、これまでどおり期待状態の比較だけで守る。

```mermaid
sequenceDiagram
  participant A as 担当者A（見出しを編集）
  participant B as 担当者B（明細を編集）
  participant S as 標準の保存
  participant D as 見出しの行（版の持ち主）
  A->>D: 読む（版3）
  B->>S: 明細の一括保存（expectedVersion=3、読んだ集合のダイジェスト）
  S->>D: 見出しの行をロックし、版3と集合を照合。集合が変わったので版を4へ
  A->>S: 見出しの更新（expectedVersion=3）
  S->>D: 版3の行だけを更新する文 → 0行
  S-->>A: conflict（Bの保存は残る）
```

| 操作 | 呼出し側が述べるもの | 比べるもの | 保存後の版 |
| --- | --- | --- | --- |
| 登録 | 版は述べない（値として送れば拒否） | — | 1 |
| 一行の更新 | `expectedVersion`（欠落・`null`・整数でない値は、書く前に拒否） | 更新と同じ文の条件で、保存済みの版 | 読んだ版＋1。送った値がすべて保存値と同じなら、書かずに完了し、版は進まない |
| 明細の一括保存（`save_collection`）：見出しの版 | 読んだ見出しの `expectedVersion`（欠落などの扱いは一行の更新と同じ）と、読んだ明細集合のダイジェスト | 見出しの行をロックしてから、保存済みの見出しの版、続けて保存済みの集合のダイジェスト。どちらかが違えば `conflict` | 集合が変わったときだけ＋1。変わらない保存・`conflict`・失敗では進まない |
| 同上：明細の行の版 | 述べなくてよい。送り返された版は保存値にならない | — | 変わった行だけ＋1、加えた行は1 |

- **同じデータを複数のDBに割り当てたとき、見るのは、その操作が書くDBの割り当てが宣言した版だけである。** ほかのDBの割り当てが版を宣言していても、契約・フォーム・APIは版を求めない。その版は、書く行のものではなく、だれも比べない。
- 版を宣言していない割り当てへの一行の更新と、版を宣言していない見出しの明細の一括保存で、版を述べた要求は、書かずに断る。受け取って比べないと、守られていると誤解したまま、ほかの人の変更を上書きする。一行の更新では、値が空文字でも文字列でなくても述べたものと扱う。明示の `null` は欠落と同じで、何も述べていないものとする。拒否の文に送られた値は入れない。
- **明細を1行ずつ書く操作（登録・更新・削除）は、見出しの版を進めない。** 進めるのは、その見出しの `save_collection` だけである。版だけを比べる見出しの更新は、読んだ後に1行ずつ変わった明細に気づかない。気づく必要があるなら、見出しの操作に `detailGuard digest` を宣言し、読んだ明細のダイジェストも比べる。1行ずつの書込みで動いて元に戻った集合は、どちらでも見分けられない。
- **版が一致しても、複数の行にまたがる規則は守れない。** 上限100の受注で、40と40の明細を2人が別々に55へ変えると、どちらの行の版も合うので両方が保存され、合計は110になる（[#9137](https://github.com/hat47x/tei-platform/issues/9137)）。合計の上限をどこで守らせるかは、#9137 で決める。
- 版にできるのは、主キーの外にある必須の `int64` 列だけである。それ以外の宣言は、書く前に拒否する。
- 「保存値と同じ」は、行の内容のダイジェストと同じ型ごとの正規形で比べる（`1.5` と `1.50`、時差の書き方だけが違う日時は同じ）。正規形にできない値や、書き方だけが違うJSONは違う値として扱い、これまでどおり書く。版の照合は先に行うので、古い版を述べた更新は、値が同じでも `conflict` になる。版を宣言しないデータの一行更新は、これまでどおり書く。
- 明細の一括保存で述べた版は、確定の記録（`receipt required`）で照らす要求の内容に含む。同じ操作IDの再送は、版を比べる前に記録済みの結果を答えるので、自分の保存で版が進んだ後の再送は `conflict` にならない。
- 一行の更新が0行だったとき、標準の書込みは「行がない」と「版が進んでいる」を区別せず `conflict` を返す。汎用保存機構の直接経路の拒否コードと削除の扱いは[汎用保存機構](../../internal/saveunit/README.md)に置く。
- 宣言した更新のHost（`DeclaredUpdateHandler`）は、断った理由を分けて答える。**どの行も、何も書かない。** 複数に当てはまる時は、上の行で答える。

  | 断る理由 | HTTP | 符号 | `conflict` | 次にすること |
  | --- | --- | --- | --- | --- |
  | ログインしていない | 401 | `HOST_REFUSED`（生成したアプリの答え） | — | ログインし直す |
  | 操作の権限がない、画面から送られた証拠（CSRF）がない | 403 | 同上 | — | 権限を確かめる。版や値の違いは知らせない |
  | 版か、送った項目の読んだ値を述べていない。読んだ値だけを述べて、その項目を送っていない | 422 | `PRECONDITION_REQUIRED` | — | 読み直して、述べる |
  | 変えられる項目が、読んだ値ごと抜けている。版が整数でない | 400 | `INVALID_COMMAND_INPUT` | — | 変えない項目も、読んだ文字列のまま両方に送る |
  | 読んだ値が、その型として読めない（数の項目に `x`） | 400 | `COMMAND_BUSINESS_DENIED` | — | 同上。入力の誤りなので `INVALID_COMMAND_INPUT` が正しいが、まだ分けていない（比べる値の読み方を直す [#9425](https://github.com/hat47x/tei-platform/pull/9425) の後） |
  | 行がない | 409 | `SAVE_EXPECTED_STATE_CONFLICT` | `missing` | 一覧から選び直す |
  | 版が違う | 409 | 同上 | `row-version` | 読み直してから、改めて決める |
  | 版は同じで、変える項目の読んだ値が違う | 409 | 同上 | `expected-state` | 同上 |

  変える項目を1つも送っていない更新は、生成したアプリが422 `NOTHING_TO_SET` で断る。

  要求には、**変えない項目も含めて、変えられる項目をすべて入れる**。Commandは、Capabilityが宣言した入力をすべて求めるためである。公開文書（`operation-api`）も、その項目と、`expected` の中の同じ項目を必須と書く。2項目のうち片方だけ読んだ値が違う時も、両方書かない。値を変えた要求をもう一度送ると、版が進んでいるので `row-version` で断る。何も変えなかった要求は、もう一度送っても `applied` になる（試行ID `X-Tei-Attempt` を付けた要求は、同じIDを二度は実行しないので、先の結果を照会で確かめる）。生成したアプリから実PostgreSQLまでを、`TestTheNormalReferenceHostStartupServesTheDeclaredUpdateFromACLIGeneratedApp` の `a refusal says why and writes nothing` が、この表から手で書いた期待値で確かめる。

  状態を変える操作が、ほかの項目も変えられる時（承認と同時に受注日を直すなど）も、その項目は同じ決まりに従う。**状態は、新しい値も読んだ値も要求に入れない。** 移る前と後の状態は宣言から決まるためで、入れた要求は400 `INVALID_REQUEST` で断る。移る前の状態でない行は、版が合っていても `expected-state` で断る。`TestTheNormalReferenceHostCommandRunsTheDeclaredTransitionFromACLIGeneratedApp` の `an approval that also changes the day` で確かめる。

  **答えは、行に何が起きたかだけを返す。書いた後の行は返さない。** 経路を宣言し、TEIのHostが受ける作成と更新は、公開文書（`operation-api`）の応答も同じ形で書く。

  | 項目 | 値 |
  | --- | --- |
  | `status`（必ずある） | `applied`＝行は、送った値になっている（すべて保存値と同じだった時は、書かずにこう答え、版は進まない）、`rejected`＝この要求では何も書いていない、`unknown`＝分からないので、行を読んでから決める |
  | `code`・`message` | 断った理由の符号と説明 |
  | `conflict` | 行が違っていた時の種類。上の表の3つと、生成元の版が違う時の `workspace-revision` |

  `unknown` は、書く前に止まった時も、書き終えた後に答えだけが失われた時も同じである。行を読むまで区別できない。

  生成したアプリを通した要求には、いつもJSONで答える。Hostへ直接送った作成は、入口で断る時（セッション、画面の証拠、操作の権限）だけ、文字だけの答えになる。文書は、この2つの形を両方載せる。相手側のサーバーが受ける操作の応答は、これまでどおりデータの項目である。実際の答えとの一致は、上の試験と `TestTheNormalHostStartServesADeclaredCreatePage` が、断る場面も含めて確かめる。

  **行をまとめて受け取る作成・更新は、宣言した経路からは呼べない。** 要求が述べるのは項目だけである。そのため、宣言したData型を受け取る入力は、対象のData自身でも別のDataでも（項目の入力と混ざっていても）値が届かない。例外は、要求が述べる項目と同じ名前の入力で、その項目の値が入る。`operation-api` は `unresolved` に、`operation-form` は `messages` に、理由 `row-input-not-in-request` と入力名を書き、`tei target` は同じ事実でアプリの生成を断る（仮決め）。警告にしないのは、生成したアプリがこの操作を一度も実行できないからである（更新は要求をすべて断る。作成は、測った合成の形（対象のDataの行3形、別のDataの行2形）ではHostが起動を断った。ほかの形で同じになるとは確かめていない）。更新で入力の結び付けを宣言している場合は、先に更新の導出が断る。経路の公開は止めず、行をまとめて書ける入口（標準の保存）も変えない。試験は `TestARowInputIsReportedAsNotSendableOnTheDeclaredRoute`、`TestARowInputIsReportedForADeclaredCreateToo`、`TestTargetRefusesAnOperationThatTakesARow`。
- 参照実行（メモリ）は版を比べられないので、版を述べた要求を拒否する。
- 振る舞いは `internal/standardadapter/declared_version_pg_test.go` が実PostgreSQLで固定する。

**未決・未対応。**

- 直接経路（`tei view -command … -postgres-store`）の実行器は明細行（`Request.Rows`）を受け取れるが、渡す入口は CLI にも Studio にもまだ無い。行には読んだ版を述べる欄が無いので、入口を作るときは、版を宣言した明細の更新・削除で版を渡す方法を先に決める。版を宣言しない明細の更新には、読んだ値を述べる欄も、欠けたときに断る判定もない。これも先に決める。

### 2.2 要求で送る項目：作成と更新

操作がどの項目を受けるかは、**画面のパターンが操作に束ねた入力**（`interaction` の `input <名前> <属性>`）で決まる。DBの列の一覧からは決めない。列には、DBの既定値やサーバーが埋めるものがあり、利用者が送っても使われないからである。**作成で見るのは、操作を動かす `record` のパターンの束ね方だけである。** Hostがそこから項目を決めるからで、経路（`http-api`）のパターンだけに書いた項目は、送れば断られる。更新が読むパターンは4.1が決める。束ねた入力がない操作だけは、[2](#2-何を導出するか)の規則どおり、保存の宣言から決める。要求の項目名は、作成でも更新でも属性の短い名前であり、操作の入力名ではない。

この節が決めるのは、要求に**何を入れるか**だけである。項目名をどの属性に結ぶか、宣言が食い違う時にどう断るかは4.1（[#9483](https://github.com/hat47x/tei-platform/pull/9483)）、作成の画面の答え方は4.2（[#9399](https://github.com/hat47x/tei-platform/pull/9399)）が決める。

```mermaid
flowchart LR
  P["パターンが束ねた入力"] --> C["操作の契約"]
  P --> H["Hostの入口"]
  C --> A["API文書"]
  C --> F["Studioのフォーム・対話"]
  D["DBの列"] -->|"束ねた入力がない時だけ"| C
```

| 要求に入れるもの | 作成 | 更新 | 規則の正本 |
| --- | --- | --- | --- |
| 束ねた項目 | 全部。空にする任意の項目も `""` で送る | キーは全部。ほかは、変える項目だけ | この節。値の書き方は[属性操作契約](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)の3.2 |
| 束ねていない項目 | 送れば断る。保存する値は、DBの既定値か効果の規則が決める | 送れば断る。どのパターンも入力を束ねていない時の例外は4.1の「まだ守れないこと」 | この節 |
| 状態遷移の遷移先 | — | 利用者は選ばない。生成したアプリは、送られれば断り、宣言した値を入れる。Hostは宣言した値だけを受ける | 遷移の宣言 |
| 読んだ時の値 `expected` | — | 変える項目ごとに1つ | 属性操作契約の3.3 |
| 読んだ版 `expectedVersion` | — | 版を宣言したデータでは必須 | [2.1](#21-同時更新の守り方版を宣言したデータ) |
| 明細の照合値 `detail_digest` | — | 明細を一緒に比べる操作では必須 | 属性操作契約の3.3 |
| モデルの版 `workspaceRevision` | — | 必須。誰が書くかは下の表 | この節 |

束ねていない必須の列にDBの既定値がなければ、作成はDBが断る。画面の項目と作成の入力がそろわない定義は、起動の時に断る（[#9399](https://github.com/hat47x/tei-platform/pull/9399)）。

**`workspaceRevision` は、行の版とは別のものである。** `expected` と `expectedVersion` は「読んだ後に**行**が変わったか」を、`workspaceRevision` は「アプリを作った後に**モデル**が変わったか」を答える。これがそろっていても、行の上書きは防げない。

| 送る先 | 誰が書くか | 欠けた時 | 古い時 |
| --- | --- | --- | --- |
| 生成したアプリ | アプリの経路。利用者が書けば400で断る | 起きない | Hostが409 `STALE_WORKSPACE_REVISION` |
| Hostへ直接 | 送る人 | 422 `WORKSPACE_REVISION_REQUIRED` | 同上 |

API文書は生成したアプリへ送る要求を書くので、`workspaceRevision` を項目に入れず、経路が付けることを説明に書く。

| 入口 | この節との差（2026-12-26） |
| --- | --- |
| Hostの作成・更新 | なし |
| 操作の契約・API文書・Studioのフォームと対話 | 更新はそろう（[#9369](https://github.com/hat47x/tei-platform/pull/9369)）。**作成は全部の列を必須と書く。** 直し方は試作済みで、#9369・#9399の後に入れる（[#1127](https://github.com/hat47x/tei-platform/issues/1127#issuecomment-8088084215)） |

この節は仮決めである。外部の利用者が、今のAPI文書の項目や型ですでに要求を送っていると分かった時は、見直す。

## 3. #1129・#1130との分担

| 関心事 | 担当 | この文書での扱い |
| --- | --- | --- |
| 書込み前の変更、連鎖更新、確定境界、確定後効果 | #1129（[業務副作用の設計](BUSINESS_EFFECT_LIFECYCLE_DESIGN_2026-10.md)） | 標準操作は「一つの対象への一回の効果」だけを持つ。採番・履歴・通知は効果規則で足す |
| 一括・夜間の実行、再開、二重起動 | #1130 | 標準操作を束ねる親の操作として宣言する。標準操作自体は一括の意味を持たない |
| 検索条件・並び替え・集計・ページ分割 | #1640（D2） | 導出しない。`out-of-scope` の gap として明示する |
| 画面の配置・部品・レスポンシブ | 実行先（UI構成キット #997） | 導出した操作を提示するだけで、配置は決めない |
| 全体の編集・投影・受理 | #1124（統合モデラー） | 操作面は読み取りビュー。編集は #1124 の受理経路を通す |

## 4. 画面への提示（Web の最初の経路）

導出した操作を、既存の五つのパターンに対応づけて提示する。**パターンの宣言を変えずに**、足りない情報を操作面から補う。

| パターン | 提示 | 補う情報 |
| --- | --- | --- |
| `browse` | 一覧 | 列（`persist` の列順）、キー順、上限、打切り表示 |
| `record` | 参照・登録・更新の三態 | 項目、必須・任意、検証、同時更新の検出 |
| `reference` | 親から子への参照リンク | 参照先の `read` 操作 |
| `header-detail` | 見出しと明細 | 明細の `list`、明細の追加・削除（宣言がある場合だけ） |
| `command` | 実行ボタン | 前提となる検証、確認要否、結果の表示 |

提示は、既存の第一Web実行先（`tools/reference-first-web-target`）の経路に載せる。新しい Web の仕組みを作らない。

### 4.1 要求の項目名・操作の入力名・書く属性を、一つに結ぶ

- 状態: **設計候補**。実装は[#9369](https://github.com/hat47x/tei-platform/pull/9369)で`main`に入った。対象は一行の更新だけで、明細の一括保存は含まない。新規作成は4.2に書く。作成では、受け口が項目名を操作の入力名に置き換えるので、二つの名前が違ってもよい。

生成した経路とHostは、要求の項目名を、そのまま操作（Capability）の入力名として渡す。項目名は属性の短い名前である。一方、入力名をどの属性に結ぶかは、Patternの`inputs`が別に宣言する。二つがずれると、利用者が変えたつもりの列とは別の列を書く。読んだときの値（`expected`）は、変えたつもりの列と比べて一致する。実際に書く列は比べないので、競合の検査では見つからない。

```mermaid
flowchart LR
  Q[要求の項目 memo] -->|短い名前| A1[属性 sales.order.memo]
  Q -->|同じ名前で渡す| I[操作の入力 memo]
  I -->|Patternの宣言| A2[書く属性]
  A1 -.->|同じでなければ、導出を拒否| A2
```

ずれは、保存のときではなく、更新を導出するときに断る。実行してから気づいても、書いた後だからである。

| 宣言の形 | 導出の答え |
| --- | --- |
| 入力名が、同じ名前の項目とは別の属性に結ばれている | 拒否。経路のPatternと、書く列を決める`record`のPatternの両方で確かめる |
| 一つの入力名が、二つの属性に結ばれている | 拒否 |
| 操作の入力が、キーにも、変えてよい項目にもない | 拒否。経路はその値を渡せない |
| 要求のキーを、操作が入力として受け取らない | 拒否。どの行かを操作へ渡せない |
| 書込みが許された属性だが、この操作は入力として受け取らない | この操作の項目から外す。それでも送られた要求は、未知の項目として断る |
| 状態遷移の行き先など、サーバーが決める値 | 操作の入力になくてよい |
| Patternが入力の結び付けを一つも宣言していない | 属性の短い名前で結ばれているものとして扱い、上と同じ検査をする。Commandも、結び付けのない入力を同じ決まりで解決する。対象のデータを受け取る入力が1つでもある操作（`input order sales.order`。項目の入力と混ざっていてもよい）は例外で、検査しない。標準の保存は行をまとめて書けるためである。この操作を宣言した経路から呼ぶと、入力が足りないとして必ず断る |

**どのPatternの宣言を読むかも、順番で選ばない。** 同じ操作を使うPatternが複数あるとき、先に見つかったものを使うと、宣言を並べ替えただけで書く列が変わる。

- 読むのは、同じアプリケーションの次の二つだけである。その操作の経路のPattern（自分のPatternがなければ、同じ操作のただ一つの`http-api`のPattern）と、対象のデータでその操作を動かす`record`のPattern。ほかのPatternの宣言で、項目を増やさない。
- 自分のPatternを持たない導出した更新で、同じ操作の`http-api`の経路が二つ以上あれば、拒否する。
- 対象のデータとその操作を持つ`record`のPatternが二つ以上あれば、拒否する。

**まだ守れないこと（#9369の時点）。**

- 経路のPatternが、操作にない入力名を結んでいても、この導出は断らない。`record`のPatternでは、Workspaceの検査が断る。

| 誤った実装 | 起きること | 落とす試験（#9369） |
| --- | --- | --- |
| 入力名だけを見て、結ばれた属性を見ない | 経路の宣言と、実際に書く列が食い違ったまま導出される | `TestDeclaredUpdateRefusesInputNameBoundToDifferentAttribute` |
| 経路のPatternだけを確かめる | 経路は正しいのに、`record`の宣言で別の列を書く | `TestDeclaredUpdateRefusesAMisboundRecordPatternBehindACorrectRoute` |
| 受け取らない項目を、項目の一覧に残す | 送った値が捨てられ、200が返る | `TestWriteScopeFieldOutsideCapabilityIsRemovedFromThisOperation`。結び付けの宣言がない時は `TestWithoutBindingsTheCapabilityStillLimitsTheRequest` と、実PostgreSQLの `a value the operation does not take is refused` と、行をまとめて受け取る操作を宣言した経路から呼ぶ `a row-taking update is refused on the declared route` |
| 最初に見つかった`record`のPatternを使う | 宣言の順で、書く列が変わる | `TestDerivedUpdateRefusesMultipleRecordPatterns` |

### 4.2 宣言した新規作成の画面（実装あり、[#9399](https://github.com/hat47x/tei-platform/pull/9399)）

`bind http-api` を宣言した作成を、1件の入力画面から保存する。人が知りたいのは「保存できたか」と「次に何をするか」なので、結果は次の4つに分けて画面に出す。分からない時に「保存していない」とは言わない。

| 画面の答え | いつ | 行 | 人が次にすること | Hostの答え |
| --- | --- | --- | --- | --- |
| 保存した | 1行の確定まで終わった | 1行増える | なし | 200 `applied` |
| 保存していない | 必須・キー・値の形が合わない | 変わらない | 項目を直して、もう一度押す | 送る前に画面で止める。または `INVALID_REQUEST`・`KEY_INCOMPLETE`・`INVALID_COMMAND_INPUT` |
| 受け付けられなかった | 対象の権限がない、対象の権限を確かめられない、同じキーの行がある、値が保存先の列に入らない（長すぎるなど） | この要求では増えない | 保存済みかを確かめてから決める | `COMMAND_UNAUTHORIZED`・`TARGET_PERMISSION_UNAVAILABLE`・`COMMAND_BUSINESS_DENIED` など |
| 分からない | 応答が届かない、確定の成否が不明、理由を特定できない失敗、**画面が知らない拒否コード**。入口で断った時（セッション切れ・合言葉の不一致・操作の権限なし）も、今はここに入る | 不明（入口で断った時、この要求では変わらない） | 送り直さず、保存済みかを確かめる | `COMMAND_EFFECT_UNKNOWN`・`COMMAND_EXECUTION_FAILED`・`TIMEOUT`、応答なし、JSONでない401・403・503 |

「受け付けられなかった」と答えるのは、書く前に断ったと分かっているコードだけである。どのコードがそうかは、[共通の分類](../../tools/reference-operation-result-display/README.md)を正本とし、画面の一覧がそれと食い違わないことを `TestTheEntryPageRefusesOnlyWhatIsAnsweredBeforeAWrite` で確かめる。後からコードが増えても、一覧に足すまでは「分からない」と答える。

「受け付けられなかった」でも保存済みかを確かめてもらうのは、接続が切れた時に、ブラウザーが同じ要求を自分で送り直すことがあるためである。1回目で保存され、2回目が「同じキーがある」と断られた場合、画面に届くのは2回目の答えだけである。

```mermaid
sequenceDiagram
  actor 人
  participant 画面
  participant 入口 as 入口（Host）
  participant DB
  人->>画面: 開く
  画面->>入口: GET（セッションを確かめる）
  入口-->>画面: 入力画面と、送信用の合言葉（CSRF）
  人->>画面: 値を入れて押す（答えが出るまで、もう一度は押せない）
  画面->>入口: POST（画面に出ている項目をすべて）
  Note over 入口: セッション・合言葉・権限 → 項目の過不足と必須 → 値（属性操作契約 §3.2）
  入口->>DB: 取引を開始
  Note over 入口,DB: 権限を取引の中でもう一度確かめる（Hostが確認を差し込んだ時）
  入口->>DB: 1行を追加して確定
  入口-->>画面: 上の表のどれか
```

**Hostのログから、運用の人が理由を追える。** 画面には理由の分類までしか出さない。ログにも、人が入れた値と、DBのエラー文は残さない。何を残すかの規則は、[第一Web実行先のREADME](../../tools/reference-first-web-target/README.md)を正本とする。

| 起きたこと | 画面の答え | ログに残ること |
| --- | --- | --- |
| 保存した、または項目・値の形が合わない | 保存した／保存していない | なし |
| 権限の規則が断った | 受け付けられなかった | 操作と、対象のデータの種類。誰が送ったかと、入れた番号は残らない |
| 権限が、保存の前か取引の中で取り消されていた | 受け付けられなかった | Hostの確認が断ったこと |
| 権限を確かめられない | 受け付けられなかった | エラーの分類 |
| 同じキーの行がある | 受け付けられなかった | 拒否コードと `SQLSTATE 23505`。どの番号かは残さない |
| 確定の成否が不明、またはDBがほかの理由で断った | 分からない | 拒否コードと、一覧にあるSQLSTATEかエラーの分類 |

ログの見出しは更新と共通の `declared update` で、作成かどうかは見出しでは分からない。

- **初期値**：属性の `value` は、「初期値」と注記して欄に入れる。人は直すことも、空にすることもできる。保存するのは、押した時に画面に出ている値である。入力画面を通らない `POST` に、初期値は補わない。欄に入れられない初期値は、入れずに注記で示す。描き方は `tei view -environment … -format html` の入力画面と同じ部品（`RenderEntryHTML`）を使う。ほかの消費者との違いは[属性操作契約](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)の §4 を正本とする。
- **値の規則**は[属性操作契約](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)の §3.2、時差のない日時の読み方と起動の設定は[第一Web実行先のREADME](../../tools/reference-first-web-target/README.md)を正本とする。ここでは繰り返さない。
- **画面の項目名は、属性名の最後の部分である。** 操作の入力名と違ってもよい。どの列に書くかは、`record` のパターンの結び付けだけで決める。入力名で送られた値は、知らない項目として断る。値を断る時も、この項目名で答える。操作の入力名では、画面のどの欄か分からないためである。
- **キーは人が入れる。** 採番はしない（§2のとおり #1129）。同じキーの行があればDBが断る。
- **空にした任意の項目**は、列の既定値ではなくNULL（文字は空文字）で保存する。人が見た空と、保存した値を変えないためである。作成の入力にない列は送らず、DBの既定値に任せる。
- **選ぶ項目は、何も選んでいない状態から始める。** 先頭の値が選ばれた状態で出すと、人が選んでいない値を保存するためである。`immutable` の項目も、作成では入力できる。
- **まだできないこと**：入力中にセッションが切れた時に、「ログインし直して、保存済みかを確かめる」と分けて伝えること、参照先を選ぶ項目がある画面（起動を止める）、明細つきの作成、保存済みかを画面から照会すること、断られた理由ごとに次の行動を分けて案内すること（[#9503](https://github.com/hat47x/tei-platform/issues/9503)）。

**生成したアプリからも、同じ画面で保存できる。** `tei target` の `-operation` に、宣言した作成を渡す。入力画面と値の検査はHostだけが持ち、生成したアプリは中継する。画面を二つ作ると、項目や初期値の扱いが食い違うためである。

```mermaid
sequenceDiagram
  actor 人
  participant 生成 as 生成したアプリ
  participant 入口 as 入口（Host）
  人->>生成: 一覧の「New」のリンクを開く
  生成->>入口: GET（資格情報は変えずに渡す）
  入口-->>人: 入力画面と合言葉（生成したアプリはそのまま返す）
  人->>生成: 押す（画面を開いた経路と同じ）
  生成->>入口: POST（1回だけ。送り直さない）
  入口-->>生成: 答え
  生成-->>人: 保存した／断った／分からない
```

- 生成したアプリは、項目名も必須も調べない。画面もHostが描くので、生成した時とHostの版が違っても、画面と検査は食い違わない。このため、更新と違って、生成した時の版は送らない。
- Hostの答えの読み方は、更新の中継と同じである。5xxと、読めない答えは「分からない」にする。対象の権限を確かめられない時（503）は、Hostに直接つないだ画面では「受け付けられなかった」、生成したアプリでは「分からない」になる。
- 書込先の指定（`-writer`）は、作成では使えない。生成の時に断る。

**正しく保存できない定義では、起動しない。** 保存してから気づいても遅く、画面を開いた人には直せないためである。

| 定義 | 起動すると起きること | 直し方 |
| --- | --- | --- |
| 画面にある項目が、作成の入力にない | 人が入れた値が失われる | 入力に足すか、画面から外す |
| 作成の入力が、画面の項目にない | 人が入れられない | 画面に足すか、入力から外す |
| 必須の属性か、キー（主キー・候補キー）の属性が作成の入力になく、列が `optional` | NULLのまま「保存した」と答える。候補キーがNULLの行は、同じ番号の検査にもかからない | 入力に足す。DBが既定値で埋める列なら `required` と宣言する |
| 参照先を選ぶ項目が画面にある | 画面で選べない | 今は使えない（上の「まだできないこと」） |
| この作成を動かす `record` のパターンが1つでない | 宣言の順で、書く列が変わる | 1つにする |
| `http-api` の経路がちょうど1つでない、または `post` でない | 保存先の経路が決まらない | 経路を1つにする |

3行目のうち必須の属性は、`tei validate` も同じ食い違いを `REQUIRED_NOT_CARRIED_BY_STORAGE` で知らせる。そちらは警告で、設計の途中を止めない。

**Studioは、この節の作成を実行しない。** 宣言が標準の作成を置き換えた操作だからである。フォームは見せるが、実行は断る。Studioが実行するのは、標準の導出のままの作成だけで、入力の決め方も違う。

| | この節の作成 | Studioのフォーム |
| --- | --- | --- |
| 尋ねる項目 | 作成の入力だけ | パターンが束ねた項目。束ねていなければ、保存する列すべて（版の列を除く） |
| 入力にない、必須かキーの属性 | 列が `optional` なら起動しない | 起きない。束ねていなくても尋ねる |
| 入力にない任意の列 | 送らない。DBの既定値（なければNULL）が入る | 束ねた項目があれば尋ねない。なければ尋ね、空ならNULL（文字は空文字）で、DBの既定値は入らない |

2行目は、必須の項目がフォームと公開文書から黙って消えないためである。**キーと列の宣言は、その作成が書くDBの割り当てだけから取る。** 同じデータを別のDBにも割り当て、そちらの主キーが違っていても、公開文書とフォームの項目は変わらない。なお通常のHostは、同じデータの割り当てが2つある定義では、作成を起動しない（`SAVE_PG_DUPLICATE_MAPPING`）。書込先を選んで起動できるのは更新だけで、作成に書込先を指定しても断る。束ねた時は `TestThePublishedCreateRequestNamesWhatTheHostTakes`、束ねていない時は `TestAStudioCreateAsksForEveryStoredItem` で確かめている。

| 誤った実装 | 起きること | 落とす試験 |
| --- | --- | --- |
| 項目名を、そのまま操作の入力名として渡す | 別の列に書くか、保存できない | `TestDeclaredCreateStoresThePageValuesThroughTheHost` |
| 断った項目を、操作の入力名で答える | 画面のどの欄か分からない | `TestDeclaredCreateStoresThePageValuesThroughTheHost`（存在しない日付の場面） |
| 選ぶ項目を、先頭の値で始める | 選んでいない値を保存する | `TestTheNormalHostStartServesADeclaredCreatePage` |
| 必須の選ぶ項目が空でも、保存へ進む | 空のまま保存する | `TestDeclaredCreateStoresThePageValuesThroughTheHost`（必須の項目が空の場面） |
| `immutable` の項目を、作成でも読取り専用にする | 必須なら1件も作れない | `TestTheNormalHostStartServesADeclaredCreatePage` |
| 生成したアプリが、入力画面を自分で作る | 項目や初期値の扱いが、Hostと食い違う | `TestTheNormalHostStartServesADeclaredCreatePage`（生成したアプリの場面。Hostと同じ場面を流す） |
| 応答がない時に「保存していない」と答える | 保存済みなのに、もう一度送る | `TestTheNormalHostStartServesADeclaredCreatePage`（実Chromeの場面） |
| 宣言した初期値を、画面に出さない | 初期値があることを人が知らないまま、空で保存する | `TestTheNormalHostStartServesADeclaredCreatePage`（初期値のまま押す場面） |
| 初期値を、送信時やHostで補う | 人が空にした項目に、値が入る。項目が欠けた要求も通る | `TestTheNormalHostStartServesADeclaredCreatePage`（初期値を空にする場面と、項目が欠けた場面） |
| 知らない拒否コードを「受け付けられなかった」と答える | 保存処理の後の失敗を、番号の重複か権限の問題だと案内する | `TestTheNormalHostStartServesADeclaredCreatePage`（実Chromeの場面） |
| DBのエラーを、そのままログに書く | 人が入れた番号がログに残る | `TestTheNormalHostStartServesADeclaredCreatePage`（同じ番号の場面） |
| 入力にない必須の属性やキーを見ずに起動する | 必須かキーの項目がNULLの行が増える | `TestADeclaredCreatePageThatWouldLoseAValueStopsTheStart` |

`TestTheNormalHostStartServesADeclaredCreatePage` は、通常の起動からHTTPと実Chromeで保存し、実PostgreSQLを別に読む。

## 5. 受入

### 5.1 正常系（P-1127-01〜03）

| 番号 | 状況 | 合格の条件 |
| --- | --- | --- |
| P-1127-01 | `order_entry` の操作面を出力する | `sales.order` に `list`・`read`・`create`・`update` が `derived` で現れ、`gaps` が空でない場合は理由が `missing-input`／`missing-semantics`／`out-of-scope` のいずれかである |
| P-1127-02 | 一覧 → 一件参照 → 更新 → 独立した読取りで観測する | 更新前の値、更新後の値、観測値が一致し、更新は `update` 操作の入力だけを使う |
| P-1127-03 | 一覧の件数が上限を超える | 打ち切ったことと総件数（取得できた場合）が結果に含まれ、空の一覧と区別できる |

### 5.2 負例（成功に丸めない）

| 番号 | 状況 | 期待する結果 |
| --- | --- | --- |
| N-1127-01 | 主キーも候補キーも無いデータ | `read` と `update` が `missing-semantics` の gap になり、操作面に現れない |
| N-1127-02 | 読み取り専用のデータソースに `record` パターンがある | `create`・`update` が `conflict` になり、受理を止める |
| N-1127-03 | 期待状態を伴わない更新要求 | 拒否し、後勝ちで上書きしない（仮説H1）。規則は下記 |
| N-1127-04 | 他データから参照されているデータの削除 | `conflict`。状態遷移による廃止だけを候補にする |
| N-1127-05 | `validation` に違反する入力 | 業務結果（拒否）として返し、実行エラーにしない（ADR-0020） |
| N-1127-06 | 意味を変更した後に、古い操作面で実行する | `OPERATION_SURFACE_STALE` で停止し、暗黙に最新の意味で実行しない。書込みの入口はまだ満たさない（下記） |

**N-1127-03 の規則。** 版を宣言していないデータの更新は、変える項目ごとに、読んだときの値を必要とする。一つでも欠けていれば書かずに断る。別の項目の値では代わりにならない。版を宣言したデータでは版が行全体を守るので、版が必須で、StudioとCLIでは項目ごとの値は任意である。生成したWeb画面のHostは、版があっても、送った項目ごとの読んだ値を必須にする（2.1）。操作フォームの `readPreconditions` はこのHostの要求に合わせ、通常の更新では版の有無にかかわらず `expected` を必須と示す（状態遷移は下記）。書込み側の判定は `operations.UnstatedReads` 一つに置き、標準アダプターと `PostgresDataExecutor`（CLIと、生成したWeb画面のHostが使う）の2つの保存が使う。Studioの入口も、保存を呼ぶ前に同じ判定を使う。

| 入口 | 読んだ値の渡し方 | 欠けているときの答え |
| --- | --- | --- |
| Studio | 画面が、変える項目ごとに「読んだときの値」を尋ね、`expected:<属性>` で送る。未入力は送らない。空の文字だったこと（文字の項目だけ）と、値がなかったこと（NULL）は、それぞれのチェックで述べる | `PRECONDITION_REQUIRED`。書込みサービスを呼ばない（7.1の7）。標準アダプター（`internal/standardadapter`）も同じ規則で断る |
| CLI（`tei view -command … -execute -postgres-store`、`tei run-plan -store-dsn`） | `tei view` は `-input expected:<属性>=値`、`tei run-plan` は `-operation-input expected:<属性>=値`（`run-plan` の `-input` は計画のキー専用）。値がなかったときは、同じ旗で `expected_null:<属性>=` | `INVALID_COMMAND_INPUT`。何も書かない（`PostgresDataExecutor`） |
| 生成したWeb画面とHostの保存入口 | 要求の `expected` | `PRECONDITION_REQUIRED`（`reference/web-composition/go-host/declared_update.go`） |

- **未入力・空の文字・NULL**：この3つを区別する。未入力は、読んだ値を述べていない。値がなかったことも、読んだ値である。空の文字とは別に扱い、保存済みの値がNULLの行だけに一致させる。生成したWeb画面のHostは、比べる値としてのNULLをまだ受け取らない。
- **行がもうないとき**：CLIと、生成したWeb画面のHostの保存は、「読んだ後に行がなくなった」という衝突（`ExpectedStateConflict` の `Missing`）として答える。Studioが使う標準アダプターは、値が変わったときと区別せず `conflict` と答える（2.1）。
- **状態遷移**：元の状態は宣言から決まり、Hostがそれを読んだ値として渡す。遷移だけなら、呼び手が述べる値はないので、`readPreconditions` の `expected` は任意と示す。遷移と一緒に変える項目には、通常の更新と同じく読んだ値が必須である。
- **CLIの予約名**：`expected_null:` は `expected:` と同じく前提の名前で、業務の入力名には使えない。値を付けた場合と、同じ属性に `expected:` も付けた場合は断る。答えのコードは入口で違い、`tei view` は `INVALID_COMMAND_INPUT`、`tei run-plan` は実行の前なので `INVALID_ARGUMENT` である。
- **守る範囲**：この規則は、操作を受ける入口が判定する。`internal/saveunit` は渡された条件を同じ文で比べる層で、条件がなくても断らない。直接呼ぶ側は、自分で読んだ値を渡す。
- **まだ守れないこと**：Studioの画面は行を読まない。「読んだときの値」は利用者が入力するので、見ずに今の値を入れた場合までは区別できない。無人の実行計画も、読んだ値を入力として受け取る。実行の直前に読み直した値を渡すと、この守りは働かない。
- **複数の段を持つ実行計画**：読んだ値は、その項目を保存する更新・削除の段だけに渡る（版は、版を宣言したデータの段だけに渡る）。どの段も比べない名前は、最初の段の前に断る。項目を短い名前で渡すと、その名前を持たないデータの段には渡らないので、完全なIDで渡す。入力どうしの食い違いも、どれか一つの段にあれば最初の段の前に断り、どの段も実行せず、実行記録も書かない（`command.CheckInputConflict`。`-execute` のない事前確認も同じ）。食い違いとは、一つの段で同じ項目に値とNULLの両方、または違う値を述べること（短い名前と完全なIDで分けて書いた場合を含む）、違う版か版の二重の指定、版の項目へのNULL、整数で持つ版に整数でない値、値を付けた `expected_null:`、項目名のない `expected:`／`expected_null:`、予約名を業務の入力名として宣言した段にその名前を渡すことである。同じ名前を2回渡した場合も、旗を読むときに断る。再開で済んだ段の値どうしが食い違う場合も断る。短い名前と `expected_version` は、当てはまるすべての段で共有する意図的な書き方で、それだけでは断らない。段ごとに違う版を渡すときは `expected:<版の項目の完全なID>` を使う。読んだ値が足りないこと、値の型が合わないこと、DBの今の値と違うことは、その段に来るまで断らず、前の段の書込みは残る。足りないことを先に断らないのは、再開では済んだ段の値が要らないためである。同じ行を2つの段で変える計画は、前の段が版か、読んだ値を述べた項目を変えると、後の段が競合になる。

**N-1127-06 の現状（2026-12-26 コード確認）。** Studioの書込み要求は、画面がどのモデルから作られたかを運ばない。入口が比べるのは、要求を受けたときに読んだモデルと、書込みサービスのモデルである（7.1の2）。モデルとサービスを両方とも新しくした後に、開いたままの古い画面から同じ操作IDで送ると、この比較は一致する。直すときの最小の反例は「古い画面で読む → モデルとサービスを新しくする → 古い画面から送る → 書込みサービスの呼出しが0回」である。

### 5.3 検証コマンド

```sh
go test ./internal/operations -run 'OperationSurface' -count=1
go run ./cmd/tei operation surface -workspace reference/workspace -application order_entry
go run ./cmd/tei validate -workspace reference/standard-crud/workspace
go run ./cmd/tei scenario -workspace reference/workspace -scenario reference/driver-scenarios/order-entry-derived-crud.json
```

## 6. 作業分解

| # | 作業 | 変更する場所 | 完了条件 | 規模 |
| --- | --- | --- | --- | --- |
| W1 | 操作面の型と導出の骨格 | `internal/operations/surface.go`、`surface_test.go`（新規） | `data`・`persist`・キーから `list`／`read` が決定的に導出され、順序が安定する単体試験 | M |
| W2 | ギャップと衝突の分類 | 同上 | `missing-input`／`missing-semantics`／`conflict`／`out-of-scope` を返し、空の成功にしない試験 | S |
| W3 | 登録・更新・廃止の導出条件 | 同上 | 版属性あり／なし、読み取り専用、依存ありの四つの負例が期待どおりの分類になる | M |
| W4 | 入力項目と検証の結び付け | `internal/operations/surface.go`、`internal/validation/application_pattern.go`（参照のみ） | `validation` が対象データ・属性に結び付く場合だけ前提に付き、結び付かない場合は gap になる | S |
| W5 | CLI と出力契約 | `cmd/tei/cli_surface.go`（新規）、`cli_contract.go`、`cli_result.go` | `tei commands` に現れ、`schemaVersion` と失敗時のエンベロープが既存の形式に揃う | M |
| W6 | 受入用の負例作業領域 | `reference/standard-crud/workspace/`（新規） | 5.2 の N-01〜N-05 を一つの作業領域で再現でき、`validate` の診断コードが固定される | S |
| W7 | 一覧 → 参照 → 登録 → 更新の縦切り（[#2485](https://github.com/hat47x/tei-platform/issues/2485)） | `internal/driver/bound_write_test.go`、`reference/standard-crud/` | 束縛ありの create・update が能力呼出しを通り、独立した観測で結果を確かめられる。Scenario の語彙追加は別の判断 | M |
| W8 | 第一Web実行先への提示 | **Studioのserver mode**（`cmd/tei-studio -tags server`。`tools/reference-first-web-target/` は独自のscenario経路を持ち導出実行経路には載っていない—2026-12-10調査） | save_collectionがWeb（実Chromium＋HTTP）経由でも同じ結果になることを実測（下記の実測節）。表示の忠実度は判定しない | M |

W1〜W4 は独立して進められる。W5 は W1〜W4 の後、W6 は W3 と並行、W7 は W3・W5 の後、W8 は W7 の後。

**実装状況（2026-11-01）。** W1・W2 に加え、W3（`create`・`update`・`retire` の導出）と W4（検証の結び付け）、W6（負例の作業領域）を追加しました。

- `create` は、書込み可能な別名・保存の対応・識別キーがある場合に導出し、入力（保存列の順）、前提（アプリケーションが宣言した検証のうち、そのデータの属性に付くもの）、効果（`create:<data>`）、自律区分（`attended`）を付けます。
- `update` は、仮説H1に従い、期待状態の比較（`concurrency: expected-state`）を付けて導出します。版属性による比較はこの時点では無く、後で足しました（[2.1](#21-同時更新の守り方版を宣言したデータ)）。
- `retire` は、そのデータへの更新の意図（`effect update`）があるのにライフサイクルの宣言が無い場合に、`missing-input` の未解決として返します。意図が無ければ何も返しません。
- 同じ保存先へ複数の別名から届く場合、操作と未解決を重複させません。

`go test ./internal/operations -run Surface` が通り、参照用作業領域 `order_entry` では `list`・`read`・`create`・`update` が出ます。書き込みは、同じ効果を宣言した能力への `binding` として実行へ渡します（[PoCの仮説](../workstreams/POC_HYPOTHESES_2026-11.md) H4）。負例の作業領域では `sales.order.register`（create）と `sales.order.cancel`（update）を実現へ解決して実行し、期待状態の不一致が `outcome conflict` の業務結果として返り、行が変わらないことを合成の保存領域で確かめました。実DB・並行トランザクションの競合は、その後の実測で埋まった。internal/standardadapter/concurrent_cas_pg_test.go が、実PostgreSQL 17.12で同じ期待状態を持つ2つの書込みを**真に同時**に発行し、PostgreSQLの行ロックで1件だけ updated・他方は conflict になり、行が勝者の値で終わることを独立読取で確かめた（2026-12-09。どちらのwriterが勝つかは実行順序に依存するため、断言は結果の組と最終行に対して行う）。負例の作業領域は [`reference/standard-crud/`](../../reference/standard-crud/README.md) にあり、識別キーの欠落・ライフサイクルの欠落・書込み専用の別名を固定しています。W5（CLI）は未着手です。W7（Scenario）・W8（Web）のうちWeb側は、**Studioのserver mode（\-tags server\）が第一Web実行先として動く**ことを実測した（2026-12-10。下記の実測節を参照）。

### save_collectionの実行経路の実測（2026-12-10）

`CollectionAdapter`（digestガード）と READ半分の入口 `StoredDerivedDigest`、
rendererのdigest自動取得を統合したうえで、実Chromium＋実PostgreSQL 17.12で
`roster.save_collection.school.course` の実行を測った。測定の中で4つの接続不良
が判明し、修正した（PR #8315）。

- **digest入力欄の自動設定**： rendererが業務キー入力を引き金に `StoredDerivedDigest`
  を呼び、digest入力欄へ64文字のdigestを自動設定する。取得できない場合は理由コード
  （`DIGEST_UNSERVICEABLE` など）を入力欄に表示する。呼び出し側が digest を手で
  計算する必要はない。
- **明細集合の正型入力**： Bridge/入口の inputs を `map[string]any` へ広げた。
  明細集合はJSON配列であり、文字列へ再封入するとモデルが宣言した集合がtextに落ちる。
- **契約の名指すキー**： adapterは明細集合を、契約が detail-set フィールドに
  名指すキー（relation ID＝属性ID、`school.course.enrollments`）で読む。
  短名（`enrollments`）はフォールバックである。
- **方言対応のプレースホルダ**： statementは `Dialect` が宣言する形式
  （PostgreSQL `$1`、SQLite `?`）で出す。SQLite形式の `?` をPostgreSQLへ送ると
  SQLSTATE 42601 で実行時に落ちる（組立て時ではなく実行時に落ちるのが厄介）。

明細Dataの解決は **capabilityのinput宣言から**読む。親のDataが複数のrelationを
持つ場合（fixtureのCourseはenrollmentsとroster）、input宣言
（`input enrollment school.enrollment`）があいまいさを解消する。FK属性は
親側relationのkey対応、無ければ逆relation（Enrollment側の
`relation course ... key school.enrollment.course_id -> school.course.course_id`）、
それも無ければ親主キーと同名のdetail列、の順で宣言から読む。

**実測の結果**（使い捨てDB。receipt requiredを理由つき拒否する経路と、receiptを
除いた実験コピーでの完了経路の両方）：

| 手順 | 実測 |
| --- | --- |
| 結線済み `save_all`（receipt required）での実行 | **理由つき拒否**（「確定結果の記録の保存先を宣言するpersistence mappingが無い」）。効果は不明として表示される。これは正しい振る舞い |
| receiptを除いた実験コピーで実行 | 業務キー `1` の入力で digest入力欄に **64文字のdigestが自動設定** され、実行で **結果DOM `saved（binding: school.enrollment.save_all）`** |
| 独立読取（第2接続） | seed行(10)は消滅し、**呼び出し側の置換集合だけが格納**（`enrollment=11 student=501 grade=90.0 status=active`） |

**W8（第一Web実行先）の調査結果**： `tools/reference-first-web-target` は
`standardadapter` をimportせず、独自のscenario書込み経路（`order_submit_postgres.go`
等）を持つ。導出実行経路（ExecuteDerivedOperation → standardadapter）はそこには
載っていない。一方、**Studioのserver mode（`-tags server`、HTTP/WebSocket）は
実Chromiumから `ExecuteDerivedOperation` と `StoredDerivedDigest` を経由して
導出書込みを実行しており、上記の実測はまさにWeb経由で行われた**。第一Web実行先は
Studioのserver modeが担っている。P-1127-02 の「Web 経由でも同じ結果になる」は、
save_collection については上の表で満たされている。reference-first-web-target の
scenario経路を導出実行経路へ載せるかは別の判断（Owner判断）として残す。
### W5とW7の間に残る隙間（2026-12-05 実測）

W7 の「束縛ありの create・update が能力呼出しを通る」は `internal/driver/bound_write_test.go` で成立しており、実 PostgreSQL の縦検証も `internal/driver/standard_crud_pg_roundtrip_test.go` にある。**しかし、導出した操作を外から実行する入口は無い。** 私は次を実測して、阻害要因が1点に絞られることを確認した。

| 事実 | 確認方法 |
| --- | --- |
| `driver.Resolver.InvokeCapability(ctx, applicationID, capabilityID, adapters, input)` は `patternID` を要求しない | `internal/driver/invocation.go` の署名 |
| 結線を持つ作業領域が実在する（create 3・update 3・save_collection 3 の9件） | `tei operations -workspace reference/model-driven-pattern/workspace` |
| CLI に、導出書込みを単発で実行する入口が無い | `tei commands`。`run-plan` は「no operation runs」と明記。`-execute`／`-store-dsn` の旗は #1130 の無人実行（計画ベース・Pattern経由）のためのもので、導出操作の単発実行とは別の経路。この表を最初に測った時点（2026-12-05）の件数は44、その後の変更で増えている |
| Studio の `studiohost.ReadOnly` は実行 Adapter を保持しない | `readonly.go` の構造。Inspector は読取り専用 |
| **本番の `capabilityinvoke.Adapter` 実装が無い** | `ResolveAdapter` の定義9件を列挙。すべてテスト用か、特定の binding に固定した参照ツール内（`tools/reference-order-entry-persistence` の `submitAdapter` 等） |

`BindingAdapterResolver` は「どの binding をどの実装で動かすか」を Host が決める境界であり、Driver も `realization` も既定実装を持たない。したがって**阻害要因は「任意の導出書込みに応える汎用 Adapter が1つも無い」ことである**。`ExecuteCommand` を拡張しても、Adapter が無ければ書込みは実行できない。

**次のコード変更（Owner判断が要る点）。** この隙間を埋めるには、次のどれを選ぶかを決める必要がある。

1. **汎用 Adapter を1つ実装する。** binding が宣言した `custom go` の identity から、保存先（persistence mapping）と効果（create/update/delete）を読み、SQL を組み立てて実行する。`internal/driver` に置くと Driver が SQL を知ることになるため、`internal/realization` 側の新しい境界が候補になる。
2. **Host ごとに Adapter を注入する。** 各運用環境が自前の Adapter を供給し、Studio は Host が選んだ Adapter だけを使う。汎用実装を作らない代わりに、Studio から導出書込みを実行するには各 Host の実装が要る。
3. **書込みを実行しないまま、未結線を表示し続ける。** 現状の Studio 表示（`binding` が空なら「未結線」）を維持し、実行は CLI の別経路に任せる。

いずれも**この文書の停止条件**（操作面を実行可否の判定に使わない・`update` の `concurrency` を落とさない）を守れる。判断は #1127 の Owner が行い、本節はその材料として実測値を残す。**私は採用を決めていない。**

**実ブラウザー計測での追加実測（2026-12-07）。** 業務キーの入力欄をrendererの実行UIへ足した後、update を実Chromiumから実行すると、Host合成が語彙を設定していないため次の拒否で止まることを実測した。

```
capability school.student.save does not declare outcome "updated";
its declared outcomes are conflict, saved (set Outcomes on this adapter or fix the declaration)
```

これはAdapterの宣言照合が**正しく働いている**証拠である（宣言外の語で書いたふりをしない）。したがって、update実行の残りの阻害要因は1点に絞られた。**Host合成（`-write-dsn`）が契約の語を設定していない**ことである。選べる道と意味は次のとおりで、判断は #1127 の Owner のもの。**私は採用を決めていない。**
**複数mappingの作業領域は、語彙の前に契約導出が拒む（2026-12-09 実測）。** `reference/standard-crud/workspace` の update（`ledger.update.sales.order` → `sales.order.cancel`、宣言語は `cancelled`/`conflict`）を実行経路に載せようとして、語彙に届く前に次の拒否を実測した。

```
data sales.order has more than one persistence mapping, so no contract can choose one
```

この作業領域は負例を固定するために `sales-core`（読書き）と `sales-archive`（書込み専用）の2つの保存先を持ち、`sales.order` に2つの persistence mapping がある。契約導出はあいまいさを選ばない（`operation_contract.go` の複数mapping拒否）ので、**操作面は出ても契約が出ず、実行UIは動かない**。実Chromiumで formパネルを開くと `OPERATION_NOT_DERIVED` が返ることを実測した。

したがって、語彙導出の一般性を実測できるのは**単一mappingの作業領域だけ**である（`reference/model-driven-pattern/workspace` の `roster` がそれ）。複数mappingの作業領域で導出書込みを実行可能にするには、**別名を指定して契約を選ぶ**仕組みが要る。これは「どの保存先に書くか」を意味として決める判断であり、#1127 の Owner のものである。**私は採用を決めていない。**
**実験の結果（2026-12-08、選択肢1を実装して実測）。** 業務キーの入力欄を足した renderer（#7563）と、宣言から語彙を導出する合成（規則: 拒否語は create なら `duplicate`・update なら `conflict`、成功語は宣言順で最初の非拒否語）で、update を実Chromium＋実PostgreSQL 17.12 で実行した。

| 手順 | 実測 |
| --- | --- |
| `roster.update.school.student` を `student_id=1`・`status=active` で実行 | 結果DOMに **`結果: saved（binding: school.student.save）`** |
| 独立読取 | `full_name=Ada Lovelace status=active` — **status列だけが pending→active**、full_name は無傷 |

**選択肢1は実在Fixtureに対して動いた。** ただし採用は未決のままである。位置規則（宣言順の最初の非拒否語を成功語とする）が業務として正しいかは Owner の判断であり、この実験は「動くこと」を示しただけで、意味の正しさを述べていない。過程で renderer の閉じた語彙リストが宣言語（`saved`）を拒否する逆説も見つけ、語の形だけを検査する形へ直した（宣言語の照合は capabilityinvoke が既に担う）。

1. **Host合成が、bindingが指すCapabilityの宣言から成功語を読んで設定する。** 汎用で、Workspaceを変えても動く。ただし「成功語が1つ」を仮定する規則（例: `conflict` 以外の最初の語）を導入することになる。宣言だけではどれが成功語かは読めない（`saved` も `cancelled` も宣言に書かれた語で、意味はOwnerのもの）。
2. **Host合成が、起動時に語彙を引数で受ける。** 意味の判断をHostの運用者に残す。Workspaceごとに設定が要る。
3. **Adapterを、能力IDごとの語彙で設定できる形に広げる。** 1と2の中間。合成は既定を持ち、運用が上書きする。

### 選択肢1の実装状況（2026-12-05 実測）

Owner 判断を待たずに確かめられる部分から着手し、**汎用 Adapter を実装した**。ただし実測の結果、**結末の語彙が契約ごとに違う**という、実装だけでは閉じない問題が出た。以下は「実装が適合しているか」の記録であり、**意味受理ではない**。

| 実装 | 状態 | 根拠 |
| --- | --- | --- |
| `internal/standardadapter`（汎用 Adapter） | **動く** | `go test ./internal/standardadapter`。create/update を実DBへ1行書く |
| Driver 連鎖からの到達 | **動く** | `chain_test.go`。`InvokeCapability` → Adapter |
| Studio の Host 入口 `ExecuteDerivedOperation` | **動く** | `internal/studiohost/derived_operation_run_test.go` |
| 実 PostgreSQL での create/duplicate/期待状態CAS | **動く** | `postgres_test.go`（17.12、日本語ロケール） |
| Studio 入口 → 実 PostgreSQL の縦 | **動く** | `internal/studiohost/end_to_end_postgres_test.go` |
| Studio の `-write-dsn` 合成 | **動く**（起動まで実測） | `cmd/tei-studio/write_composition.go` |
| Studio の Wails Bridge メソッド | **動く** | `ExecuteDerivedOperation`。#7122 で統合済み。露出分類と件数（20→21メソッド）の4検査を追随させた |
| 画面（renderer）からの実行 | **動く** | `main.js` が実行UI（業務キー＋範囲内の入力欄と実行ボタン）を出し、`planDerivedRun` で業務拒否と失敗を区別して表示する（#7270・#7563）。実Chromiumでの実行→実PostgreSQLへのINSERT→独立読取を実測（#7357・#7801） |
| `save_collection` の実行（digestガード） | **動く**（Host側。`CollectionAdapter` が digest を照合し、明細集合を1トランザクションに置き換える。`receipt` は記録先のstorage判断待ちで理由つき拒否。rendererはdigest入力と明細textareaを出す） | `collection.go`＋`collection_test.go`（3件）。「digestの定義」はOwner判断として記録 |

**語彙の問題（実測）。** Adapter は結末の語を既定値（`created`/`updated`/`conflict`/`duplicate`）で持ち、Host が上書きできる。しかし実在の契約は語が揃っていない。

| 作業領域 | 能力 | 宣言された語 | Adapter 既定で足りるか |
| --- | --- | --- | --- |
| `reference/standard-crud` | `sales.order.register` | `created` / `duplicate` | 足りる |
| `reference/standard-crud` | `sales.order.cancel` | **`cancelled`** / `conflict` | **足りない**（既定は `updated`） |
| `reference/model-driven-pattern` | `school.student.register` | `created` / `duplicate` | 足りる |
| `reference/model-driven-pattern` | `school.student.save` | **`saved`** / `conflict` | **足りない**（既定は `updated`） |
| `reference/model-driven-pattern` | `school.enrollment.save_all` | `saved` / `conflict` | 実装対象外（`detailGuard`/`receipt`） |

Adapter は**宣言外の語を拒否する**（黙って別の語を返さない）ので、既定のままでは2つの作業領域の update が実行できない。実行には Host が語彙を設定する必要がある。**語彙を宣言から選ぶ実装は、実験として実装済みで実在Fixtureに対して動いた**（#7801。規則: 拒否語は create なら duplicate・update なら conflict、成功語は宣言順で最初の非拒否語）。ただし**採用は未決**である——位置規則が業務として正しいかは Owner の判断であり、saved と cancelled のどちらも業務的には正しいため「単一の正解語」は無い。

**束縛の実測値。** `reference/model-driven-pattern/workspace` の導出は75操作で、うち結線ありは**9件**（create 3・update 3・save_collection 3、対象は `school.student` と `school.course`）。残る**30件の create/update は未結線**である。したがって「全書込みが未結線」ではなく、**結線済み9件・未結線30件**が現状の正確な記述である。
### 結線済み9件のうち、契約が実行を許すのは4件（2026-12-05 実測）

選択肢1（汎用 Adapter）を実装した後で測った結果、**「結線されている」と「実行できる」は別**であることが分かった。`reference/model-driven-pattern/workspace` の結線済み9件を、契約が実行を許すかで分類した。

| 操作 | 種別 | 実行 | 阻害する宣言 |
| --- | --- | --- | --- |
| `roster.create.school.student` | create | **可** | — |
| `courses.create.school.student` | create | **可** | — |
| `enrollments.create.school.student` | create | **可** | — |
| `roster.update.school.student` | update | **可**（範囲は `school.student.status` のみ） | — |
| `courses.update.school.student` | update | **不可** | `updateScope.derived=false`（対象 Datasource の必須 Contract が、mapping が保存する書込み可能属性を宣言していない） |
| `enrollments.update.school.student` | update | **不可** | 同上 |
| `courses.save_collection.school.course` | save_collection | **不可** | `detailGuard digest` と `receipt required`（明細集合のダイジェスト照合と操作ID／確定結果の記録を要求） |
| `enrollments.save_collection.school.course` | save_collection | **不可** | 同上 |
| `roster.save_collection.school.course` | save_collection | **不可** | 同上 |

**したがって「全書込みが未結線」は現状の正確な記述ではない。** 正確には、結線済み9件のうち**4件が契約どおり実行でき、5件はモデル側の宣言が足りないため実行できない**。

### 実行できない5件を実行可能にするには、モデルの変更が要る

これは実装の不足ではなく、**モデルが宣言していないことを実装が勝手に補わない**という正しい振る舞いの結果である。実行可能にする選択肢は、いずれも**モデル（`*.tei`）の変更**を含む。

| 対象 | 必要な宣言 | 意味 |
| --- | --- | --- |
| `courses`／`enrollments` の update | 対象 Datasource の必須 Contract に `write <属性>` を足す（例: `school_core.student` に `write school.student.status` を追加、または新 Contract） | このアプリケーションがその属性を変更してよい、と Owner が宣言する |
| 3件の save_collection | binding 側に明細ダイジェスト照合と操作ID／確定結果の記録を実装する | `detailGuard digest`／`receipt required` を満たす binding を用意する |

**私はどちらも決めていない。** 1つ目は「そのアプリケーションがその属性を変更してよいか」という**意味の判断**であり、2つ目は「明細保存の保証をどう実装するか」という**実装方式の判断**である。どちらも #1127 の Owner のもので、実装の都合で決めてはならない。

**この節が示す実務的な結論。** 導出UIを「操作できる」段階へ持っていくには、実装だけでは足りない。**モデルに書込みの宣言を足す作業が、対象ごとに必ず1回発生する。** その作業を誰がどの単位で行うか（Owner が手で足すか、導出が候補を提示するか）が、次の設計判断になる。

## 7. 停止条件

- 操作面を実行の可否判定に使い始めた場合は停止する（操作面の設計の15章が未決のため）。
- 導出した `update` から `concurrency` を落とした場合は停止する。
- 削除を、依存関係の検査なしに提供した場合は停止する。
- 画面の項目・配置を、操作面の外（実行先の設定）へ意味として持ち込んだ場合は停止する。

### 7.1 操作面と実行可否の境界（2026-12-13・#8365）

操作面（`operations.DeriveOperationSurface`）は、**表示と識別**にだけ使う。具体的には、呼び手が名指した operation ID から、その操作の種別・binding・origin を解決するために読む。これは「この画面に何が出ていたか」を実行側でも同じ identity にするための読みであり、権限判断ではない。

実行可否は操作面以外が決める。Studioの実行入口（`internal/studiohost/derived_operation_run.go`）は次の順に確かめ、最初に合わないところで止まる。1〜8で止まった要求は、実行サービスへ届かない。

| 順 | 確かめること | 合わないときの答え |
| --- | --- | --- |
| 1 | 許可されたWorkspaceか、書込みサービスが合成されているか、IDが空でないか、Workspaceを読めるか | 入口の拒否、`EXECUTION_UNSERVICEABLE`、`INVALID_ARGUMENT`、読込みの失敗 |
| 2 | 要求を受けて読んだモデルと、書込みサービスを合成したモデルが同じか（サービスが合成元のモデルを示す場合）。画面が古いかどうかは分からない（5.2のN-1127-06） | `EXECUTION_WORLD_MISMATCH` |
| 3 | 導出された書込み操作で、実行先が結線されているか | `OPERATION_NOT_DERIVED`、`OPERATION_NOT_WRITE`、`OPERATION_UNBOUND` |
| 4 | 登録：入力を照合するフォームを導出できるか | `OPERATION_NOT_DERIVED` |
| 5 | 登録：入力が操作のフォームに合うか。`expectedVersion` のように登録が受け取らない入力も断る。明細集合を持つ登録は、ここでは照合しない。値の規則は[属性操作契約](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)の3.2 | `INVALID_COMMAND_INPUT` |
| 6 | 更新・明細の一括保存：版の宣言があれば、文字列の版が整数として読めるか。宣言がなければ、版を述べていないか（`null` は述べていないと扱う） | `INVALID_ARGUMENT` |
| 7 | 更新：版の宣言がない場合、変える項目ごとに読んだ値があるか（5.2のN-1127-03） | `PRECONDITION_REQUIRED` |
| 8 | 更新：必須の項目を、値から空かNULLにしていないか。読んだ値も述べ、それが送った値と同じ空（空の文字どうし、またはNULLどうし）なら通す | `INVALID_COMMAND_INPUT` |
| 9 | 書込み側：更新の可否、値、前提と版、効果・ガード。書く値の規則は[属性操作契約](ATTRIBUTE_OPERATION_CONTRACT_2026-12.md)の3.2、比べる値と調べる順は3.3 | 業務結果（`conflict` など）、または失敗 |

行6と行7の「版の宣言」は、その操作が書く割り当ての宣言だけを見る（2.1）。

1の「書込みサービスが合成されているか」には、まだ決めていない点がある。Workspaceごとにサービスを組み立てるHostが、あるWorkspaceに書込みサービスを渡さなかったとき、Host全体の書込みサービスがあれば、入口はそれを使う。「このWorkspaceは読取り専用」と「設定していないので全体のものを使う」を区別できない。`TestAReadOnlyRootRefusesItsOwnWrites` は、Host全体の書込みサービスがない構成だけを見ている。区別を加えるなら、全体の書込みサービスもある構成の負例と、正しく許可される対照を足す。

4・5は登録だけを見て、6〜8は登録を見ないので、4・5と6〜8の順を入れ替えても結果は変わらない。9で失敗した場合、入口は書き込まれたかを判断できないので、結果不明として返す。実行可否にはGrantの判断も要るが、この経路にはまだ無い（2026-12-26 コード確認）。**digest の取得に成功したことや `usable` の表示は、実行権限ではない。** 読取り専用の投影は書込み入口では `OPERATION_NOT_WRITE` として拒否し、これは「操作面が read と分類した」事実の反映であって、read に書込み許可を与える判断ではない。

この境界は、入口の試験 `internal/studiohost/derived_operation_run_test.go` が固定する。Surface が出さなかった operation は `OPERATION_NOT_DERIVED`、read は `OPERATION_NOT_WRITE`、binding 未解決の write は `OPERATION_UNBOUND` として理由を区別し、いずれも実行サービスへ到達しないことを確かめる。refactor はこの記録の上で再判断し、本Issueでは行わない。

## 8. 効果と撤回

- 効果: データ定義から、一覧・参照・登録・更新までの最短経路が、画面の実装なしに成立する。初回の業務モデル変更（#1161）と First Value UX（#1168）の測定で使える土台になる。
- 観測: データ定義から最初の一覧表示までの手作業の数、導出された操作のうち実際に使えた割合、gap の理由の分布。
- 撤回: 参照作業領域で `missing-semantics` が支配的で、操作面が「宣言が足りない」以外を出さない場合は、CRUDの導出を取りやめ、`browse`／`record` の宣言に項目を持たせる案（#1124の編集機能側）へ戻す。

## 9. Owner判断が要る点

1. 標準操作の `update` に、版属性の宣言を必須にするか（本稿の案）、それとも既定で期待状態の比較を使うか。前者は意味の追加、後者は実行コストの増加を招く。現在の実装は、版を宣言したデータでだけ版を必須にする（[2.1](#21-同時更新の守り方版を宣言したデータ)）。すべてのデータに宣言を求めるかは未決のまま。
2. `retire` を標準操作に含めるか、それとも #1129 の効果規則だけに任せるか。
3. 一覧の既定上限（200件）を、製品の既定値として固定してよいか。

> **後続 main による状態更新(2026-12-07)**: 本文が名指す次の Go ソースパスは、本文を書いた後に削除または改名され、現在の main には存在しない。本文の主張は書いた時点の事実として残す。読者がこれらのファイルを開こうとしても見つからない。
>

> - `cmd/tei/cli_surface.go`

<!-- STALE-CITATION-NOTE-2026-12-07 -->