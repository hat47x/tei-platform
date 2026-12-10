# 宣言的機構の本番接続の棚卸し 2026-12-08

- Status: **実測。** 宣言的機構を持つパッケージを対象に、本番経路からの到達性と呼出し元を数えた。
- 対象: `internal/hook`・`internal/execution`・`internal/decisiontable`・`internal/directexecution`・`internal/effectlog`・`internal/executionobservation`・`internal/validation`

## 節の索引

各節はこの文書の一番上の見出しです。

- [1. なぜこれを測るか](#1-なぜこれを測るか)
- [2. 数え方（誤りやすい点）](#2-数え方誤りやすい点)
- [3. パッケージの到達性](#3-パッケージの到達性)
- [4. 新しく分かったこと（未記録だったもの）](#4-新しく分かったこと未記録だったもの)
- [5. 既に記録されていたこと（本稿の新発見ではない）](#5-既に記録されていたこと本稿の新発見ではない)
- [6. 欄の側から見た同じ問い：宣言されるが判定に使われない欄](#6-欄の側から見た同じ問い宣言されるが判定に使われない欄)
- [7. 全パッケージへ広げた測定（2026-12-08 追記、2026-12-09 再測定）](#7-全パッケージへ広げた測定2026-12-08-追記2026-12-09-再測定)
- [8. 仕様書の散文と、配線の実測（2026-12-08 追記、2026-12-09 再測定）](#8-仕様書の散文と配線の実測2026-12-08-追記2026-12-09-再測定)
- [9. 試験専用の28件を四つに分けた（2026-12-09 追記）](#9-試験専用の28件を四つに分けた2026-12-09-追記)
- [10. 欄を型で追う解析は、この環境では成立しなかった（2026-12-09 追記）](#10-欄を型で追う解析はこの環境では成立しなかった2026-12-09-追記)
- [11. 未接続の7関数は、設計文書でどう書かれているか（2026-12-09 追記）](#11-未接続の7関数は設計文書でどう書かれているか2026-12-09-追記)
- [12. 「呼出し元0件」は、配線が入っても0件のままである（2026-12-09 追記）](#12-呼出し元0件は配線が入っても0件のままである2026-12-09-追記)
- [13. 入口の集合を数える方法を実装した（2026-12-09 追記）](#13-入口の集合を数える方法を実装した2026-12-09-追記)
- [14. 二つの方法を併用して再検証した（2026-12-09、main `924c009d3` 時点）](#14-二つの方法を併用して再検証した2026-12-09main-924c009d3-時点)
- [15. この文書が主張しないこと](#15-この文書が主張しないこと)

## 1. なぜこれを測るか

TEI は「宣言を書けば機構が動く」形を採る。**だが機構が実装されていても本番経路に接続されていなければ、宣言は何も動かさない。** この差は、コードを読むだけでは見えない——関数が在ることは、その関数が呼ばれることを意味しない。

既に個別には記録されている（`HOOK_OUTCOME_AND_STEP_SKIP_DECLARATION_BOUNDARY_2026-12.md` が `execution.RulePreconditions` の本番呼出し元0件を、`RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md` が `RunSequence` の未接続を書いている）。**本稿はそれを体系にし、未記録のものを名指す。**

### 現在地の一覧（要約・2026-12-09、main `3d6bb44a8` 時点。2026-12-10 再測定・変化なし）

**再測定（2026-12-10、main `9cc4f318a`）: 17機構の状態は前回と同じである**——到達8件・未接続9件のどれも動いていない（呼出しグラフの試験 `TestTheCallGraphReachesTheWiredMechanisms` と `TestTheCallGraphDoesNotReachTheKnownUnwiredFunctions` が通ること、および全件の再測定で確認。59コミットの進行のあとも変化なし）。**機構の追加・削除が在った場合はこの表と、検査で落ちる固定 Expected の両方を更新する。**

本稿の全体を通して測った結果を、読む順序なしで一つの表に収める。**「到達」は `cmd/` から始まる呼出しの連鎖で確かめたもの、「未接続」は名前測定と呼出しグラフの両方が「呼ばれない」と言ったもの**（§13 の併用規則）。**「到達」は「動かした」ではない**——`-execute` を実行して効果を観測したわけではない。

| 機構 | 状態 | 根拠節 |
| --- | --- | --- |
| `execution.RunPlanBound`（実行そのもの） | **到達**（`-execute` → `RunPlanThroughCommands` から非修飾で） | §12 |
| `execution.RunPlanThroughCommands` | 到達（`cmd/tei/cli_run_plan.go`） | §12 |
| `execution.PreflightRun`・`MappedRowReader` | 到達 | §8.2 |
| 前提条件 `CombinePreconditions`・`PeriodPreconditions`・`EffectPreconditions` | 到達（CLI が渡すのはこの三つ） | §14.3 |
| **前提条件 `RulePreconditions`・`PermissionPreconditions`** | **未接続**（無人実行の停止条件に効かない） | §14.3 |
| `execution.GrantsFromEnvironment`（付与の取得） | 到達 | §14.3 |
| **`execution.RequirementsFromCatalog`・`RequirementsFromWorld`** | **未接続**（使用例に並ぶ三関数のうち二つ） | §8.2・§14.2 |
| **効果の実行機構 `RunEffect`・`Compensate`・`EffectsOutsideTransaction`** | **未接続**（`-store-dsn` が適用するのは saveunit 経由の保存であって、この機構の実行経路ではない） | §14.3 |
| **`execution.RunStep`** | **未接続**（先行する `CapabilityStepRunner` と同じ問題を解く第二実装。設計文書に言及なし） | §12.1 |
| **`hook.RunSequence`** | **未接続**（生きている入口は `RunBeforeChange`・`RunAfterChange`・`RunReachable`・`RunRows`） | §11.2、`HOOK_OUTCOME...:122` |
| 欄 `EffectRule.EffectKind` | **実行層が読まない**（実行層は7欄のうち6欄を読む） | §6.3 |
| `docs/status.md` の実行計画・効果の規則の行 | **本稿の測定で更新済み**（古い「未着手」を -execute の現在地に、機構未接続を (a) の形に） | §15 |

**未接続の9件は、すべて名前測定とこの呼出しグラフの二重確認済みである**（§14 の道具と、呼出し箇所を実読した名前カウント）。**interface 経由の偽陽性はこの表には入れていない**——表の各行は個別に実読で確かめた。

### 未接続の機構ごとの、接続に欠けているもの（設計判断の材料）

去就そのものは決めない。**接続するために何が欠けているか**を、宣言・契約の側から1行ずつ特定した。**部品が揃っていて渡すだけのもの**と、**実行文脈そのものが無いもの**で、重さが違う。

| 機構 | 接続に欠けているもの | 重さ |
| --- | --- | --- |
| `RulePreconditions` | **CLI が `CombinePreconditions` へ渡すことだけ**。部品は揃っている（`HOOK_OUTCOME...` §3.6 が「停止条件に渡せる」状態まで実装し、試験7件で固定済み）。判断は「無人実行が規則の判定で止まるようにするか」 | **軽い** |
| `PermissionPreconditions` | 同じく **`CombinePreconditions` へ渡すこと**。`RequirementsFromCatalog`・`GrantsFromEnvironment` という部品は在る。判断は「無人実行に権限の停止条件を課すか」 | **軽い** |
| `RequirementsFromCatalog`・`RequirementsFromWorld` | 単独では不要——`PermissionPreconditions` を渡すなら自然に使われる。World 版は Catalog 版の包む側 | 軽い（従属）|
| `RunEffect`・`Compensate`・`EffectsOutsideTransaction` | **効果を実行・観測する実行文脈そのもの**——誰が invoker を持ち、誰が observer と journal を渡し、どの操作の後に走らせるか。`-execute` の配線が埋めたのは「Application 選択・入力値の出所」であり、**効果の呼出しの契機は宣言にも経路にも在らない** | **重い** |
| `RunStep` | **存在理由**——`CapabilityStepRunner` と同じ問題を解く。削除するか置き換えるかの判断 | 軽い（判断）|
| `hook.RunSequence` | **複数位相を一つの連鎖として走らせたい呼出し側**。現在の生きている入口は位相ごと（`RunBeforeChange`・`RunAfterChange`・`RunReachable`・`RunRows`）。`HOOK_OUTCOME...` §3.3 が「`SequenceResult` ではなく `PhaseReport` で考えるべき」と指摘している | 軽い（判断）|

**欄 `EffectKind` を実行層が読む設計**は、上の「重い」機構と同じ文脈にある——効果を実際に行う層が `EffectData` と一緒に `EffectKind`（create か update か）を検査するのであれば、保存の経路の違いを宣言に応じさせられる。**実行文脈が無い今は、読まれないことが表に出ていない。**

**軽い三件（`RulePreconditions`・`PermissionPreconditions`・`RequirementsFromWorld`）は、渡すという一行の配線で動くようになる。** だから「未接続の9件」を一括で「重い」と扱わない——**重さを測ってから、判断を頼む順番を決める。**

## 2. 数え方（誤りやすい点）

**名前だけで検索すると、散文と文字列リテラルを拾う。** 実測: `execution.Compensate` の名前は生産コードに2件当たるが、どちらも呼出しではない——`internal/failure/failure.go` の doc コメント中の語と、`internal/validation/effectrule.go` の文字列リテラル `"compensate"`（効果規則の種類名）。

**正しい数え方:** (1) `パッケージ名.関数名(` の形で修飾呼出しを探す、(2) 同一パッケージ内の非修飾呼出しも数える（パッケージの入口が兄弟ファイルから呼ばれるのは正常な接続）、(3) **当たった行を読み、宣言行・コメント・文字列リテラルを除く**。

**一度目の測定は (2) を落としていた。** 同一パッケージ内の呼出しを除外したため、`validation` の27関数が軒並み「呼出し元0件」と出た——**家族内の呼出しを除くと、正常に接続された入口が未接続に見える。**

## 3. パッケージの到達性

本番コード（`internal/` と `cmd/` の `_test.go` 以外）が、そのパッケージの識別子を参照するかで判定した。

| パッケージ | 本番からの到達 | 参照するファイル数 |
| --- | --- | --- |
| `internal/validation` | **到達する** | 31 |
| `internal/hook` | **到達する** | 13 |
| `internal/execution` | **到達する** | 9 |
| `internal/decisiontable` | **到達する** | 5 |
| `internal/effectlog` | **到達する** | 4 |
| `internal/executionobservation` | **到達する** | 1 |
| **`internal/directexecution`** | **到達しない** | **0** |

## 4. 新しく分かったこと（未記録だったもの）

### 4.1 `internal/directexecution` は本番から到達しない

**パッケージ全体が本番経路から参照されていない。** 宣言は `PackageSchema = "tei.direct-execution/v0"`、入口は `Run(opts Options) (Evidence, error)`（`internal/directexecution/direct.go:17`）。参照は同パッケージの試験のみ。

**`plan/design` と `docs` の公開文書に `directexecution` の言及は0件である。** つまり**この機構は、実装と試験だけを持ち、本番の経路と説明を持たない。**

### 4.2 `internal/workspace/decision_inference.go` は共有実装を「委譲せず複製」しており、複製側が dead

同じディレクトリの `decision_order.go` は**正しく委譲している**——`workspace.ApplyOrderedDecision` が `decisiontable.ApplyOrderedDecision` を呼び、型を変換して返す（`decision_order.go:139`・`:145`）。型の橋渡しは `DecisionTable.AsDecisionTable()`（`decision_table.go:481`）。

**だが `decision_inference.go` は委譲せず、`internal/decisiontable/inference.go` の実装をそのまま複製している。** その複製のうち次が **dead**（本番から一度も参照されない）:

| シンボル | 状態 | 根拠 |
| --- | --- | --- |
| `ApplyDecisionTable`（単数形） | **dead** | `workspace.ApplyDecisionTable(` の本番呼出し **0件**。同一パッケージ内の他ファイルからの参照も無い（`decision_order.go:10` の**コメント**に名前が出るだけ） |
| `ApplyDecisionTableToRecords`（一括形） | **dead** | `ApplyDecisionTableToRecords` の本番呼出しは **0件**（`decisiontable` 側の同名定義にも呼出し元が無い） |
| `DecisionBatchRecord`（型） | **dead** | 参照0件 |

**このファイルの他の9シンボル（型と、`decision_order.go` が橋渡しに使う型）は生きている。** したがって**ファイルごと消すのではなく、dead な3つを名指しで除く形になる**——が、どれを正本として残すかは設計判断である。

### 4.3 複製された一括形は、共有実装と**振る舞いが違う**

`ApplyDecisionTableToRecords` の二つの実装は、同じ名前・同じシグネチャで**受理する hit policy が違う**。

| 実装 | 受理する hit policy |
| --- | --- |
| `internal/decisiontable/inference.go:333` | **`DecisionHitPolicyUnique` と `DecisionHitPolicyFirst` の二つ** |
| `internal/workspace/decision_inference.go:334` | **`syntax.DecisionHitPolicyUnique` のみ**（`first` を拒む） |

**今は両方 dead なので、この差は表に出ていない。** だが**どちらか一方を将来接続した人が、もう一方の期待と違う結果を得る。** **dead な複製は、それ自体が欠陥ではないが、接続した瞬間に欠陥になる。**

## 5. 既に記録されていたこと（本稿の新発見ではない）

`internal/execution` には**本番呼出し元0件の exported 関数が7つ**ある——`Compensate`・`EffectsOutsideTransaction`・`GuardFromGrants`・`PermissionPreconditions`・`RequirementsFromCatalog`・`RulePreconditions`・`RunStep`。**このうち `RulePreconditions` の0件は既に上記の設計文書に記録されている。**

**当初この節は「他の6つは本稿で初めて名指す」と書いたが、それは誤りだった。** §11 で7つを1つずつ設計文書と突き合わせたところ、**`GuardFromGrants` は「配線はまだです」と明記されており、`PermissionPreconditions` も近い記述がある。** **本稿が初めて名指すのは `RunStep` だけである。**

## 6. 欄の側から見た同じ問い：宣言されるが判定に使われない欄

機構だけでなく**欄**にも同じ問いを当てた。`internal/semantic` の主要な型の欄を、本番コードが読むかで分類した。

### 6.1 分類の作り方と、その粗さ

**一度目の測定は粗すぎた。** 「`.欄名` を本番で数える」方法は、**同じ名前を持つ別の型の欄も数える**——`Kind` は 1758 件当たるが、それは `semantic.Type.Kind` の読み手の数ではない。**この方法で「読まれていない欄は0件」と言うことはできない。**

二度目は、読み手を**「判定・強制する層」と「符号化・記述する層」に分けた**。前者を `validation`・`driver`・`execution`・`command`・`saveunit`・`database`・`codegen`・`applicationview`・`workspace`・`application`・`access`、後者を `documentdraft`・`teicodec`・`formatversion`・`messageresolve`・`artifact`・`operations`・`adoption` とした。**パッケージ名を代理指標にした分類であり、型を追跡した分類ではない。**

### 6.2 結果

| 欄 | 読み手 | 判定 |
| --- | --- | --- |
| `semantic.Attribute.Description` | `documentdraft`・`formatversion` | **記述専用で正しい**（説明は説明のためにある）|
| `semantic.Data.Description` | `documentdraft`・`formatversion` | **記述専用で正しい** |
| `semantic.Data.Script` | `formatversion`・`messageresolve` | 記述・言語解決のみ |
| **`semantic.EffectRule.EffectKind`** | **`artifact`・`operations`** | **§6.3 で名指す** |

**`semantic.Operator.InputName` は「読み手なし」と出たが、これは偽陽性だった。** `internal/semantic/rule_read_dependencies.go:97` が読んでおり、**測定が `internal/semantic` を除外していたために見えなかった**。**「探した範囲の外で読まれている」は「読まれていない」ではない。**

### 6.3 `EffectRule.EffectKind` は宣言・解析されるが、実行層が読まない

`semantic.EffectRule` は7つの欄を持つ。**`internal/execution/effects.go` が読むのは6つで、`EffectKind` だけを読まない。**

| 欄 | 実行層が読むか |
| --- | --- |
| `ID`・`OnCapability`・`Stage`・`EffectData`・`ViaCapability`・`OnFailure` | **読む**（`effects.go`）|
| **`EffectKind`** | **読まない** |

`EffectKind` の値は `DataEffectCreate`・`DataEffectUpdate`（`internal/semantic`）——**「そのデータに何をするのか（create か update か）」**を宣言する欄である。**実行層は「どのデータか（`EffectData`）」を読むが、「何をするのか（`EffectKind`）」を読まない。**

**ただし、これは現時点で欠陥とは限らない。** 効果の外部呼出し自体が未実装であることは `plan/NOW.md` に記録済みであり、**作用を実際に行う層ができたときに `EffectKind` を読む設計は自然である。** 本稿が書くのは**「宣言と実行の間に、今この欄を読む者が居ない」**という状態だけである。

## 7. 全パッケージへ広げた測定（2026-12-08 追記、2026-12-09 再測定）

上の §3 は7パッケージに限った。**同じ問いを `internal` の全パッケージへ広げた。**

**この測定は時点のものである。** 初回測定（2026-12-08）と再測定（2026-12-09）の間に、**別のセッションが `internal/settingmaint` を本番へ接続した**（`cf4671da1`「運用持ち主の設定を保守する画面を足す」）。**そのため「参照0件」は 7 から 6 に減った。** 下の数は **2026-12-09 時点**である。

### 7.1 入口に依存しない事実を先に測る

**「どのバイナリから辿れるか」は入口の選び方で数が変わる。** そこで入口に依存しない測り方を先に行った——**本番コード（`_test.go` 以外）がそのパッケージを import しているか**。

| 区分 | 件数（2026-12-09） |
| --- | --- |
| `internal` の本番 `.go` を持つパッケージ | **179** |
| **本番から import され、試験からも import されない（参照0件）** | **7**（うち `ruleshapegen` は下の注記のとおり除外 → **6**）|
| 本番からは import されないが、試験から import される（試験専用） | **28** |

#### 参照0件の6パッケージ（`ruleshapegen` を除く）

| パッケージ | 本番 `.go` | 試験 `.go` |
| --- | --- | --- |
| `internal/crossview` | 5 | 5 |
| `internal/settingseed` | 2 | 2 |
| `internal/realization/derivationbinding` | 2 | 2 |
| `internal/numberingpostgres` | 1 | 2 |
| `internal/security/personlink/postgres` | 1 | 1 |
| `internal/database/sqlgen/mysql` | 1 | 1 |

**どれも `package main` ではない**（`main` パッケージは import されなくても動くため、この判定から除く必要がある。6つとも通常のライブラリパッケージであることを確かめた）。**合計12本の本番ファイルが、どこからも参照されない。**

**6つとも自分の試験を持つ。** つまり**実装と試験を持ち、本番の参照を持たない**——§4.1 の `internal/directexecution` と同じ形である。

**注意: `internal/codegen/goemit/internal/ruleshapegen` は同じ測定で「参照0件」と出たが、`go:generate` の行（`shape.go`）から `go run ./internal/ruleshapegen` として参照されている。** **`go:generate` とビルド用スクリプトを数えた後に、この1件を除外した。** 除外しないと、生成器を「死んだコード」と報告してしまう。

**`internal/settingmaint` は初回測定では「参照0件」だったが、2026-12-09 の再測定では本番から import されていた。** 別セッションがこの間に接続したため、**この表から外した。** **接続は進行している**——だからこの数は日付を添えて読む必要がある。

### 7.2 入口を決めた到達性

`import` のグラフを入口から辿った。**入口の選び方で数が変わることをそのまま書く。**（2026-12-09 時点）

| 入口 | 到達する | 到達しない |
| --- | --- | --- |
| `cmd/*` と `tools/*` | **140** | **39** |

**初回測定（2026-12-08）では `cmd/*` のみで 120 / 59、`cmd/*` と `tools/*` で 139 / 40 だった。** **この数字は入口の選び方でも、日付でも変わる。** **「到達しない39件」を「使われていない39件」と読んではいけない**——その中には、`tools/` から使われるもの、`go:generate` から使われるもの、試験専用のものが混ざる。

### 7.3 まとめ：三つの層を分けて読む

| 層 | 件数 | 何を言えるか |
| --- | --- | --- |
| **参照0件** | **6**（`ruleshapegen` を除く）| **どこからも参照されない**（入口に依存しない） |
| 試験のみが参照 | 28 | 試験のためだけに在る |
| 入口から到達しない | 39〜59 | **入口の選び方と日付で変わる。強い主張はできない** |

**強い主張ができるのは一段目だけである。** 二段目は「試験専用」という性質であって欠陥とは限らない。三段目は**測り方に依存する**ので、数を出すときに入口を明記しなければ誤読を招く。

## 8. 仕様書の散文と、配線の実測（2026-12-08 追記、2026-12-09 再測定）

§7.1 の6パッケージについて、**仕様書がそのパッケージを名指しているか**を数えた。私のこの文書自身は除いた。

| パッケージ | 名指す仕様書 | 本番 `.go` | 試験 `.go` | **本番 importer** |
| --- | --- | --- | --- | --- |
| `internal/crossview` | 1 | 5 | 5 | **0** |
| `internal/settingseed` | 1 | 2 | 2 | **0** |
| `internal/numberingpostgres` | 3 | 1 | 2 | **0** |
| `internal/database/sqlgen/mysql` | 2 | 1 | 1 | **0** |
| `internal/realization/derivationbinding` | **0** | 2 | 2 | **0** |
| `internal/security/personlink` | **0** | 1 | 1 | **0** |

**7つのうち5つは、仕様書がパッケージのパスを名指している。** 名指していない2つ（`derivationbinding`・`personlink`）は、**仕様の参照を持たない実装**である。

### 8.1 最も鋭い例：`numberingpostgres`

`plan/design/XTEA_STANDARD_BUSINESS_SEMANTICS_2026-11.md:256` の行はこう書いている。

> | 番号のPostgreSQL実装 | **実装済み（CIで実行・全件PASS）**。`internal/numberingpostgres`が`CounterStore`を条件付きUPDATEだけで実装し、CIの使い捨て`postgres:16`で6件すべてがPASSした…

**この記述は事実である。** パッケージは実装され、試験を持ち、CI で走る（`go test ./...` が全パッケージを対象にする）。**そして、このパッケージを import する本番コードは0件である。**

**二つの事実は同時に成り立つ。** だが**散文の「実装済み（全件PASS）」は「製品から使える」と読める。** 読者は「番号のPostgreSQL実装は動く」と受け取る。**実際には、このパッケージを呼ぶ本番の経路が無い。**

**これは、この文書が §1 から繰り返し測っている区別の、仕様書側での現れである——「実装が在る」「試験が緑」「本番から呼ばれる」「業務で強制される」は四つとも別である。**

### 8.2 何が欠けているか：`numbering` 一族は `cmd/tei` から到達しない

`numberingpostgres` を単独で見ると「実装が在るのに誰も呼ばない」に見えるが、**一族全体を見ると形がはっきりする。**

| パッケージ | 本番 importer | 中身 |
| --- | --- | --- |
| `internal/numbering` | **4**（下記の内訳） | 規則と `CounterStore` 契約（`State`・`ErrNumberingConflict` ほか）|
| `internal/numberingsqlite` | **0** | SQLite のカウンタ保存 |
| `internal/numberingpostgres` | **0** | PostgreSQL のカウンタ保存 |
| `internal/numberingcommand` | **0** | command からの適配（`adapter.go`）|

**`numbering` の4つの importer の内訳:**

| importer | 何か |
| --- | --- |
| `internal/numberingsqlite/sqlite.go:24` | **本番未接続の兄弟パッケージ** |
| `internal/numberingpostgres/store.go:10` | **本番未接続の兄弟パッケージ** |
| `internal/numberingcommand/adapter.go:15` | **本番未接続の兄弟パッケージ** |
| `tools/reference-order-confirm-slice/confirm.go:11` | **参照ツール**（製品の単一バイナリではない）|

**つまり `internal/numbering` を import するのは、未接続の兄弟3つと参照ツール1つだけであり、`cmd/tei` からは到達しない。** 一族全体が製品の経路の外に在る。

**したがって「番号のPostgreSQL実装は実装済みで試験も緑」と「製品は番号を永続化できる」は別である。** 前者は真、後者はこの測定では根拠が無い。

**ただし、これは「欠陥」と断定しない。** 番号の永続化を製品のどの操作が使うかは設計判断であり、**未接続であることと、未実装であることは違う。** 一族が揃って未接続であることは、**接続が一度も行われていない**という事実を示すだけである。

### 8.3 一般化：仕様の散文に「実装済み」と書くとき

**「実装済み」は、何を含むかを書く必要がある。** 少なくとも次の四つは別である。

| 段階 | 何を確かめるか |
| --- | --- |
| 実装が在る | 型・関数がコンパイルされる |
| 試験が緑 | その実装の期待が満たされる |
| **本番から呼ばれる** | **import する生産コードが在る** |
| 業務で強制される | 宣言が拒否・判定に効く |

**上の段は下の段を含まない。** 「実装済み（全件PASS）」は三段目までを何も言わない。**仕様書にこの語を書くときは、どの段までを言っているかを添える。**

### 8.4 最大の例：`internal/query/standard` は 2,187 行で、本番の読み手が1つの試験ファイルだけ

**§7.1 の28件（本番は import しないが試験が import する）を大きさで並べたところ、14件が100行以上の本番コードを持っていた。** その最大が `internal/query/standard` である。

| ファイル | 行数 |
| --- | --- |
| `parse.go` | 1,319 |
| `generate.go` | 661 |
| `model.go` | 207 |
| **本番 合計** | **2,187** |
| パッケージ内の試験 | 1,371 |

**宣言する型**（`model.go`）: `SourceSpan`・`Severity`・`Diagnostic`・`Expr`・`Column`・`Literal`・`Parameter`・`BinaryOp`・`UnaryOp`・`FunctionCall` ——**SQL の式を読んで書き戻すモデルと、その解析器**である（56関数・40型）。

**このパッケージを import するのは、ちょうど1ファイルだけである。**

```text
internal/database/sqlgen/sqlite/window_standard_boundary_test.go   (試験)
```

**本番の importer は0件である。** **この文書を除く3件の設計文書が、このパッケージのパスを名指している**（`CROSS_DOMAIN_MATH_STATISTICS_PLANNING_TOOLKITS_2026-11.md:694`・`ETL_BATCH_FUNCTION_COMPOSITION_DESIGN_2026-11.md:301`・`SQLITE_INTROSPECTION_LIMITATIONS_2026-11.md:83`）。

**これが、この棚卸しで最も大きい「宣言・実装・試験・仕様の参照を持ち、本番の経路を持たない」例である。** 2,187行の解析器と生成器が、**1つの境界試験からしか呼ばれていない。**

**ただし、これも「不要」とは書かない。** ①将来の経路のために先に置かれた、②別のバイナリ（`cmd/tei-studio` など別モジュール）から使う予定である、③この測定が `import` しか数えていない——**どれも排除していない。** 本稿が書くのは**「今この瞬間、本番の経路からは呼ばれない」**という事実だけである。

## 9. 試験専用の28件を四つに分けた（2026-12-09 追記）

§7.1 で「試験だけが import する28件」と書いたが、**28件を一括して扱うと意味が薄い。** 誰の試験が import しているかで性質が違うので、四つに分けた。

**分類の軸:** (1) 自分のディレクトリに試験を持つか、(2) **別のパッケージの試験**から import されているか。**同じディレクトリの外部テストパッケージ（`package X_test`）からの import は「自ディレクトリの試験」として数える。**

| 分類 | 件数 | 何を言えるか |
| --- | --- | --- |
| **HELPER** | **7** | 自分の試験を持たず、**別のパッケージの試験から2つ以上** import される。**試験の補助として正しい** |
| **IMPL-n** | **3** | 自分の試験を持ち、**別のパッケージの試験から2つ以上** import される |
| **IMPL-1** | **7** | 自分の試験を持ち、**別のパッケージの試験から1つ** import される |
| **SELF-ONLY** | **11** | **自分のディレクトリの外部テストパッケージからしか import されない** |

### 9.1 内訳

| 分類 | パッケージ |
| --- | --- |
| **HELPER**（試験補助） | `codegen/dateexpectations`・`codegen/goemit/goemittest`・`codegen/nonnegativeexpectations`・`codegen/overlapexpectations`・`codegen/presenceexpectations`・`codegen/uniqueexpectations`・`codegen/withinexpectations` |
| **IMPL-1** | `command/lifecyclepg`（226行/試験333）・`currencyrate`（873/877）・`desktophost`（559/812）・`driver/queryruntime/sqlite`（262/231）・**`query/standard`（2,296/1,459）**・`taxrate`（361/341）・`usersetting`（484/428） |
| **IMPL-n** | `plugin/inputprofile`（415/115）・`security/effectcommit/commandadapter`（176/688）・`semantic/validationgen`（34/3,313） |
| **SELF-ONLY** | `codegen/constrainedadapter`・`codegen/decisiongen`・`codegen/diag/fromworkspace`・**`directexecution`**・`formatversion/teicodec`・`numberingcommand`・`numberingsqlite`・`plugin/database`・`security/legacyauthorization/commandbinding`・`security/orgperson/postgres`・`security/personresolution` |

### 9.2 SELF-ONLY の意味

**SELF-ONLY の11件は、自分のディレクトリの外部テストパッケージからしか import されない。** 例: `internal/directexecution` の importer は `direct_test.go:11` と `negative_test.go:8` の**2つだけで、どちらも同じディレクトリ**にある。

**つまり「試験が在る」ことは「誰かが使っている」ことを意味しない。** 自分の試験が自分を呼ぶのは、**閉じた輪**である。別のパッケージの試験からも本番からも呼ばれない。

### 9.3 見出しの数

**§7.1 の6件（参照0件）と、ここで分けた11件（自ディレクトリの試験のみ）を合わせると、17件になる。**

> **`internal` の179パッケージのうち、17パッケージは「自分以外に呼び出す者が居ない」（6件は誰も、11件は自分の試験だけ）。**

**これは欠陥とは書かない。** 試験専用に置かれたもの、将来の経路のために先に置かれたもの、別モジュールから使う予定のものを排除しない。**本稿が書くのは、外から呼ぶ者が今いないという事実だけである。**

### 9.4 分類を作るときに踏んだ誤り

**最初の分類は28件を17件と数えた。** 原因は、`imp == p`（同じパッケージへの import）を一律に除外したことである。**Go の外部テストパッケージ（`package X_test`）は同じディレクトリに在り、`import "tei/internal/X"` と書く。** この形を除外すると、**自ディレクトリの試験しか無い11件が「試験専用」から消える。**

**「同じパッケージへの import を除く」は、通常のコードでは正しい（自分を import できない）。だが外部テストパッケージでは誤りである。** 数える対象に `_test.go` が入るときは、この除外を外す。

## 10. 欄を型で追う解析は、この環境では成立しなかった（2026-12-09 追記）

§6 の分類は「パッケージ名を代理指標にした」粗いものだった。**型を追えば正確になるはずだと考えて、`go/types` で実装を試みた。成立しなかった。**

### 10.1 何を試したか

**狙い:** `*types.Selection`（フィールド選択）の `Obj()` が指す `*types.Var` を、`internal/semantic` の構造体の欄のオブジェクトと**同一性で照合**する。名前一致ではなく**同じ欄**を数える。これで「同じ名前を持つ別の型の欄」を拾わない。

**方法1: ソースから型検査** — `go/importer` の `source` 版で依存を再帰的に型検査する。**179パッケージのうち78パッケージで型検査が失敗した**（外部依存の解決に失敗し、`pgx` などの型が壊れて代入不一致が連鎖する）。**壊れた型検査は部分的な `Selections` しか返さないが、エラーを捨てれば「静かに通る」。** これは本稿が §1 から追っている「静かに素通りする」形そのものである。

**方法2: `go list -export` の export data から型検査** — `importer.ForCompiler(fset,"gc",lookup)` で export ファイルを引く。**225パッケージで型検査が失敗した**（方法1より悪化）。`golang.org/x/tools/go/packages` が無いこの環境では、モジュール解決を正しく扱う手段が無い。

**どちらの方法でも、結果は下限値であり、公表できない。**

### 10.2 それでも分かったこと

**壊れた解析でも、低頻度の欄は候補として出た。** その一つ `semantic.Attribute.Value` を実読で確かめた。

| 何を確かめたか | 結果 |
| --- | --- |
| 設定する箇所 | `internal/syntax/parser.go:2229`（`Value: declaredValue`）|
| **読む箇所** | **`internal/formatversion/teicodec/teicodec.go:124`・`:126`・`:129` の3箇所だけ** |
| 他の読み | **無い**（`.Value` の他の出現はすべて別の型の欄）|

**だが、これは欠陥ではない。** `semantic.Attribute` の `Value` のコメントが目的を書いている——**「書かれた `value "..."` の三状態（Absent・空・値）を形式の層で保つ」**。**形式の往復のために在り、振る舞いを決める欄ではない。** 符号化だけが読むのは**設計どおり**である。

**一般化: 「読む箇所が1つだけ」は「効かない」ではない。** その1つが**その欄の目的**であるかを、コメントと使われ方で確かめる。**欄のコメントが「形式のため」と言っているなら、判定に読まれないことは欠陥ではない。**

### 10.3 残った方法

**名前で検索して、当たった行を読む。** ただし**名前検索は同じ欄名の別型を数える**ので、**頻度の低い欄は必ず実読で確かめる**（`Attribute.Value` は名前検索で474件、型を追えば3件だった——**471件は別の型**）。

**型を追う解析は、`golang.org/x/tools` を依存に加えられるようになったら再試行する。** 本稿の §6 と §8 は**その粗い方法の結果**であり、**型で追った結果ではない**と読む必要がある。

## 11. 未接続の7関数は、設計文書でどう書かれているか（2026-12-09 追記）

§5 の`internal/execution` の7関数を、**設計文書と1つずつ突き合わせた。** 結果は「未記録が多い」ではなく、**記述の仕方が三種類に分かれる**ことだった。

| 関数 | 設計文書の書き方 | 記述の種類 |
| --- | --- | --- |
| `GuardFromGrants` | `PERMISSION_ADOPTION_PLAN_2026-11.md:58`「これで…の入口ができました。**プラグイン実行の直前に呼ぶ配線はまだです**」 | **(a) 未接続と明記** |
| `RulePreconditions` | `HOOK_OUTCOME_AND_STEP_SKIP_DECLARATION_BOUNDARY_2026-12.md:271`「本番呼出し元 **0件**（参照は試験のみ）」 | **(a) 未接続と明記** |
| `PermissionPreconditions` | `PERMISSION_ENFORCEMENT_SURVEY_2026-11.md:54` 追加の記述、`:96`「**プロファイルと宣言の一致を実行時に確かめる配線はまだです**」 | **(a) に近い（対象が関数そのものではない）** |
| `Compensate` | `UNIFIED_FAILURE_MODEL_2026-11.md:152`「…を宣言順に全て試行します。1件が適用され別の1件が適用できなかった場合、従来は error も nil も返さない…」 | **(b) 振る舞いだけ記述** |
| `EffectsOutsideTransaction` | `EFFECT_RULE_AUTHORING_DESIGN_2026-11.md:221`「…独立に観測すべき対象として切り出しました」 | **(b) 振る舞いだけ記述** |
| `RequirementsFromCatalog` | `PERMISSION_ADOPTION_PLAN_2026-11.md:61`「追加しました」＋`:64` 使用例（`RunPlan` と組み合わせた断片） | **(b) 振る舞いだけ記述**（使用例は `RunPlan` 自体が本番0件） |
| `RunStep` | **`plan/design`・`docs` に言及が1件も無い**（この文書を除く） | **(c) 記述なし** |

### 11.1 三種類のうち、どれが危ないか

| 種類 | 件数 | 読者に何を伝えるか |
| --- | --- | --- |
| (a) 未接続と明記 | 3 | **「まだ動かない」が伝わる** |
| **(b) 振る舞いだけ記述** | **3** | **「動く」と読ませる。未接続とは書いていない** |
| (c) 記述なし | 1 | 読者は存在に気づかない |

**危ないのは (b) である。** `UNIFIED_FAILURE_MODEL_2026-11.md:152` は `Compensate` の振る舞いを**現在形で詳しく**書き、「従来は…でした」という**改善の記述**まで含む。**この文書だけを読んだ人は、補償が製品で動いていると読む。** だが本番の呼出し元は0件である。

**「実装の改善を詳しく書いた文書」は、「未接続と書いた文書」より強く「動く」と読ませる。** 詳細さが、未接続の事実を覆い隠す。

### 11.2 この棚卸しの価値は何か

**新しい穴の発見ではない。** 設計文書は未接続をよく書いている——少なくとも (a) が3つあり、他にも `RunSequence`（`HOOK_OUTCOME...:122`）・`RunPlan`（`RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md:464`・`UNIFIED_FAILURE_MODEL...:167`）・`servicehost`（`VERIFIED_COMPOSITION_BOM_AND_MATRIX_DESIGN_2026-11.md:325`）などが明記されている。

**ただし `RunPlan` について書かれた「実行そのものは未接続」は、2026-12-07 の `-execute` 配線で古くなっている。** §12 で確かめた。**名前の呼出し元0件は今も0件であり、数は変わっていないが、結論は変わっている。**

**価値は、散在する記録を一つの表にすることである。** 記録は**それぞれ別の文書・別の節に、別の目的で**書かれている（権限の導入計画、失敗モデル、フックの境界、RunPlan の設計）。**「この製品で今どれが動くか」を知りたい読者は、それらを全部読む必要がある。**

**そして (b) と (c) は、この表を作るまで誰も指摘していなかった。** (b) は「動く」と読ませ、(c) は存在が見えない。

## 12. 「呼出し元0件」は、配線が入っても0件のままである（2026-12-09 追記）

§11 の表で (c) に分類した `RunStep` を追ったところ、**この棚卸しの方法そのものの弱点**が出た。

### 12.1 `RunStep` は、既に解かれていた問題を解き直した第二実装である

`plan/design/RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md:462-474`（**2026-12-05**）は、`RunPlan` が本番未接続である理由を**宣言の欠け**として特定している。

> `RunPlan` の `StepFunc` は `func(ctx, operation core.CanonicalID) StepResult` です。ところが、操作を実際に起動する `driver.Resolver.InvokeCapability` は `(ctx, applicationID, capabilityID, adapters, input any)` を要求します。…`semantic.RunPlan` は `applicationID` も、操作ごとの `input` の値も宣言しません。…**推測で書いた StepFunc は「実行した」と報告しながら、実際には違う入力で能力を呼ぶ危険があります。**

**その二日後、同じ問題に対して二つの解決が作られた。**

| 時刻 | commit | 何をしたか | 本番での状態 |
| --- | --- | --- | --- |
| **2026-12-07 15:01** | `dcad414d6`「`-execute` で計画を command 境界を通して実行できるようにする」 | `CapabilityStepRunner`＋`RunPlanThroughCommands` を配線 | **本番到達** |
| 2026-12-07 16:54 | `5d5dfff36`「`-store-dsn` で宣言した効果を実PostgreSQLへ適用」 | 効果の適用を追加 | 本番到達 |
| **2026-12-07 17:24** | `199225a4c`「run planの`StepFunc`にcapabilityの呼出しを接続する`RunStep`を足す」 | **`RunStep`＋`StepInvoker`＋`RunStepInput` を追加** | **本番呼出し元0件。試験も自分のファイルだけ** |

**`RunStep` は、2時間23分前に既に配線されていた解決（`CapabilityStepRunner`）の後に足された。** `runstep.go`（91行）の全シンボル——`RunStep`・`StepInvoker`・`RunStepInput`・`stepOutcomeFromInvocation`——は、**ファイルの外から一度も参照されない**（`internal/execution` の中でさえ0件）。設計文書にも**1件も登場しない**。

### 12.2 ところで、`RunPlan` の「実行そのものは未接続」は古い

同じ文書 `RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md:464`（2026-12-05）はこう書いている。

> `execution.RunPlan`（と `RunPlanBound`）を**本番から呼ぶコードは0件**です。実行前判定（`PreflightRun`）と出力の件数（`MappedRowReader`）は CLI から到達しますが、**実行そのもの**は未接続のままです。

**2026-12-09 の main では、実行は本番から到達する。** 連鎖を1行ずつ確かめた。

```text
cmd/tei/cli_run_plan.go:368   execution.RunPlanThroughCommands(...)      ← -execute で呼ばれる
internal/execution/capability_step.go:295   func RunPlanThroughCommands(...)
internal/execution/capability_step.go:296   step := CapabilityStepRunner{...}
internal/execution/capability_step.go:297   return RunPlanWithBreakpoints(...)
internal/execution/runplan_breakpoint.go:26 return RunPlanBound(...)
```

**`-execute` は広告された旗である**（`cmd/tei/cli_contract.go:121` の `Optional` に `"-execute (with -run-log and -application: runs the plan)"`、`cmd/tei/cli_run_plan.go:257` に「-execute runs the plan for real, through the command boundary」）。**したがって `RunPlanBound` は本番で呼ばれる。**

### 12.3 この方法の弱点（本題）

**`execution.RunPlanBound(` という修飾呼出しは、2026-12-05 から今日まで一度も無い。** 新しい入口（`RunPlanThroughCommands`）が足され、その中で**非修飾**に `RunPlanBound` を呼ぶ。**だから「`RunPlanBound` の外部呼出し元は0件」という数は、配線が入っても変わらない。**

| | 2026-12-05（配線前）| 2026-12-09（配線後）|
| --- | --- | --- |
| `execution.RunPlanBound(` の外部呼出し | **0** | **0** |
| 実行が本番から到達するか | **しない** | **する** |

**数は同じで、事実は逆である。** **「修飾呼出しを数える」方法は、新しい入口が足されて旧名が内部で呼ばれる形の配線を、まったく見えない。**

**これが、この棚卸しの方法（`パッケージ名.関数名(` を数える）の限界である。** §5 の7関数・§11 の分類はこの方法で作った。**「0件」は「その名前を外から呼ぶ者が居ない」であり、「その機構が未接続」ではない。**

**正しい問いは「この機構に到達する入口が在るか」であり、そのためには入口の集合（`cmd/` から始まる呼出しの連鎖）を数える必要がある。** 名前ごとの数は、その一部しか見ていない。

## 13. 入口の集合を数える方法を実装した（2026-12-09 追記）

§12 で示した方法の盲点を、**方法そのものの修正**で解いた。読み取り専用の参照ツール `tools/reference-declared-mechanism-wiring/` を追加した。

### 13.1 何を作ったか

`cmd/` に宣言された関数を始点に、**関数単位の AST 呼出しグラフ**を辿り、`internal/` の exported 関数のうち**どこからも到達しないもの**を一覧にする。

- 非修飾呼出し `F(` は**同じパッケージ**の宣言へ結ぶ
- 修飾呼出し `alias.F(` は**そのファイルの import から解決したパッケージ**の宣言へ結ぶ
- 値に対する選択 `x.M(` は型を追えないので、**同じパッケージの名前**として結ぶ（辺を増やす方向にしか働かない）

### 13.2 誤りの向きが、二つの方法で逆である

| 方法 | 「到達する」 | 「到達しない」 |
| --- | --- | --- |
| `パッケージ名.関数名(` を数える | **信頼できない**（新しい入口が旧名を非修飾で呼ぶと0件のまま）| **信頼できる**（外から呼ぶ者が居ないことは数で分かる）|
| この呼出しグラフ | **信頼できる**（辺はすべて実際の呼出し構文から作る）| **信頼できない**（インターフェース経由・callback・reflection を追わない）|

**だから併用する。**

- **どちらかが「到達する」と言えば、配線されている**
- **両方が「呼ばれない」と言ったときだけ**、未接続の候補として読む

### 13.3 手で読んだ10事例で検証した

**期待は実装から独立に、呼出し箇所を読んで決めた。** `tools/reference-declared-mechanism-wiring/main_test.go` が固定している。

| 期待 | 事例 | 結果 |
| --- | --- | --- |
| **到達する** | `RunPlanBound`（§12 の配線）・`RunPlanThroughCommands`・`PreflightRun` | **一致** |
| **到達しない** | `RunStep`・`Compensate`・`EffectsOutsideTransaction`・`GuardFromGrants`・`PermissionPreconditions`・`RulePreconditions`・`RequirementsFromCatalog` | **一致（7件とも）** |

**10件すべて一致した。** とくに `RunPlanBound` は、**名前で数える方法だけでは「未接続」と誤報していた**事例であり、この道具が拾えることを示す。

### 13.4 一度「0件」を出した（数え方の誤り）

**最初の実装は「到達しない関数は0件」と報告した。** 原因は、**宣言を登録する行が抜けていた**こと——関数の呼出し辺は作ったが、`declared[package][name]` を埋めていなかったため、**どの辺も解決先を見つけられず、到達集合が空になった**。

**空の一覧は「すべて配線されている」と読める。** これは §1 から追っている「静かに素通りする」形そのものである。そこで試験に**「一覧が空でも、少なくとも100件未満でも失敗する」**を入れた（`TestTheMeasurementIsNotEmpty`）。**測れていない状態が、良い結果として読まれないようにする。**

### 13.5 この方法の限界

- **到達しない一覧には、インターフェース経由で呼ばれる関数が大量に混ざる。** 実測で **1,351件**が候補に出る（うち大半は `access.Issue` のような interface メソッド）。**候補を全部読むことはできない。**
- **だからこの道具は「一覧を作る」ためではなく、「特定の関数が配線されているかを確かめる」ために使う。**
- **`cmd/` の全関数を始点にする。** どれを runtime が最初に呼ぶかは問わない。
- **別モジュール（`cmd/tei-studio/go.mod`）の中は `go list ./...` が返す範囲に限る。**

## 14. 二つの方法を併用して再検証した（2026-12-09、main `924c009d3` 時点）

§13 の道具と名前測定を併用し、§11 の対象を最新 main で測り直した。**結論は「変化なし」だったが、測り直し自体が新しい発見を二つ出した。**

### 14.1 二つの方法が一致した8機構

| 機構 | 名前測定（本番の外部呼出し）| 呼出しグラフ | 併用規則の結論 |
| --- | --- | --- | --- |
| `execution.RunStep` | **0**（呼出し3件はすべて自分の試験） | 到達しない | **未接続** |
| `execution.Compensate` | **0**（外部1件は `tools/reference-order-migration-dual-db/dispatch.go:284` で宣言された**同名の別関数**） | 到達しない | **未接続** |
| `execution.EffectsOutsideTransaction` | **0** | 到達しない | **未接続** |
| `execution.GuardFromGrants` | **0** | 到達しない | **未接続** |
| `execution.PermissionPreconditions` | **0**（外部2件は試験） | 到達しない | **未接続** |
| `execution.RulePreconditions` | **0** | 到達しない | **未接続** |
| `execution.RequirementsFromCatalog` | **0**（呼出し1件は同パッケージ内の `RequirementsFromWorld` から） | 到達しない | **未接続** |
| `hook.RunSequence` | 既記録（`HOOK_OUTCOME...:122`） | 到達しない | **未接続** |

**`execution.RunPlanBound` は修飾呼出し0件のまま「到達する」**——§12 の結論が最新 main でも保たれている。`RunPlanThroughCommands`・`PreflightRun`・`MappedRowReader` も到達する。

**名前測定の「外部1件」を鵜呑みにしなかった実例:** `Compensate` の外部呼出し1件は `tools/reference-order-migration-dual-db/dispatch.go:66` だが、その行が呼ぶのは**同じツール内の別の `Compensate`**（`:284` で宣言、`pgx.Conn` を取る）である。**名前が一致するだけでは同じ関数ではない。**

### 14.2 新しい発見1: `RequirementsFromWorld` は、配線のために作られた包む側として未接続

`internal/execution/permissions.go:69` の `RequirementsFromWorld` は、`RequirementsFromCatalog` を World から組み立てる包む側である。**本番コードでの言及は宣言と doc コメントの2行だけ**——呼出しは0件、試験からの参照も見つけていない。

**PERMISSION_ADOPTION_PLAN の使用例（`:64-66`）は、この包む側を前提に書かれている**（`RequirementsFromCatalog(catalog)` → `PermissionPreconditions(...)` → `RunPlan(...)`）。**例に並ぶ三つの関数のうち、三つ目の `RunPlan` は別の入口から到達するようになり、残る二つは未接続のまま残っている。**

### 14.3 新しい発見2: 前提条件の一族は、period と effect だけが配線されている

CLI が `run-plan` のために組み立てる前提条件は `cmd/tei/cli_run_plan.go:204-206` で決まる。

| 前提条件 | 呼出しグラフ | 結論 |
| --- | --- | --- |
| `CombinePreconditions` | 到達する | **配線済み** |
| `PeriodPreconditions` | 到達する | **配線済み** |
| `EffectPreconditions` | 到達する | **配線済み** |
| **`RulePreconditions`** | 到達しない | **未接続** |
| **`PermissionPreconditions`** | 到達しない | **未接続** |

**つまり「無人実行が止まる条件」としては、期間と効果の二つだけが効き、規則の判定と権限は効いていない。** `GrantsFromEnvironment` は到達する（`cli_run_plan.go:475`）——**付与の取得は配線済みだが、その付与を判定に使う `PermissionPreconditions` は未接続である。** **「付与を取得する」ことと「付与を強制する」ことは別である。**

### 14.4 再検証自体の価値

**今回の測り直しは「変化なし」を確かめるためだったが、二つの新しい発見を出した。** 一つ目は §11 の表には無かった関数（`RequirementsFromWorld`）、二つ目は**関数単位では見えない一族の形**（period/effect は効き rule/permission は効かない）。

**「変化がないことの確認」は無駄な作業ではない。** 道具を新しい形で走らせると、前に作った表の粒度では見えなかった形が出る。

## 15. この文書が主張しないこと

- **「dead な関数は消すべき」とは書かない。** 残す・除く・接続するのいずれも設計判断であり、本稿は状態を測って名指すまでである。
- **`internal/directexecution` が不要だとは書かない。** 本番未到達と文書0件という**事実**だけを書く。意図的に試験専用として置かれた可能性を排除しない。
- **7つの `execution` 関数すべてが未接続だと一般化しない。** 数えたのは**本番の呼出し元が0件**という事実であり、**将来接続する予定の有無は測っていない**。
- **§3 は対象パッケージを7つに限った。** 全パッケージへ広げた測定は §7 にあり、**§7.1（参照0件の7件）だけが入口に依存しない主張である。**
- **§6 の分類はパッケージ名を代理指標にしたものであり、型を追跡していない。** 同じ欄名を持つ別の型の読みを拾う可能性と、読み手が別名の型にコピーされた後に読まれる場合を取りこぼす可能性の両方を排除しない。
- **§7.1 の「参照0件」は、`import` 文と `go:generate`・ビルド用スクリプトを数えた結果である。** **実行時にパス文字列やリフレクションで解決される参照は数えていない**（Go の `internal` パッケージをその形で呼ぶ例は考えにくいが、排除しない）。**`go test ./...` がこれら7パッケージの試験を走らせていることは、参照が在ることを意味しない。**
- **§7.2 の二つの数（59・40）は、入口の選び方で変わる。** **どちらかを「正しい数」として引用しない。** 引用するときは入口を書く。
- **28件の「試験専用」は欠陥とは書かない。** 試験の補助を目的としたパッケージは、本番から参照されないのが正しい。
- **§8 の「名指す仕様書」は文字列一致で数えた。** その仕様書が**そのパッケージの配線を要求しているか**は読んでいない。**「名指しがある」と「配線が仕様の要件である」は別である。**
- **§8.1 は `numberingpostgres` の散文が誤りだとは書かない。** 散文の内容は事実であり、**誤っているのは「実装済み」から「動く」を推測させる書き方**である。書き方を直すかは設計判断である。
- **§8.2 の「利用経路が見えない」は、この測定の範囲での話である。** `numbering` の保存先を選ぶ経路が別の形（設定・環境変数・プラグイン登録）で存在する可能性を排除しない。
- **§8.4 の行数は `Get-Content` の行数であり、`parse.go` 1,319＋`generate.go` 661＋`model.go` 207 = 2,187 行である。** 改行文字を数える別の方法では 2,296 と出た——**数え方で 100 行以上違う**ので、行数を引用するときは数え方を添える。
- **§8.4 の「1つの試験ファイルだけが import する」は、`import` 文の数である。** 別モジュール（`cmd/tei-studio/go.mod`）や、文字列・リフレクションによる参照は数えていない。
- **§9 の分類は「試験が import しているか」だけを見ている。** 試験が**そのパッケージの何を**確かめているか（公開 API の一部だけか、全体か）は読んでいない。**HELPER の7件が「補助として正しい」と断定するのは、名前と使われ方からの推測であり、中身を1行ずつ確かめた結論ではない。**
- **§9.3 の17件は、`internal` の179パッケージのうちである。** `cmd/`・`tools/`・`core/` のパッケージは含めていない。
- **§9.4 の誤りは、私が一度出した数を訂正した記録である。** 28 と 17 のどちらが正しいかは「何を数えるか」で決まり、**本稿は外部テストパッケージからの import を数える側（28）を採る。** 採らなかった側の数（17）も、**別の問い（「別のパッケージから使われているか」）への答えとしては正しい。**
- **§10 の型追跡の数（78・225パッケージの型検査失敗）は、私が2つの実装を試したときの実測である。** **この環境（`golang.org/x/tools` 不在）での結果であり、「TEI の型検査が壊れている」とは書かない**——`go build ./...` も `go test ./...` も通っており、**壊れたのは私の解析器の依存解決**である。
- **§10.2 は `semantic.Attribute.Value` を欠陥と書かない。** 符号化だけが読むのは、欄のコメントが述べる目的（形式の三状態を保つ）どおりである。**他の低頻度欄も同じ形でありうる**——§6 の4件を「効かない欄」と断定しない。
- **§11 の三分類は、私が `plan/design`・`docs` を文字列で検索して見つけた記述に基づく。** **`plan/evidence`・Issue・PR コメント・非公開資料は対象外**であり、**(c)「記述なし」は「どこにも書かれていない」ではなく「この検索範囲で見つからなかった」である。**
- **§11.1 の「(b) が最も危ない」は評価であり、測定ではない。** 読者がどう読むかは測っていない。**私が (b) の文書だけを読んで「動く」と読んだ**という一事例に基づく。
- **§11 の表は `internal/execution` の7関数に限った。** `internal/hook` の `RunSequence` などは §11.2 で名前を挙げたが、**同じ表には入れていない**。
- **§12 は私の方法の弱点を書いた節であり、「RunPlan は未接続」と訂正した節ではない。** **`-execute` の到達はコードの連鎖で確かめたが、実際に `-execute` を実行して効果を観測したわけではない**（実行には実DB・権限環境が要る）。**「到達する」は「動かした」ではない。**
- **§12.2 は `RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md:464` を「古い」と書く。** 同文書の**他の記述**（宣言の欠けの分析など）が古いとは書かない。**私が確かめたのは `-execute` の経路が在ることだけである。**
- **§12.1 の「第二実装」は、`RunStep` が不要だったという主張ではない。** **0件の呼出し元と、先行する `CapabilityStepRunner` の存在という事実**だけを書く。**`RunStep` を残す判断（将来の差し替え等）を排除しない。**
- **この文書の行番号は、`Select-String`（PowerShell）と Python の行分割で一致する値を採った。** **PowerShell の `Get-Content` 配列索引では1行ずれが出た**（同じファイルで `$lines[366]` が367行目、`Select-String` は368行目）。**行番号を引用するときは、2つの方法で一致することを確かめる。**
- **§13 の道具は「到達しない」を結論として出さない。** 実測1,351件の候補の大半は interface 経由の偽陽性であり、**一覧を読んで未接続と結論することはできない**。§13.2 の併用規則（両方が「呼ばれない」と言ったときだけ候補）を守って使う。
- **§13.3 の10事例は、`internal/execution` の関数に限った。** 他のパッケージの関数で同じ検証はしていない。
- **§13.4 の「0件を出した」は、私がこの道具を作る途中で踏んだ誤りである。** **同じ種類の誤りが他の検査にも在るとは書かない。**
- **この文書が引用する行番号は、測定した時点の main のものである。** main が進むと行番号はずれる——**実際に `capability_step.go` の連鎖は 279-281 から 295-297 へ動いた**（他の統合が同ファイルにコードを足したため）。**行番号は場所の目安であり、引用して内容を検証するときは現行 main で読み直す。**
- **§12.2 が「古い」と書いた `RUN_PLAN_AND_UNATTENDED_EXECUTION_DESIGN_2026-11.md` の節は、**本稿と同じ変更で**状態更新（2026-12-09）を足した**——古い本文は書いた時点の事実として残し、その後に配線の現在地を足す形である。**「古い」を「間違い」と読まない。** 同じ変更で `docs/status.md` の実行計画の行も更新した——同の行は「`execution.RunPlan` を呼ぶ本番の呼び出し元は0件のまま（未着手）」と書いたまま `-execute` の配線を載せておらず、**製品の現在地を語る文書こそ、配線のずれが最初に現れる場所**だった。効果の規則の行にも、実行機構（`RunEffect`・`Compensate`）が本番呼出し元0件であることを (a) の形で足した。
