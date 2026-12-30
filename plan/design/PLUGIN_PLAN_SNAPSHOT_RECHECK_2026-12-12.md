# 計画の事実集合を、現在の宣言と照合する（2026-12-12、v0 proposal）

> **当時のv0出力の設計記録です。** #7155 PR2では `install` と incoming snapshot/trustをPlanから除き、未実在SettingsVersionも除去しました。実装されたRecheck v1は6語（declaration/source fingerprint/source provenance/plugin lock/target lock/permission）の比較で、`tei.cli.plugin-plan-recheck/v1` と `tei.operations.plugin-plan-recheck/v1` を出します。v0とv1の保存planを相互移行する互換shimはありません。歴史的実測rawは変更しません。

Issue: [#2550](https://github.com/hat47x/tei-platform/issues/2550)・[#2553](https://github.com/hat47x/tei-platform/issues/2553)・[#4377](https://github.com/hat47x/tei-platform/issues/4377)

## 1. 現在地と、この設計が決めること

`plugin-plan` は読み取り専用の計画を返し、その `snapshot`（`PlanSnapshot`）は「適用側が適用前に再照合し、一項目でも動いていれば何も変えない（#2550）」という**受け渡し物**である。前の増分で、snapshot は incoming の定義指紋・実バイト列の digest・信頼の事実（`not-asked`／`verified`／`refused`、署名者、鍵指紋、束縛、失効を問うたか）まで運ぶようになった。

しかし今日、**snapshot を読む製品コードはない**（参照は試験だけ）。計画自身の `digest` も、それを使う検査が見つからない。つまり受け渡し物は出来ているのに、**「今も同じか」を答える入口が無い**。

この設計が決めること:

1. 記録した snapshot と現在の snapshot を項目ごとに比べ、**閉じた語彙の移動**として返す
2. 記録した計画が**自身の内容と一致するか**（`digest`）を検査する
3. 照合が**何であるか／何でないか**を決める

## 2. 決定1: 移動は閉じた12語で、決定論的な順に並べる

比べる項目と、その語:

| 語 | 比べる値 |
| --- | --- |
| `settings-version` | `settingsVersion`（現状は nil 同士） |
| `declaration-fingerprint` | `declarationFingerprint` |
| `source-fingerprint` | `sourceFingerprint` |
| `plugin-lock-fingerprint` | `pluginLockFingerprint` |
| `permission` | `permission`（現状は `"unknown"` 同士） |
| `incoming-definition-fingerprint` | `incoming.definitionFingerprint` |
| `incoming-artifact-digest` | `incoming.artifactDigest` |
| `incoming-trust-signature` | `incoming.trust.signature` |
| `incoming-trust-publisher` | `incoming.trust.publisher` |
| `incoming-trust-key-fingerprint` | `incoming.trust.publicKeyFingerprint` |
| `incoming-trust-key-binding` | `incoming.trust.keyBinding` |
| `incoming-trust-revocation-asked` | `incoming.trust.revocationAsked` |

- **並びは語の辞書順で固定**する。同じ記録と同じ現在の事実から、毎回同じ並びが出る
- 各行は `field`・`recorded`・`current` を持つ。**値は文字列で、`null` は `""` と区別しない**——計画の snapshot は「無い」と「空」を区別して読ませない設計であり（`omitempty`）、照合で新しい区別を導入しない
- **incoming の欄は、両方に incoming があるときだけ比べる。** 記録に incoming がある計画（install）は、現在の事実を組み立てるために**同じ入力を要求する**（`-package` と信頼材料）。入力が無ければ照合は引数エラーであり、「動いた」ではない

## 3. 決定2: 現在の事実は、計画を作ったのと同じ経路で組み立てる

- 現在の snapshot は **`PluginPlan` を今の事実で呼び、その `snapshot` を読む**。snapshot を組み立てる第二の実装を作らない
- 計画が今の事実で**拒否される**場合でも snapshot は返る（未知の環境・不正な action・incoming の欠落だけがエラー）。**「動いた」と「作れない」を区別する**
- 記録した計画の `requested.action` と `environment` を読み、同じ action・同じ環境で組み立てる。**記録と違う action で照合しない**

## 4. 決定3: 計画自身の digest を検査する

- 記録した計画は `digest` に自身の内容のハッシュを持つ。**`digest` を空に戻して再計算した値と一致しなければ、照合は拒否する**（`INVALID_PLAN_DIGEST`）
- これは「渡された計画が、計画として作られたものか」の検査であり、**計画の内容が正しいことの検査ではない**——内容の正しさは snapshot の照合が答える

## 5. 決定4: 照合は適用しない・再決定しない・許可しない

- **適用しない。** 照合は読み取り専用であり、Source・設定・データ・Artifactを変えない。適用は #2550/#2553 の資格ある入口である
- **再決定しない。** 計画を作り直して「ではこうしましょう」とは言わない。出すのは移動だけである
- **許可しない。** `matches:true` は「記録した事実が今も同じ」であり、「適用してよい」ではない。`notEstablished[]` に `apply`・`permission-grant`・`runtime-authority`・`consumer-adoption`・`install-or-enable` を毎回列挙する
- **移動は拒否ではない。** 移動は「適用すると危うい理由」であり、照合の答えは `ok:true` のまま返る（`matches:false` と `moved[]`）

## 6. 何を確立し、何を残すか

確立する:

- snapshot の項目別照合（12語・決定論的順）と、同じ経路での現在の事実の組み立て
- 計画自身の digest 検査と、その不一致の拒否
- 「照合は適用ではない」ことを、語彙（`notEstablished`）と `authorityLimits` で示す

残す（他Owner）: 適用（#2550/#2553）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）。

## 7. 試験で観測すること

- 同じ事実で照合すると `matches:true`・`moved:[]`
- 信頼材料を「検証済み」から「失効」に変えると、`incoming-trust-signature` が移動として現れ、`recorded:"verified"`・`current:"refused"` が読める
- incoming を欠いた照合（install の記録に `-package` を渡さない）は引数エラーであり、移動ではない
- 記録した計画の `digest` を書き換えると `INVALID_PLAN_DIGEST` で拒否される
- 移動があっても `ok:true` のまま返り、`notEstablished[]` に `apply` が残る
- 実CLIで往復を固定する
