# 未知フラグの修正と `view -format` の修正が main に入り、統合後に実測で確認した（2026-12-05、第160ラウンド）

- 解消: [#7099](https://github.com/hat47x/tei-platform/issues/7099)（PR #7104）・[#7043](https://github.com/hat47x/tei-platform/issues/7043)（PR #7089）
- 前段: [第159ラウンド](../TEI_DOGFOODING_ROUND159_CMD_TEI_TIMEOUT_2026-12-05/README.md)
- 状態: **自分で起票した2件の修正が merge され、統合後の main で挙動を実測して確認した。**

## 1. 目的

**#7099（未知フラグの黙殺）と #7043（`view -format` の誤案内）の修正 PR が merge されたので、統合後の main で効いているかを実測した。**

**「merge された」と「効いている」は別である**（第147ラウンドで `README 19` を誤報した反省）。

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `f02e73e4d`（`origin/main`、両 PR merge 後） |
| CLI実行物 | その場で `go build ./cmd/tei` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. #7099 の確認（PR #7104、main `81ed87aa4`）

```text
$ tei plugin-package-verify -bogus        -> INVALID_ARGUMENT | flag provided but not defined: -bogus
$ tei plugin-package-conformance -bogus   -> 同上
$ tei rea-evidence -bogus                 -> 同上
$ tei plugin-version-compatibility -bogus -> 同上
$ tei plugin-catalog-search -bogus        -> 同上
$ tei plugin-package-adoption -bogus      -> 同上
```

**9つすべてが未知のフラグを名指しする。** 42の enveloped コマンド全体で `names -bogus: 42 / still swallows: 0` を実測済み。

**修正は「既にあった正しい報告ブロックを `fs.Parse` の直後へ移す」** もので、新しい経路を書いていない。**文言はフラグ package 自身の `flag provided but not defined: -x` で、以前から正しく拒否していた33コマンドと同一になった。**

## 4. #7043 の確認（PR #7089、main `f02e73e4d`）

```text
$ tei view -workspace ... -application order_entry -format bogus
  view -format must be one of text, json
$ tei view -workspace ... -application order_entry -pattern ... -environment local -format bogus
  view -format must be one of text, json, html
```

**案内が、その形が実際に受ける値だけを列挙するようになった。** 修正前はどちらも6値を並べ、**そのうち4つは `-application` 単独では拒否されていた。**

## 5. merge の手順（毎回やったこと）

1. **`mergeStateStatus=CLEAN` を確認**
2. **head と base を直前に再取得**
3. **正確な diff を確認**（#7104 は2ファイル118行、#7089 は2ファイル51行）
4. **squash merge**
5. **merge 後の main で `git show origin/main:<path>` により内容の着地を確認**
6. **統合後の main で CLI をビルドして挙動を実測**
7. **issue を実測結果つきで close**

**「merge された」だけでは閉じない。** **統合後の main で動かして確認してから閉じた。**

## 6. 併せて: 第161ラウンドで起票した #7007 の修正 PR #7120 を出した

**`three-element validate` の4欄が `null` を返す件**（#7007）を修正する PR #7120 を出した。

**規則は既に `crud_gaps.go:17` に書かれていた**（「`Gaps` は決して null でない」）。**同じパッケージの `validate.go` の4欄だけが従っていなかった。**

**変異試験は両方向で回した:**
- M1（`diagnostics` の nil 処理を外す＝出荷時の状態）→ **FAIL**（null になる）
- M2（`unusedData` を常に空にする＝中身を消す変異）→ **FAIL**（孤児要素が失われる）

**M2 は「空だけを見る試験」が見逃す変異である。** **空と非空の両方向を固定しなければ、中身を消す修正が通ってしまう。**

## 7. NOT RUN

- #7120 の CI 完走（**pending**）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 8. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 9. 位置付け

**「自分で起票した欠陥を、自分で直して merge し、統合後に実測して閉じた回**である。

**このセッションで merge まで到達したのは2件（#7104・#7089）。** どちらも **「既にあった正しい実装・正しい規則を、1箇所だけ外れている箇所へ適用する」** 形だった —— **ゼロから作るのではなく、既存の正解を揃える方が安全で速い。**

**そして、#7043 の試験は最初**偽陽性**だった。**`strings.Contains` が「余計な値を含む」欠陥を見逃すことを、変異試験が暴いた**（第136ラウンドの「`os.ReadFile` + `strings.Contains` は恒真」と同じ形）。**変異試験を回さなければ、通っているが何も守っていない試験が残っていた。**
