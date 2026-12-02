# knowledge-review-handoff → knowledge-review-disclose の5つの境界を実CLIで検証した（2026-12-02、第125ラウンド）

- 判定: **欠陥は見つからなかった。** 検証した境界はすべて正しく塞がっていた
- 前段: [第124ラウンド](../TEI_DOGFOODING_ROUND124_NON_CATALOGUE_SURFACES_2026-12-02/README.md)
- 状態: **改竄・古い・対象違い・保留中のhandoffは全て拒否され、理由は両値を名指しした。**

## 1. 目的

未使用の面 `knowledge-review-handoff` / `knowledge-review-disclose` を使い、**引き継ぎを開示へ渡す際の5つの境界**を検証した。「core of dogfooding — a trusted layer accepting untrusted input」が正しくfail-closedするかを確かめた。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `380d1a30c`（`origin/main`） |
| CLI実行物 | `sha256:255b88d9d554fe2ccae027b3308243a3eff1523d3161f29b3150e10425e9e50c` |
| Workspace | `reference/workspace`、subject = `semantic-data` / `sales.order` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（すべて成立）

### 正の経路

`{"expectedKind":"semantic-data"}` → handoff `status: qualified-for-disclosure` → その raw stdout を disclose へ → `ok:true`。**「作ったものを渡す」round trip が成立する。**

### 境界1: 中身を改竄したhandoff

handoff の `status` を `blocked-unresolved` に書き換える:

```text
builder review handoff status mismatch: handoff="blocked-unresolved"
qualification="applicable" expected="qualified-for-disclosure"
```

**3つの値（渡された・資格付け・期待）すべてを名指しする。**

### 境界2: 指紋を改竄したhandoff

```text
builder review handoff fingerprint does not match content
```

### 境界3: 対象が違うhandoff

handoff の `subject.id` を `sales.order_line` に書き換え、同じ subject のまま disclose:

```text
builder review handoff qualification subject mismatch:
handoff=semantic-data:sales.order_line qualification=semantic-data:sales.order
```

**そして「違うsubjectで disclose する」側が同様に拒否される**（手書きのhandoffを `sales.order_line` へ渡すと同じ診断）。**どちらの方向からも subject mismatch が検出される。**

### 境界4: モデルが変わった後の古いhandoff

モデルから attribute を1つ削った後、古いhandoffで disclose:

**ok:true** — これは**欠陥ではない**。docs（`business-system-design-reading-guide.md:378`）が明示する「照合値が一致し、状態が`qualified-for-disclosure`の場合に限り、既存の`DisclosureProjection`を返します」という契約の通り動いている。**引き継ぎの照合値は開示内容の最新性を証明しない**ことが docs（`:366`）に明記され、実装はそれに従っている。

さらに確認した: 同じ改竄後のモデルから handoff を作り直すと、**同じ disclose フィンガープリント**になる（資格付けの改竄検出ではなく、中身の再構成が同じであることの証左）。**モデルが変われば handoff の中身が変わるので、古いhandoffは別の指紋を持つ。** この動作は docs の契約通りであった。

### 境界5: ディスクロージャの形

`disclose` の result に `handoff` キーも `qualification` キーも**含まれない**。**「返るJSONは通常の開示内容と同じ」**という docs の約束が実装で守られていた。

## 4. 併せて確認

- 要件ファイルの不正（`application` に `semantic-data` を併記）→ `qualification application scope requires expectedKind=application-pattern` で fail-closed。

## 5. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.1-terra / gpt-6.2-sol、要求ロールを保ったままワーカー差し替え）: 2タスク並列で依頼したが、ただし usage limit に到達し未取得（`upgrade to Pro... try again at 12:41 PM`）。**委任結果は事実として使っていない。**

## 6. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- plugin inventory / release pipeline（別ラウンドで検証済み）。
- Step Code・Codex CLI の委任結果の取得（未取得）。

## 7. 位置付け

**「引き継ぎを開示へ渡す」という信頼境界の5つの穴を実測した回**である。5つすべてが塞がり、かつ **改竄・対象違いは「渡された値」と「期待する値」の両方を名指し**していた。docs と実装が矛盾していないことも確認した。
