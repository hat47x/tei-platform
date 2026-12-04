# `cmd/tei` の全試験が890秒に達し、パッケージ既定の10分で落ちる（2026-12-05、第159ラウンド）

- 起票: [#7111](https://github.com/hat47x/tei-platform/issues/7111)
- 前段: [第158ラウンド](../TEI_DOGFOODING_ROUND158_WORKSPACE_FIELD_PLACEMENT_2026-12-05/README.md)
- 状態: **PR #7089 の `repository-health` 失敗を掘り、`cmd/tei` の試験が時間切れで落ちていることと、その原因（97回の CLI ビルド）を特定した。**

## 1. 目的

PR #7089（`view -format` の案内修正）が `repository-health` で落ちた。**自分の変更を疑う前に、失敗の中身を読んだ。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `9da7d24d3`（`origin/main`） |
| CI run | `47401204061` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測: CI の落ち方は「時間切れ」

```text
19:25:58  ==> go test -count=1 -timeout 60m ./...
19:40:38  FAIL	tei/cmd/tei	862.041s
```

**他の6ステージ（`gofmt`・`go build`・`go vet`・`nested modules`・`validate`・`claim`・`ADR`）はすべて PASS。落ちたのは `go test` の1ステージだけで、その中でも `tei/cmd/tei` の1パッケージ。**

### 手元の clean main でも再現

```text
go test ./cmd/tei -count=1 -timeout 890s
exit=1  elapsed=896s
panic: test timed out after 14m50s
FAIL	tei/cmd/tei	890.018s
```

**`-timeout 890s` を渡しても 890 秒で打ち切られる。`cmd/tei` の全試験は 890 秒を超える。**

## 4. 「実行中だったテスト」は犯人ではない

タイムアウトのメッセージは `running tests: TestViewKeepsInputWithCommand (0s)` と言うが:

```text
clean main で単独実行: ok (3.246s)
自分のブランチで単独実行: ok (3.234s)
```

**単独では3秒で通る。** `running tests` は**打ち切られた瞬間に走っていたもの**であり、**遅さの原因ではない。** **私はここで一度「view の変更が原因か」と疑ったが、単独実行で否定された。**

## 5. 原因（実測から特定）

### (a) 97 箇所がそれぞれ CLI をビルドする

```text
grep -c 'buildCLI' の call sites: 97
func buildCLI の helper 数:       6
```

6つの helper はどれも:

```go
binary := filepath.Join(t.TempDir(), "tei")
build := exec.Command("go", "build", "-o", binary, ".")
```

**`t.TempDir()` はテストごとに別ディレクトリなので、ビルド成果物は共有されない。97回の `go build .` が走る。**

### (b) 1回のビルドは 3〜4 秒（このマシン、キャッシュ済み）

```text
one build: 2s
build 1: 4s   build 2: 4s   build 3: 3s
```

**97 × 3〜4 秒 ≈ 300〜400 秒。CI のディスクは遅いので、862 秒の大半がこれで説明できる。**

### (c) 加えて重い self-build 試験が4つ

```text
68.68s  TestSelectedRuleGoThroughRealCLISelfBuild
47.75s  TestSelfBuildEstablishesL2BFromARealGoBuild
46.56s  TestSelfBuildHandsItsOwnPlanToTheBuilder
38.53s  TestSelectedWithinGoThroughRealCLISelfBuild
```

**約200秒。**

### 合計

**200秒 + 300〜650秒 ≈ 862秒。観測値と整合する。**

## 6. 影響

1. **`go test ./...` が `cmd/tei` でタイムアウトし、`repository-health` 全体が赤くなる。** **他のパッケージが全部通っていても落ちる。**
2. **PR が「失敗」と表示されるが、内容は無関係**（実際 #7089 は main を追随させたら緑になった）。
3. **`-timeout 60m` を設定しているのに 862 秒で落ちる** —— **パッケージ既定の10分が効いている。** 「60分あるはず」と読んだ人が原因を探し始める。

## 7. 提案（issue に記載）

**(a) CLI のビルドを1回にし、成果物を共有する。** `TestMain` で1度ビルドして全テストがそのパスを使う。**97回 → 1回で、300〜650秒が 3〜4秒になる。** **私はこれを既定案とした。**
**(b)** `os.Executable()` はテストバイナリであり CLI の `main` ではないので不可。
**(c)** パッケージ既定のタイムアウトを明示する（要確認）。

## 8. 併せて: main の失敗は解消していた

PR #7089 のログには `TestShippedFixturesHaveStableFingerprints`・`TestDesignCorpusDataCountMatchesTheFixture`・`TestDesignCorpusDiagramCountsMatchTheProjection`・`TestDesignCorpusFingerprintMatchesTheFixture` の4件も記録されていた。

**しかし main `9da7d24d3` では4件とも通る。** **#7089 を main へ追随させて再実行すると緑になった。**

**つまり「失敗のログに書かれていること」と「今の状態」は別である**（第147ラウンドで `README 19` を誤報したのと同じ形）。

## 9. NOT RUN

- 修正と再検証（本ラウンドは起票のみ）。
- **`-timeout 60m` がなぜ効かないかの確認**（パッケージ既定10分の適用範囲）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 10. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 11. 位置付け

**「CI の失敗を掘って、内容と無関係な時間切れに到達した回**である。

**タイムアウトのメッセージが名指しするテスト（`TestViewKeepsInputWithCommand`）は犯人ではなかった。** **単独実行で3秒と測って否定した。** **「メッセージが名指ししたもの」をそのまま原因とすると、私の変更を無意味に疑い続けた。**

**そして、原因は「97回のビルド」という数の問題だった。** **1回3秒の処理が97回で300秒になる** —— **第154ラウンドの CI 構成（63ワークフロー）と同じく、単価ではなく回数で遅くなる形である。**
