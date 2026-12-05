# main が動き続ける前提で自分の記録を載せ直す手順を作り、その手順自体のバグを数で見つけた（2026-12-05、第150ラウンド）

- 前段: [第149ラウンド](../TEI_DOGFOODING_ROUND149_FORMAT_GUIDANCE_CONTRADICTS_2026-12-05/README.md)
- 状態: **統合 PR #7042 を main の先端へ載せ直し、10ラウンド分を揃えた。途中で自分の自動化のバグを1つ見つけて直した。**

## 1. 目的

統合 PR #7042 が main の先端と再び conflict した。**main が数時間ごとに計画ファイルと索引を更新するため、同じ2ファイルで毎回衝突する。** 手で解消すると**本文を失う危険**（第148ラウンドで実測）があるので、**機械的に載せ直す手順を作った。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| main | `000bb9f1f`（載せ直しの基点） |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 作った手順

1. 計画ファイルと索引を `origin/main` の版へ戻す
2. 自分の全ブランチからセクションを集め、**ラウンド番号で重複排除**（長い方を残す）
3. **main の最後の番号から連番で振り直す**（main が先に使っていても衝突しない）
4. 索引行は**「リンク先のパスが既にあるか」で判定**して追加

## 4. 途中で踏んだ4つ

| # | こと | どう直したか |
| --- | --- | --- |
| (a) | ROUND146 の索引行が無かった | `TestPlanReadmesMentionEveryEntry` が名指し → 追加 |
| (b) | 索引が ROUND148 を指していたが**ディレクトリが無かった** | その行を外した |
| (c) | ROUND148 を集めるとき、**同じブランチに2つあるのに `break` で1つ落とした** | `break` を外して全部集めた |
| (d) | ROUND148 の**計画セクション**が無かった | ブランチから拾って `## 153` として追加 |

### (c) が自分のバグだった

集めるループに `break` を置いており、**「1ブランチ = 1ディレクトリ」と暗黙に仮定していた。** 実際には `docs/round146-studio-bridge-unclassified` は **ROUND146 と ROUND148 の2つ**を持っていた。

**気づいたのは、集めた後のディレクトリ数を数えたからである。**

```text
=== dirs present ===
  ...ROUND139 ~ ROUND147, ROUND149   ← ROUND148 が無い
```

**「10ラウンド分あるはず」に対して「10個」を期待していたが、実際に並んだのは ROUND148 だけ抜けていた。**

## 5. 最終状態

```text
round 139 140 141 142 143 144 146 147 148 149  すべて sections=1
evidence dirs: 11
sections=... last=153, duplicates=none
behind main=6
```

**10ラウンド分の記録が揃った。**

## 6. 検査

| 対象 | 結果 |
| --- | --- |
| CI gate（`--fast`） | **6ステージすべて PASS** |
| `TestMarkdownRelativeLinksResolve` | **ok** |
| `TestReadmeLinksResolveToSomethingThatExists` | **ok** |
| `TestPlanReadmesMentionEveryEntry` | **ok** |
| `TestEveryPlanPageIsReachable` | **ok** |
| plan-check の残る FAIL | `TestExportedStringConstantsHaveATestOrAnEntry` のみ |

**最後の1件は clean main でも同じ3件（`DecisionAnswerNumber`・`DecisionAnswerText`・`DecisionAnswerTruth`）が未登録として再現する。私の変更は docs のみ。**

## 7. 作業ファイルの後片付け

**stash と checkout を重ねた結果、worktree が merge 途中のような状態になった**（`git status` に main の多数のファイルが `M`/`A` として並んだ）。**`git reset --hard origin/main` で捨て、証拠ディレクトリを `git archive` で集め直した。手で積んだ状態を信じず、作り直す方が確実だった。**

## 8. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- 8つの元 PR（#6980・#6985・#6993・#6996・#7000・#7010・#7026・#7039）の close（**merge 後に判断**）。
- 上記「載せ直し手順」のスクリプト化（**今回は手順を Python で書いたが、再利用可能な形にしていない**）。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. 位置付け

**「自動化した後も、集めた件数を数で照合する」ことを実測した回**である。

**`break` のバグは、コードを読んでも気づきにくい。** 「1ブランチ=1ディレクトリ」という前提が正しければ正しく動く。**数（10ラウンドのはずが9個）を照合したから見つかった。**

**第148ラウンドの教訓（`--theirs` は置換である）と対になる。** あちらは**手作業の危険**、こちらは**自動化の前提の危険**。**どちらも「出力を数えて、期待と照合する」ことで見つかる。**
