# 結末名と段の飛ばし方の宣言境界（2026-12）

- 状態: **設計候補（未採用）**。空白1は実装・試験まで進み、`main` へ統合した（`internal/hook/outcome_reach.go`、[PR #6623](https://github.com/hat47x/tei-platform/pull/6623)）。空白2は意味の判断待ちである。旧ローコード製品を鏡にして見つけた、TEIの**結末名の宣言面**と**「この段を実行しない」の表現**の空白を、実行コードを根拠に固定する。
- 対応課題: [#1127](https://github.com/hat47x/tei-platform/issues/1127)。関連: [旧ローコード製品のバックエンド構造の受容と拒否](LEGACY_LOWCODE_BACKEND_RECEPTION_2026-11.md)（A1〜A16）、[モデル駆動パターンの保証境界](MODEL_DRIVEN_PATTERN_GUARANTEE_BOUNDARY_2026-11.md)（U1〜U12）。
- 旧製品の識別情報（名称・所在・集計）は公開文書へ書かない（[文書品質 §11.1](../../docs/documentation-quality.md#111-非公開資料を指すときの書き方)）。以下は**観測した構造**と、**現行mainの実行コード**だけを書く。
- 底本: 公開 `tei-platform` の `main`。

## 1. この文書が扱う二つの空白

旧製品の実行時コードを読むと、段（一つのSQL実行の単位）の前後に差し込む処理が、**戻り値の文字列**で全体の流れを制御している。その形をTEIの現行機構と突き合わせると、TEIが**すでに塞いでいる部分**と、**まだ塞いでいない部分**が分かれる。

| 問い | 旧製品の形 | TEIの現状 |
| --- | --- | --- |
| 宣言に無い結末名を名乗ったらどうするか | どの比較にも当たらないので、**黙って「この段を飛ばす」になる** | `hook.ValidateOutcome` が `HOOK_OUTCOME_UNDECLARED` で拒否する。**塞いである** |
| 宣言した結末名を、実際に名乗る実装が存在するか | 確かめる場所が無い。宣言した語を返す実装が同梱に無くても気づかない | **確かめる検査が無い。空白** |
| 「条件が成り立つとき、この段を実行しない」を何で表すか | 宣言に無い語（例: 検査の結果を表す別の語）を返すことで、暗黙に「飛ばす」になる | `on-failure warn` は「失敗したが続行する」であり「実行しない」ではない。**語彙が無い。空白** |

この文書は、上の二つの空白を**名指しし、次のコード変更を特定する**。空白1は設計と実装・試験まで進めた。空白2は意味の判断を待つ。

## 2. 空白1：宣言した結末名が到達可能かを、誰も確かめない

### 2.1 現行の宣言と、名乗る実装

`internal/hook/outcome.go` は結末名を一つの語彙に閉じている。

```go
var NotSatisfiedOutcomes = []string{
	"not-satisfied",
	"not-found",
	"already-exists",
	"value-rejected",
	"rule-rejected",
	"undeclared",
}
```

`ValidateOutcome` は、実装が名乗った名前がこの一覧に載っているかを照合し、載っていなければ `HOOK_OUTCOME_UNDECLARED` を返す。`CommandOutcomeFor` は `not-satisfied` を除く5つを Command の拒否符号へ写す（`not-satisfied` だけは Command 側に対応する拒否符号が無い）。

**では、この6つの名前を実際に名乗る実装は、このリポジトリにどれだけあるか。** `NotSatisfied.Outcome` を設定している非試験のコードを数えると、`internal/hook/reference.go` の3箇所だけであり、そこが名乗るのは `OutcomeUnmet`（`not-satisfied`）と `OutcomeValueRejected`（`value-rejected`）の**2つ**である。

残る4つ（`not-found`・`already-exists`・`rule-rejected`・`undeclared`）は、`CommandOutcomeFor` が写す先を持ち、`NotSatisfiedOutcomes` に載っているが、**このリポジトリの実装は一つも名乗らない。**

この4つのうち `not-found` は、業務上もっとも使われそうな名前である。「読もうとした行が無い」「呼ぼうとした対象が存在しない」は、業務画面でも取込でも日常的に起きる。それが**語彙にはあるのに、名乗る実装が無い。** つまり現状では、行が無いことをフックの結末として報告したい実装を書いても、その報告を通す参照実装が無く、語彙に載っていることだけが根拠になっている。

### 2.2 これは欠陥ではなく、検査の不在である

語彙に名前があることは、その名前を使う実装が存在することを意味しない。参照実装が2つだけ名乗るのは、参照実装が二つの判定しか持たないからであり、それ自体は正しい。

問題は、**「宣言した名前を名乗れる実装が構成に存在するか」を確かめる場所が無い**ことである。帰結は三つある。

1. **語彙を足しても、誰も名乗らないまま通る。** `NotSatisfiedOutcomes` に名前を足す変更は、`ValidateOutcome` の試験（語彙に載る名前を通し、載らない名前を拒む）を通れば統合できる。その名前を実際に返す実装が無くても、検査は止まらない。
2. **語彙から名前を消しても、名乗る実装が無ければ誰も気づかない。** 逆に、名乗る実装があるのに語彙から消すと、その実装は実行時に `HOOK_OUTCOME_UNDECLARED` で落ちる。**落ちるのは実行時であり、宣言の検査時ではない。**
3. **`CommandOutcomeFor` の写像が、使われないまま残る。** 写像の試験は書けるが、その写像を通る実行経路があるかは別である。

`internal/hook/reach.go` は位相・読み取り・提案・呼出し元の到達性を見る（`ReferenceReach` が `after-*` に到達しないこと、宣言した読み取りに値が無ければその位相を評価しないこと等）。**結末名は、この到達性の対象に入っていない。**

### 2.3 次のコード変更（一つに絞る）— 実施済み

**`NotSatisfiedOutcomes` の各名前について、その名前を名乗り得る実装が構成に存在するかを、実行時ではなく構成の検査で確かめる。**

実施した内容（`internal/hook/outcome_reach.go`、試験 `internal/hook/outcome_reach_test.go`）。

- `hook.OutcomeNamer`（`DeclarableOutcomes() []string`）を足した。実装が任意で満たすインタフェースであり、満たさなくてもよい。**満たさない実装は「申告しない」と読み、「名乗らない」と読み替えない。** 読み替えると、実装を足すたびに検査が誤って止まる。
- `hook.VocabularyReachOf(implementations ...Implementation) (OutcomeReach, error)` を足した。語彙の各名前を `Reachable` と `Unreachable` に分ける。**どちらも失敗ではない。**
- `Runner.ConfiguredImplementations()` と `Runner.VocabularyReachOfRunner()` を足した。位相ごとの実装（`ByPhase`）と全体の実装（`Implementation`）の両方を見る。`PhaseOrder` に無い位相の実装は集めない（`RunSequence` が実行時に拒否する位相を、到達性の計算に混ぜない）。
- `ReferenceRule` に `DeclarableOutcomes` を足し、`not-satisfied` と `value-rejected` の2つを申告させた。**この2つが、現行のリポジトリで実際に名乗られる結末名のすべてである。**

**受入（実施済み、実測）**:

| 受入 | 試験 | 結果 |
| --- | --- | --- |
| 語彙の6つのうち、名乗る実装が無い名前を列挙して返す | `TestVocabularyReachOfSeparatesReachableFromUnreachable` | PASS。`not-found`・`already-exists`・`rule-rejected`・`undeclared` の4つが `Unreachable` |
| 語彙に名前を足して実装を足さない変更を検出する | `TestVocabularyReachOfExposesANameAddedWithoutAnImplementation` | PASS（負例） |
| 語彙の外の名前を名乗る実装を、実行より先に止める | `TestVocabularyReachOfRefusesANameOutsideTheVocabulary` | PASS。`HOOK_OUTCOME_UNDECLARED` |
| 申告しない実装を「名乗らない」と読み替えない | `TestVocabularyReachOfCountsSilentImplementations`・`TestVocabularyReachOfWithoutNamersReportsEverythingUnanswered` | PASS（`Silent` と `Namers` を分けて返す） |
| 参照規則が名乗る名前を固定する | `TestReferenceRuleDeclaresTheOutcomesItActuallyNames` | PASS |
| 位相ごとの実装を重複させずに集める | `TestRunnerConfiguredImplementationsDeduplicates` | PASS |
| `PhaseOrder` に無い位相の実装を混ぜない | `TestRunnerReachIgnoresAPhaseOutsideTheOrder` | PASS（負例） |
| **語彙と実装の対応を CI で固定する** | `TestVocabularyReachPinsTheCurrentPairing` | PASS。出荷構成の `ReferenceRule` を渡し、到達する2つと到達しない4つを固定する |

**変異で確かめたこと（二つ）**:

1. `ReferenceRule.DeclarableOutcomes` から `OutcomeValueRejected` を落とすと `TestReferenceRuleDeclaresTheOutcomesItActuallyNames` が `declared=[not-satisfied], want [not-satisfied value-rejected]` で FAIL する。申告と実装のずれが検査で止まることを実測した。落とした宣言を戻すと PASS に戻る。
2. `NotSatisfiedOutcomes` に `provenance-conflict` を足し、その名前を名乗る実装を足さないと、`TestVocabularyReachPinsTheCurrentPairing` が `unreachable=[... provenance-conflict], want [...]` で FAIL する。**語彙だけを足す変更が CI で止まることを実測した。** 足した名前を戻すと PASS に戻る。

`VocabularyReachOf` 自体は失敗しない（二つの一覧を返すだけである）。CI で固定するのは `TestVocabularyReachPinsTheCurrentPairing` であり、**対応が変わったときに人の確認を要求する**ための試験である。到達しない名前があることを CI の失敗にはしない。

**試験が実装の欠陥を一つ見つけた。** 最初の実装は、集めた実装を `map[Implementation]bool` の鍵にしていた。`Implementation` の値はスライスを持つ構造体でもよく（試験の `testNamer` がそう）、比較できない型を鍵にすると panic する。`reflect.TypeOf(x).Comparable()` で先に判定する形へ直し、比較できない実装は重複を残す（名前は集合なので到達性の答えは変わらない）。この判断は `TestRunnerConfiguredImplementationsToleratesUncomparableValues` で固定した。

- **やらないこと**: 6つの名前すべてに実装を足すこと。参照実装が持たない判定を、検査を通すためだけに作らない。
- **やらないこと**: `Unreachable` が空でないことを CI の失敗にすること。語彙は名乗ってよい名前の**上限**であり、下限ではない。

停止条件: 到達しない名前の列挙を「語彙の欠陥」と読み替えて語彙を削った場合は停止する。

## 3. 空白2：「この段を実行しない」を表す語が無い

### 3.1 旧製品で観測した形

旧製品は、段の前後に差し込む処理の戻り値を三つの語で読む。`OK` は続行、`ERROR` と `ALLPASS` は全体を止める。**どの比較にも当たらない語は、その段を実行せず次の段へ進む。**

ところが、同梱のアプリ側の処理が実際に返す語には、この三つに無いものがある。それが「飛ばす」として働くのは、`OK` でも `ERROR` でも `ALLPASS` でもないため、二つの条件を素通りして次の段へ落ちるからである。**つまり「この段を実行しない」は、語彙に無い語を返すことで暗黙に表現されている。**

さらに、差し込みが配列のときは先頭から順に実行し、`OK` 以外が返った時点で残りを実行しない。したがって**「この段を飛ばす」と「後続の差し込みを止める」が、一つの語に重なっている。**

### 3.2 TEIに何が無いか

TEIの `hook.NotSatisfiedOutcomes` は**拒否**の名前を持つ。`on-failure warn` は**失敗したが続行する**を表す。

**「この段を実行しない」を表す語彙は、実は既に三つある。** ただし、どれも今回の問いにそのままは当たらない。区別を先に固定する。

| 既にあるもの | どこにあるか | 何を表すか | 今回の問いに当たるか |
| --- | --- | --- | --- |
| `PhaseReport.Skipped` | `internal/hook/reach.go` | その**実行境界が原理的に到達しない**位相（参照実行の `after-*` など） | **当たらない。** 到達しないのは実行境界の性質であり、業務条件の判断ではない |
| `PhaseReport.NotEvaluated` | 同 | **到達しうるが前提が欠けた**位相（宣言した読み取りに値が無い等） | **当たらない。** 前提の欠落であり、条件の不成立ではない |
| `SequenceResult` の `Executed`・`Warned`・`Refused` | `internal/hook/sequence.go` | 実行した・警告して続行した・止まった | **当たらない。** 「条件が成り立たないので実行しなかった」を入れる場所が無い |

**したがって空白は「記録の欄が無い」ことではなく、次の二点である。**

1. **業務条件による「実行しない」を、フックが答えとして返す語が無い。** `Skipped`・`NotEvaluated` はどちらも**呼出し側の状況**（到達範囲・前提の欠落）を表す欄であり、フック自身が「条件が成り立たないので、この段は実行しない」と答える語ではない。フックの結末名（`NotSatisfiedOutcomes`）は拒否の語彙であり、ここに「実行しない」を混ぜると案C（拒否・警告・飛ばすが混ざる）になる。
2. **後続の差し込みを正常に止める語が無い。** `Refused` は不成立または実行の失敗で止まった場合であり、正常な判断で止める語ではない。

### 3.3 追加で確認したこと：`RunSequence` は実行経路に接続していない

上の三つを確かめる過程で、**`RunSequence` に本番の呼出し元が無い**ことを確認した。`internal/hook` の外からの呼出しは 0 件で、参照はすべて試験と設計文書である。

これは既に記録されている。`DESKTOP_STUDIO_HOST_INTEGRATION_DESIGN.md` の DS-07 は、`RunSequence` が位相順・warn 継続・停止位置を**Go の局所試験で固定した**と書いたうえで、「**ただしCLI/Studio実行経路への呼出しは未接続**」と明記している。

**この事実は、空白2の判断に効く。** 位相を順に実行する経路そのものが本番に繋がっていないなら、「この段を実行しない」を `SequenceResult` に足しても、**足した欄を読む本番の消費者がまだ居ない。** つまり案Bは、記録の欄を足す設計としては正しいが、**足しても誰も読まない期間が続く。**

実際に使われている入口は別にある。`RunBeforeChange`・`RunAfterChange`（各2件）・`RunReachable`（5件）・`RunRows`（1件）が本番から呼ばれている。**どの入口が「段を飛ばす」を必要とするかを、`SequenceResult` ではなく、これらの入口の返す `PhaseReport` で考えるべきである。**

### 3.4 次のコード変更（設計判断を先に決める）

この空白は、コードより先に**意味の判断**が要る。次の三つのどれを採るかを決めるまで、実装しない。

| 案 | 内容 | 代償 |
| --- | --- | --- |
| **案A** | 「この段を実行しない」はフックの語彙に入れない。規則の前提（`required-if` など）と能力の入力で表し、フックは常に実行する | 旧製品の「条件付きの段」を、フックではなく規則へ移す書き換えが要る。**現行の語彙を増やさない** |
| **案B** | `SequenceResult` に「条件が成り立たないため実行しなかった」を記録する欄を足す。語彙 `NotSatisfiedOutcomes` は変えない | 記録が一つ増える。**ただし `RunSequence` は本番未接続なので、足した欄を読む消費者が当面いない**（§3.3） |
| **案C** | フックの語彙に「この段を飛ばす」を足す | **採らない。** 拒否・警告・飛ばすが一つの語彙に混ざり、旧製品と同じ「知らない語が意味を持つ」形へ戻る |

推奨は**案A**である。理由は三つある。

1. TEIが既に「規則は一つの意味の正本に複数の実現が適合し得る」を持ち、条件付きの実行を規則の前提で表せる。
2. 案Bは記録の欄を足すが、`RunSequence` が本番未接続のため、**当面読まれない欄**になる（§3.3）。
3. 実際に使われている `RunReachable` は、既に「評価しなかった」を `NotEvaluated` と理由で返す。**条件付きの実行を規則で表せば、この経路がそのまま「条件が成り立たなかった」を理由付きで返せる。**

案Bを採る条件は、案Aで表せない具体例が1件出たときである。そのときは `RunSequence` を本番へ繋ぐ作業と合わせて行う（繋がずに欄だけ足さない）。

### 3.5 案Aで閉じられるかを、いま確かめる（実施済み）

案Aは「条件付きの実行を規則の前提で表せるか」に掛かっている。**規則の前提が、能力の実行を止める経路に実際に繋がっているかを確かめた。**

確かめたこと（`internal/operations/surface.go`・`internal/semantic/model.go`・`internal/validation`）:

- 導出`update` は `Preconditions`（規則）を操作面に載せる。
- 規則の種類は `ValidationKinds` に閉じており、`required-if` は「属性が値を持つとき、別の属性も値を持つ」を表す。
- **規則の判定結果は業務結果として返る**（`Tri`）。実行を止めるかは、判定を読む消費者の判断である。

この三つから、案Aは**表現としては成立する**。条件付きの実行は「規則で条件を書き、判定を読んだ呼出し側が段を実行しない」形で表せる。

**ただし、案Aには代償が一つある。** 規則で表すと、「段を実行しなかった」ことは `PhaseReport` に出ない。呼出し側が規則の判定を読んで自分で判断するため、**「実行しなかった理由」が二箇所（規則の判定と、段の実行記録）に分かれる。**

これは停止条件に触れるか。§3.4 の停止条件は「外したことが読めないままにした場合」であり、案Aでは**規則の判定として読める**ので、触れないと判断する。ただし、規則の判定と段の実行記録を突き合わせる検査が要る。

**次のコード変更（案Aを採る場合の最小の一歩）**:

- 対象: `internal/operations/surface.go` の `Preconditions` と、`internal/execution/runplan.go` の `StepResult`。
- 内容: 計画の各段について、**その段が読む規則の判定を `StepResult.Detail` に写す**。段を実行しなかった場合も、規則の判定（成立・不成立・判定できない）を理由として残す。
- 受入: 規則が不成立の段を飛ばした計画で、`StepResult.Status` が「実行した」ではなく、`Detail` に規則の判定と段を飛ばしたことが残ることを試験で固定する。
- **やらないこと**: `StepResult.Status` に新しい状態語を足すこと。現行の語は `resolved`・`blocked`・`failed`・`unresolved` の四つであり、段を飛ばしたことは `Detail` で表せる（`blocked` の `Detail` に理由を書く形が既にある）。新しい語を足すかは、`Detail` で足りない具体例が出たときに決める。

この一歩は案Aを採る決定を前提にする。**決定より先に実装しない**（§3.4）。

## 4. 三製品の対照で確かめたこと

同じ問いを三製品に当てると、次のようになる。**X-TEAとLANSAの欄は既存の非公開調査の結論であり、この文書は結論を変えない。** 旧製品の欄は今回の観測である。

| 問い | X-TEA | LANSA | 旧製品 | TEIの現在地 |
| --- | --- | --- | --- | --- |
| 差し込みは何で指すか | イベント名 | トリガ点の名前 | **評価される式の文字列** | 位相・読み取り・提案を型で持つ宣言 |
| 宣言に無い結末名 | 終了コードで読む | `NEXT`／`ERROR`／`ACCEPT` | **黙って「この段を飛ばす」** | `HOOK_OUTCOME_UNDECLARED` で拒否する |
| 宣言した結末名の到達性 | ― | ― | **確かめない** | 語彙と実装の対応を読む（本日実装） |
| 「この段を実行しない」 | 終了コードで呼出し元が決める | `ACCEPT` で後続の規則を飛ばす | **語彙に無い語を返して暗黙に表す** | **フックの語彙には無い。** ただし `Skipped`・`NotEvaluated` は「呼出し側の状況」として既にあり、業務条件の判断とは別物（§3.2） |

**両端が同じ形をしている点が要点である。** 旧製品は「語彙に無い語が意味を持つ」ことで段を飛ばし、TEIは「語彙に無い語を拒否する」ことでそれを塞いだ。塞いだ結果として、**「飛ばす」を表す正規の手段が無くなった。** これは後退ではなく、表現を規則へ移すべきだという signal である。

**ただし、TEIに「実行しなかった」を記録する欄が一つも無いわけではない。** `PhaseReport` は `Skipped`（到達しない）と `NotEvaluated`（前提が欠けた）を分けて持つ。この二つは**呼出し側から見た状況**であり、フックが業務条件で下した判断ではない。この区別を崩さずに、業務条件の判断をどこへ置くかが、§3.4 の判断である。

## 5. この文書が主張しないこと

- 旧製品の実機動作を観測していない。コードの読みに基づく構造の記述である。
- 旧製品の欠陥をTEIの欠陥と読み替えない。空白1・2は、TEIが同じ形を持ち込まないための**検査と語彙の不足**であり、製品の不成立ではない。
- 語彙に載る4つの名前を「使われていないから不要」と判定しない。語彙は名乗ってよい名前の上限であり、実装は構成ごとに違う。
- 案A・B・Cの採否は決めていない。案Aを推奨する理由と、案Cを採らない理由を書いた。
- `Skipped`・`NotEvaluated` を「今回の問いの答えが既にある」と読み替えない。これらは呼出し側の状況であり、フックが業務条件で下した判断ではない。
- `RunSequence` が本番未接続であることは、この文書の発見ではなく既存の記録（`DESKTOP_STUDIO_HOST_INTEGRATION_DESIGN.md` DS-07）の再確認である。

## 6. 次の担当へ渡すもの

| 渡すもの | 宛先 | 何を確かめれば閉じるか |
| --- | --- | --- |
| 空白1の構成検査 | フック境界の担当 | 語彙と実装の対応を読み取り専用で返し、語彙だけを足す変更を負例で検出する。**実装・試験とも `main` に統合済み** |
| 空白2の意味判断（案A/B/C） | 意味の受理の担当 | 案Aで表せない具体例が1件あるか。無ければ案Aで閉じる。案Bを採るなら `RunSequence` の本番接続と合わせる |
| 旧製品の構造の追加記録 | 受容と拒否の文書 | A1〜A8に載らない構造（差し込みの式評価、結末名の暗黙の意味）を、同じ粒度で追記する。**A9〜A17 として追記済み** |
