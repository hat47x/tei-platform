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

TEIの `hook.NotSatisfiedOutcomes` は**拒否**の名前を持つ。`on-failure warn` は**失敗したが続行する**を表す。しかし次の二つが無い。

| 表したいこと | 現行の受け皿 | 何が足りないか |
| --- | --- | --- |
| 条件が成り立つとき、この段を**実行しない**（失敗ではない） | 規則の前提、または能力の入力で表すのが筋 | **フックの語彙には無い。** 「実行しなかった」を「合格した」と読ませない記録も無い |
| 後続の差し込みを**止める**（この段は実行する） | `SequenceResult.Refused` は失敗で止まった場合だけ | 正常に止める語が無い |

`SequenceResult` は `Executed`・`Warned`・`Refused` の三つを持つ。`Refused` は「不成立または実行の失敗で止まった位相」である。**「条件が成り立たないので実行しなかった位相」を入れる場所が無い。**

### 3.3 次のコード変更（設計判断を先に決める）

この空白は、コードより先に**意味の判断**が要る。次の三つのどれを採るかを決めるまで、実装しない。

| 案 | 内容 | 代償 |
| --- | --- | --- |
| **案A** | 「この段を実行しない」はフックの語彙に入れない。規則の前提（`required-if` など）と能力の入力で表し、フックは常に実行する | 旧製品の「条件付きの段」を、フックではなく規則へ移す書き換えが要る。**現行の語彙を増やさない** |
| **案B** | `SequenceResult` に `Skipped` を足し、「条件が成り立たないため実行しなかった」を記録する。語彙 `NotSatisfiedOutcomes` は変えない | 記録が一つ増える。「実行しなかった」を「合格した」と読ませないための語であり、拒否の語彙とは別に置く |
| **案C** | フックの語彙に「この段を飛ばす」を足す | **採らない。** 拒否・警告・飛ばすが一つの語彙に混ざり、旧製品と同じ「知らない語が意味を持つ」形へ戻る |

推奨は**案A**である。理由は、TEIが既に「規則は一つの意味の正本に複数の実現が適合し得る」を持ち、条件付きの実行を規則の前提で表せるからである。案Bは、案Aで表せない具体例が出たときに限って採る。

## 4. 三製品の対照で確かめたこと

同じ問いを三製品に当てると、次のようになる。**X-TEAとLANSAの欄は既存の非公開調査の結論であり、この文書は結論を変えない。** 旧製品の欄は今回の観測である。

| 問い | X-TEA | LANSA | 旧製品 | TEIの現在地 |
| --- | --- | --- | --- | --- |
| 差し込みは何で指すか | イベント名 | トリガ点の名前 | **評価される式の文字列** | 位相・読み取り・提案を型で持つ宣言 |
| 宣言に無い結末名 | 終了コードで読む | `NEXT`／`ERROR`／`ACCEPT` | **黙って「この段を飛ばす」** | `HOOK_OUTCOME_UNDECLARED` で拒否する |
| 宣言した結末名の到達性 | ― | ― | **確かめない** | **確かめない（空白1）** |
| 「この段を実行しない」 | 終了コードで呼出し元が決める | `ACCEPT` で後続の規則を飛ばす | **語彙に無い語を返して暗黙に表す** | **語彙が無い（空白2）** |

**両端が同じ形をしている点が要点である。** 旧製品は「語彙に無い語が意味を持つ」ことで段を飛ばし、TEIは「語彙に無い語を拒否する」ことでそれを塞いだ。塞いだ結果として、**「飛ばす」を表す正規の手段が無くなった。** これは後退ではなく、表現を規則へ移すべきだという signal である。ただし移す先が決まっていない。

## 5. この文書が主張しないこと

- 旧製品の実機動作を観測していない。コードの読みに基づく構造の記述である。
- 旧製品の欠陥をTEIの欠陥と読み替えない。空白1・2は、TEIが同じ形を持ち込まないための**検査と語彙の不足**であり、製品の不成立ではない。
- 語彙に載る4つの名前を「使われていないから不要」と判定しない。語彙は名乗ってよい名前の上限であり、実装は構成ごとに違う。
- 案A・B・Cの採否は決めていない。案Cを採らない理由だけを書いた。

## 6. 次の担当へ渡すもの

| 渡すもの | 宛先 | 何を確かめれば閉じるか |
| --- | --- | --- |
| 空白1の構成検査 | フック境界の担当 | 語彙と実装の対応を読み取り専用で返し、語彙だけを足す変更を負例で検出する |
| 空白2の意味判断（案A/B/C） | 意味の受理の担当 | 案Aで表せない具体例が1件あるか。無ければ案Aで閉じる |
| 旧製品の構造の追加記録 | 受容と拒否の文書 | A1〜A8に載らない構造（差し込みの式評価、結末名の暗黙の意味）を、同じ粒度で追記する |
