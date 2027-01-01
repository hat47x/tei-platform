# 信頼の証拠をverify/adoptionへ渡す（2026-12-11、historical proposal）

> **本書のPlan install経路・incoming snapshot提案は現行契約ではありません。** #7155 PR2では`plugin-plan -action install`、`Incoming`、Plan内署名/信頼事実を撤去し、package eligibilityは`plugin-package-adoption`が担います。検証・信頼の実際の供給境界はverify/adoptionの現在のCLI契約を参照し、歴史的raw証拠は当時の観測としてそのまま保全します。

Issue: [#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)・[#2550](https://github.com/hat47x/tei-platform/issues/2550)

## 1. 現在地と、この設計が決めること

署名の検査（`plugin-package-verify`）・鍵台帳の束縛・失効の拒否は実装され、証跡も積んだ。しかし**決定の入口**は信頼材料を受けない。

- `plugin-plan` の install は `-package` を受けるが `-signature`／`-trusted-key(s)`／`-revocations` を受けない
- `plugin-package-adoption` も同じ材料を受けない
- `planInstall` は `incoming.Verified`（バイト水準）だけを見て `incoming.Signature` を読まない。**鍵が失効して署名が `refused` になったパッケージでも install 計画が作れる**
- `PlanSnapshot`（適用側が再照合する事実集合）は incoming の指紋も信頼の事実も持たない。install の incoming は宣言に含まれないため、適用側は「同じ信頼材料の下で作られた計画か」を再照合できない

この設計が決めること:

1. 問われて拒否された署名の下で、決定（計画）を作らない
2. 信頼の事実は、**与えられた問いにだけ**答える（問いの記録と答えを分ける）
3. 適用への受け渡しは `PlanSnapshot` に置く。スナップショットは**事実であり許可ではない**
4. 信頼の証拠は **Lock に載せない**——理由を定める

## 2. 決定1: 問われて拒否された署名の下で決定を作らない

- `planInstall` は incoming の**バイト水準検証**だけでなく、**問われた署名の答え**を見る。署名が問われて `refused` なら、計画は作らず `incoming-signature-refused` の理由を返す
- **問われていない署名は、拒否されていない。** `-signature` を供給しない呼び手には今までどおり計画を作り、`publisher-signature` は天井（`notEstablished[]`）に残る——**問いを省いたことが拒否として現れない**のと同じ理由で、答えてもいないことを拒否とも読ませない
- 理由コードは計画語彙の閉じた集合に一つ足す（`incoming-signature-refused`）。署名語彙の拒否コードは計画語彙へ**写さない**——計画の理由は「なぜこの計画を作らないか」であり、署名の拒否理由そのものではない（呼び手は検証の封筒で署名の理由を読む）

**捨てた選択肢**: `verified:false` と同じく「バイト水準の拒否」に合流させる。失効した鍵のパッケージはバイト水準では正しい——**正しいバイト列を不可とする理由は署名の層にだけある**ので、区別できる理由コードを持つ。

## 3. 決定2: 問いの記録と答えを分ける

`PlanSnapshot` に載る incoming の信頼の事実:

```json
"incoming": {
  "definitionFingerprint": "…",
  "artifactDigest": "sha256:…",
  "trust": {
    "signature": "not-asked",
    "publisher": "…",
    "publicKeyFingerprint": "sha256:…",
    "keyBinding": "bound",
    "revocationAsked": false
  }
}
```

- **`trust.signature` は「問いの記録」であり、値は `not-asked`／`verified`／`refused` の3つだけ。** 署名欄が無い（問いが無い）ことを `not-asked` として明示する——適用側は「信頼を問わずに作られた計画」と「信頼の情報が欠けた計画」を区別できる必要がある
- **`publisher` と `publicKeyFingerprint` は、問われたときだけ載る。** 問われていない計画に署名者の名前を書くと、**問いを省いた計画が署名済みに見える**
- **`keyBinding` は、台帳または反復フラグを供給したときだけ現れる**（`bound`／`unbound`）。供給なしは欄なし——既存の規則と同じ
- **`revocationAsked` は問いの記録**（真偽のみ）。失効の答えそのものは検証の封筒にあり、計画は複製しない
- `artifactDigest` は**実際に読んだバイト列のダイジェスト**（`bytesDigest`）。指紋と併記することで、適用側は「同じ定義・同じバイト列だったか」を再照合できる

## 4. 決定3: スナップショットは事実であり、許可ではない

- 適用側（#2550/#2553）は、`snapshot` の事実を**再照合**し、一項目でも動いていれば何も変えない——既存の `PlanSnapshot` の契約をそのまま使う
- **`trust.signature:"verified"` は「この計画を作ったときに署名が通った」という事実であり、「今も信頼できる」「適用してよい」ではない。** 適用の適格性は適用側の問いである
- したがって計画は `authorityLimits` に信頼の限界を一行足す: 署名が通ったことは**導入の許可ではない**

## 5. 決定4: 信頼の証拠は Lock に載せない

**信頼は呼び手に相対的であり、Lock は共有される。**

1. 同じパッケージを、鍵Aを信頼する呼び手と鍵Bを信頼する呼び手が別々に検査する。Lockは一つであり、両者の信頼は両立しない。**Lockに「信頼済み」を書くと、片方の呼び手の信頼を全員に配ることになる**
2. Lockは解決の記録である（どのPluginがどの版で選ばれたか）。**誰が署名したかは解決の問いではない**——同じ解決結果が別の署名者から来ても、解決は同じである
3. Lockに信頼を載せると、**読む者が問いを省く**。「Lockが信頼済みと言っている」は、呼び手が自分の信頼集合を供給したことの代わりにならない

残す（`notEstablished[]` に残り続けるもの）: `publisher-key-binding` の台帳正当性・`revocation-freshness`・`install-or-enable` の適用。

## 6. 何を確立し、何を残すか

確立する:

- install 計画が信頼材料を受け、**問われて拒否された署名では計画を作らない**こと
- `PlanSnapshot.incoming.trust` の語彙（`not-asked`／`verified`／`refused`、署名者と鍵の指紋、束縛、失効を問うたか）
- 導入判断（`plugin-package-adoption`）が同じ信頼材料を受け、同じバイト列を同じ材料で問えること（**adoptionの答えと天井は不変**）

残す（他Owner）: 計画の適用（#2550/#2553）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）。

## 7. 試験で観測すること

- 失効した鍵の署名を供給した install 計画が、`incoming-signature-refused` で拒否されること
- **署名を供給しない** install 計画は作られ、`snapshot.incoming.trust.signature` が `"not-asked"` であること（**問いを省いた計画が署名済みに見えない**）
- 通る署名＋台帳の install 計画が作られ、`signature:"verified"`・`publisher`・`publicKeyFingerprint`・`keyBinding:"bound"` が載ること
- 台帳を供給しない計画では `keyBinding` 欄が現れないこと（**問われていない束縛は答えない**）
- 実CLIで、`plugin-plan -action install -revocations` の拒否（exit 0 の観測）と、`plugin-package-adoption -signature -revocations` の `verification.signature.status:"refused"`＋adoptionの答えの不変
- 実PostgreSQL証跡で、実DB読みと同じWorkspace・同じバイナリで上の往復が成立すること
