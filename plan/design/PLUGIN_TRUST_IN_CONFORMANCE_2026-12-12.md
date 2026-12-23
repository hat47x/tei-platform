# 適合性と切替に、信頼の段を置く（2026-12-12、historical context）

> 本書と参照先は、PluginPlanにinstall/incomingが存在した期間の設計履歴です。#7155 PR2はPlan内のpackage/trust分岐を撤去し、package eligibilityは`plugin-package-adoption`の境界に戻します。適合性・switchの現在の信頼projectionはこの履歴とは別の契約です。

Issue: [#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)

## 1. 現在地と、この設計が決めること

署名・鍵台帳・失効の材料は、検査入口（`plugin-package-verify`）と決定の入口（`plugin-package-adoption`・`plugin-plan -action install`）に届いた（[PLUGIN_TRUST_INTO_DECISION_2026-12-11.md](PLUGIN_TRUST_INTO_DECISION_2026-12-11.md)）。しかし**総合判断の入口**は届いていない。

- `plugin-package-conformance` は「このパッケージは、この環境で、宣言どおり使えるか」を4段（bytes→declaration→environment→comparison）で並べるが、信頼の材料を受けない。`CheckPackageConformance` も信頼の材料を取らない
- `plugin-package-switch` は target と current の差分を返すが、target の信頼の事実を載せる欄が無い

初回導入者が総合入口だけを使うと、**これから受け入れようとするバイト列が信頼された鍵で署名され、失効していないかを一度も問えない**。

この設計が決めること:

1. 適合性レポートに **`signature` 段**を置き、段の順序を決める
2. **適合性の語彙を増やさない**（段のコードは署名の既存コードを再使用する）
3. 天井（`notEstablished`）を段の追加に追随させる
4. 切替では**許可しない**——target の信頼の事実を `switchable` と別の欄で報告する

## 2. 決定1: `signature` 段は bytes と declaration の間

段の順序は「呼び手が直す順」である（既存の設計）。署名の段は次の位置に置く:

```
bytes → signature → declaration → environment → comparison
```

- **署名の前にバイト列**: 正規形でないバイト列への署名は意味を持たない（署名は正確なバイト列に対するもの）
- **署名の後に宣言と環境**: 鍵が使えない（失効・不一致）パッケージは、そもそも導入してはならない。宣言や環境の適合を先に答えると、**使ってはならないパッケージの宣言適合を読ませる**ことになる

**捨てた選択肢**: bytes 段に署名のコードを混ぜる。バイト水準の拒否と署名の拒否は別の事実であり、混ぜると「正しいバイト列を不可とする理由」が消える（[PLUGIN_TRUST_INTO_DECISION_2026-12-11.md](PLUGIN_TRUST_INTO_DECISION_2026-12-11.md) §2 と同じ理由）。

## 3. 決定2: 段の語彙は署名の既存コードを再使用する

- 段の `codes[]` は、署名の証拠が報告した拒否コード（`SIGNATURE_*`）を**そのまま**載せる
- 適合性の語彙（`CONFORMANCE_*` のような新しいコード）を**作らない**。適合性レポートは「既存の投影を合成し、新しい語彙を足さない」ことが既存の約束である
- 段の `verdict` は既存の4値（`passed`／`failed`／`not-attempted`／`not-applicable`）だけを使う

## 4. 決定3: 問われていない署名は `not-attempted`、拒否は `failed`

- **材料を供給しない呼び手**: 段の `verdict` は `not-attempted`、`codes[]` は空、要約は「問われていない」と述べる。`checked[]` に `signature` は入らず、`notChecked[]` に入る。**`conformant` は変わらない**（attempt した段がすべて通っていれば真）
- **問われて拒否された署名**: `verdict` は `failed`、`codes[]` に署名の拒否コード、`firstFailure` は `"signature"`、`conformant` は `false`
- **問われて通った署名**: `verdict` は `passed`。要約に署名者と束縛の答えを含める（束縛は問われたときだけ）

## 5. 決定4: 天井は合成する投影の天井の和集合で、段の追加に追随する

- 適合性レポートの天井は、合成する投影（verify・**signature**・adoption・switch）の固定天井の和集合である
- `signature` 段はレポートに常に存在する（問われなくても `not-attempted` として現れる）ので、**署名の投影の天井は問いの有無に関わらず和集合に含める**。天井が封筒の中身で動くと「投影を知れば読める」性質を失う（[PLUGIN_SIGNATURE_VERIFY_2026-12-08.md](PLUGIN_SIGNATURE_VERIFY_2026-12-08.md) §9 と同じ理由）
- したがって `publisher-signature`（verify の天井）・`publisher-key-binding`・`revocation`（署名の天井）が並ぶ。**`revocation` は「失効の答え」ではなく「失効の新しさをこの投影は確立しない」の意**である

## 6. 決定5: 切替は許可しない。事実だけを別の欄で報告する

- `plugin-package-switch` は target の信頼の材料を受け、target の信頼の事実を **`targetTrust`** として報告する。欄の形は決定の受け渡しと同じ語（`signature`・`publisher`・`publicKeyFingerprint`・`keyBinding`・`revocationAsked`）——**同じ問いに同じ語**を使う
- **`switchable` は変えない。** 切替の問いは「何が変わるか」であり、「target を信頼できるか」ではない。信頼の事実を `switchable` に畳むと、切替の答えが二つの問いを混ぜることになる
- 拒否された署名でも切替の事実（喪失・追加・再起動）は報告を続ける。**呼び手は `targetTrust.signature` を読んで自分で止める**——止める資格は切替の入口ではなく、導入の入口（install 計画は拒否する）が持つ

**捨てた選択肢**: 切替を拒否する。切替の語彙に署名の拒否コードを足すことになり、適合性で守った「語彙を増やさない」規則を切替で破る。

## 7. 試験で観測すること

- 適合性: 材料なしで `signature` 段が `not-attempted`・`checked` に入らず `notChecked` に入り、`conformant` が変わらないこと
- 適合性: 失効した鍵の材料で `signature` 段が `failed`・`firstFailure:"signature"`・`conformant:false`・`codes[]` に `SIGNATURE_KEY_REVOKED`（適合性の新コードが無いこと）
- 適合性: 通る署名＋台帳で `signature` 段が `passed`、要約に署名者と `bound` が出ること
- 適合性: 天井に `publisher-signature`・`publisher-key-binding`・`revocation` が並び、問いの有無で**同じ**であること
- 切替: `targetTrust.signature` が `refused` でも `switchable` が材料なしのときと同じであること
- 実CLI と実CLI証跡で上の往復を固定すること
