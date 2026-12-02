# plugin-inventory が宣言済み・未選択・未解決を区別し、影響を狭めることを実CLIで検証した（2026-12-02、第130ラウンド）

- 判定: **欠陥は見つからなかった。** 検証した区別はすべて立っていた
- 前段: [第129ラウンド](../TEI_DOGFOODING_ROUND129_FIRST_CHANGE_WALKTHROUGH_2026-12-02/README.md)
- 状態: **`-environment` を要求し、行ごとに宣言済み・環境選択済み・解決済みを別々に持ち、影響を理由付きで狭める。**

## 1. 目的

未使用の面 `plugin-inventory` を使い、**プラグインの状態を「宣言済みなのに環境で選ばれていない」まで区別できるか**を検証した。「存在する」と「使う」は別の問いだからである。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `04d8941a7`（`origin/main`） |
| CLI実行物 | `sha256:fdf57c38b04758cbeb80555fc007f18fdcfb9d4d401d5e14e3ae41f6412e9683` |
| Workspace | `reference/workspace` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（すべて成立）

### 必須フラグは名指しされる

引数なしで呼ぶと:

```text
plugin-inventory requires -environment
```

### 正の経路: 8行・4段階・scanState complete

```text
result keys = authorityLimits, confirmed, environment, levels, messages,
              notModelled, resolver, roles, rows, scanState, schemaVersion,
              settingsVersion, totals
rows=8  levels=4  roles=8  notModelled=8  authorityLimits=5
totals = {pluginsDeclared: 8, pluginsSelected: 8, pluginsResolved: 8,
          pluginsWithGaps: 8, pluginsTotal: 8}
scanState = "complete"
```

**8件のうち `declared`/`envSelected`/`resolved` がすべて true。** 3つの状態が**別々の欄**として立っている。

### 3状態の区別: 環境から1件外す

`environments/development/environment.tei` から `plugin tei.editor.intelligence.sql ^1` を外すと:

| 欄 | 外す前 | 外した後 |
| --- | --- | --- |
| `declared` | true | **true（変わらない）** |
| `envSelected` | true | **false** |
| `resolved` | true | **false** |
| `reasonCodes` | `[grant-unverified, runtime-unverified]` | `[env-not-selected, grant-unverified, runtime-unverified]` |
| `remediation` | `[supply-plugin-lock]` | `[select-for-environment, supply-plugin-lock]` |
| `impact` | `unknown` | **`no-data-access`** |

**「宣言済み」は `declared` に残り、「環境で選ばれていない」は `envSelected` が false になり、`reasonCodes` に `env-not-selected` が増える。**

### 影響の狭まり

`impact` が `unknown` → `no-data-access` に**狭まった**。未知の影響を「不明」のままにせず、**根拠に応じて評価を下げている**。`remediation` も `supply-plugin-lock` だけだったものが `select-for-environment` を**先頭**に立てる。

### totals がその区別を保つ

```text
pluginsDeclared: 8     （manifest の宣言は 8 のまま）
pluginsSelected: 7     （環境が選ぶのは 7）
pluginsResolved:  7     （解決するのは 7）
pluginsTotal:    8     （知っているのは 8）
```

**宣言済み8・選択済み7・解決済み7・合計8 が別個の数として返る。** "declared" ≠ "selected" ≠ "resolved" という区別が数でも残る。

### 声だけは名前のもの

各行に `notModelled: [install, enable, init-failure, invocation, effect]` が付く。**「このCLIはインストールも有効化も起動失敗も呼び出しも効果も測定しない」**と自分から宣言している。

### 証拠のふたが独立

各行の `evidence` は `declaration`（ref+フィンガープリント）と `resolution`（ref+版）を**別の要素**として持つ。**宣言の指紋と解決の版が混ざらない。**

## 4. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- plugin lock を供給した経路（`remediation: supply-plugin-lock` の解消後）。
- runtimeKind=process の実プロセス起動（`notModelled` に `invocation` がある通り測定しない）。

## 5. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**（gpt-6.2-astra / gpt-6.2-sol）: 2タスク並列で依頼したが、usage limit で未取得（`try again at 6:45 PM`）。**委任結果は事実として使っていない。**

## 6. 位置付け

**「存在する」と「使う」の区別を、行の3つの状態欄・totals の3つの数・reasonCodes の `env-not-selected`・impact の狭まり、の4層で実測した回**である。特に `impact` が `unknown` から `no-data-access` に**下がる**のは、未知を未知のままにしないという方針が実装されている証拠だった。
