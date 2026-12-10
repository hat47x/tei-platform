# 既存Javaプロジェクトの隣にTEIを置いて試す（併存方式）

この例は、設計書 [`plan/design/EDITOR_IDE_LANGUAGE_SERVICE_AND_LEGACY_PROJECT_ADOPTION_2026-12.md`](../../plan/design/EDITOR_IDE_LANGUAGE_SERVICE_AND_LEGACY_PROJECT_ADOPTION_2026-12.md) §5.3 の**併存（隣に置く）方式**を、実行と確認ができる形に写した最小限の作業領域です。既存のJavaコードを一切変えずに、既存の型と検査の一つをTEIの意味として手で書き写し、`tei validate`が通ること、そして既存コードの答えと明記された業務規則の答えが一致することを確かめます。

必要なのはGoの開発ツールとJDK（`javac`/`java`）だけです。MavenやGradle、外部ライブラリ、データベース、認証情報は使いません。JDKが無い環境では、対応するテストは理由を示してスキップします。

## 1. 構成

```text
examples/legacy-java-adoption/
├── java/                      既存（レガシー）プロジェクト。TEIはここへ触れない
│   └── src/legacy/
│       ├── Order.java         受注クラス（orderId・quantity・unitPrice）
│       ├── QuantityCheck.java 数量検査。業務規則: 数量は 0 より大きいこと
│       └── Main.java          各数量に対し "<quantity> <answer>" を一行ずつ出す
├── tei/                       既存プロジェクトの隣に置くTEIの作業領域
│   ├── tei.workspace.yaml
│   └── semantic/legacy/order.tei   Orderの写しと数量検査の宣言
└── adoption_test.go           併存の主張を機械的に確かめるテスト
```

`java/`と`tei/`は兄弟ディレクトリであり、TEIの作業領域はJavaの木の中に入りません。`Order.java`の`quantity`は`std.integer`、`unitPrice`（minor unitsの金額）は`std.money`、`orderId`は`std.identifier`として手で写しました。**既存コードから生成していません。** 写しと既存の差分を人が確認するのが併存方式の要点であり、自動生成すると既存の誤りもそのまま意味として受理されてしまいます。

## 2. 実行方法

リポジトリのルートから実行します。

```sh
go run ./cmd/tei validate -workspace examples/legacy-java-adoption/tei
go test -count=1 -v ./examples/legacy-java-adoption/
```

`validate`は、隣に置いた作業領域だけで意味の検証が通ること（§5.3 の第4手順）を示します。テストは二つのことを確かめます。

- `TestTeiWorkspaceValidatesViaOperations`: 同じ確認をCLIではなく製品自身の操作`operations.ValidateWorkspace`で行う。
- `TestLegacyJavaQuantityCheckAgreesWithStatedRule`: `javac`で既存ソースを一時ディレクトリへコンパイルし、数量 `{3, 1, 0, -2}` に対する既存コードの答えを取り、**テスト側が業務規則（quantity > 0 なら satisfied、それ以外は not-satisfied）から独立に計算した期待値**と一致すること（§5.3 の第5手順）。既存ソースのSHA-256ダイジェストをテストログへ記録し、既存コードが変わったことが可視化されるようにしています。テストがリポジトリへ書き込む場所はありません。

## 3. 委譲方式（§5.5）: 入口をTEI経由に変える

`delegation_test.go` は、設計書 §5.5 の**委譲（境界を作る）方式**を確かめる。併存で一致した検査を、TEIのOperationとして宣言し、呼出しだけをTEI経由に変える。**判定の中身は既存コードのまま残す。**

```text
├── tei/
│   ├── semantic/legacy/order.tei        + capability legacy.check.quantity_positive と run-plan legacy.check.plan
│   └── applications/legacy-check/       application（pattern legacy_check.quantity_check command）
└── delegation_test.go                   委譲の主張を機械的に確かめるテスト
```

- **宣言**: 検査を Capability（入力 `quantity: std.integer`、outcome `satisfied`/`not_satisfied`）とPattern（command）として宣言し、RunPlan（`legacy.check.plan`）に載せる。Workspaceの`sources`に`applications`を足す。
- **入口の変更**: 呼出しは `RunPlanThroughCommands`（TEIのコマンド境界）を通る。既存コードの呼出しは、境界が使う**委譲 adapter**（`delegatingJavaExecutor`）の中へ移る。判定の中身は既存のまま残り、変わるのは経路だけである。
- **語彙の写し**: 宣言側のoutcomeはlocal nameの規則上hyphenを持てないため、既存の`not-satisfied`は`not_satisfied`として宣言される。adapterが写す（`declaredOutcomeOf`。全射であり、既存の語彙の一つ一つに宣言した語彙が対応する）。
- **比較期間の記録（第3手順）**: 各数量の一試行を実行記録（`internal/runlog`）へ書く。読んだ入力は型付き（`quantity: std.integer`、#7937）で記録され、観測（D0）が読める。
- **一致の確認（第4手順の根拠）**: 観測が返す記録された答えが、(1) 直接既存コードを呼んだ答え（`runLegacyMain`）と、(2) 明記された業務規則から独立に計算した期待値（`expectedAnswer`）の、両方と一致すること。観測の`Outcome`はrunnerの三値（resolved）であり、宣言した語彙はDetailが運ぶ（#7333の語彙の分離）。既存ソースのダイジェストをログへ記録し、既存コードが変わったことが可視化されるようにしている。

## 4. 生成方式（§5.6）: 判定の中身を生成ターゲットへ置き換える

`generation_test.go` は、設計書 §5.6 の**生成（置き換える）方式**を確かめる。委譲の比較期間が一致を続けたことが、生成へ進める根拠である。

- **何を生成するか**: TEIの宣言からJavaターゲットを生成する。生成器が解釈するのは宣言だけ（検査の種別 `positive` と属性の型 `std.integer`）であり、**既存コードは読まない**。
- **生成器の範囲**: 種別や型が生成器の宣言した範囲外なら、生成は拒否される。黙って別の意味を生成しない（§5.6 の第1手順）。
- **生成物は DO NOT EDIT**: 生成器が所有する。修正はTEIのSourceへ入り、再生成する（§5.6 の第3手順）。生成物は一時ディレクトリへ出され、リポジトリは書かない。
- **比較期間の継続（第4手順）**: 生成ターゲットの答えが、(1) 明記された業務規則と、(2) 直接既存コードを呼んだ答えの、両方と一致する。一致しなければ生成は取り消し、委譲へ戻す。

**確認できないこと**: 生成ターゲットが他の規則種別（relation-unique、operator、…）に対応することは、この例の生成器の範囲外である（生成器は宣言した範囲外の意味を黙って生成しない）。

## 5. C#側の検収（§5.4）: 失敗契約をC#へ写して実行する

`csharp/` と `csharpverify_test.go` は、設計書 §5.4 の検収を確かめる。`TeiFailure.cs` が、Java側の `TeiFailure.java.tmpl` と同じ四軸・同じwire名・同じ二つの不変条件を持つC#のレコードである（§5.4.1 の設計どおり。例外ではなくレコードで写す）。

必要なのは .NET SDK（`dotnet`）だけです。無い環境では、対応するテストは理由を示してスキップします。

- `TestCSharpTeiFailureAxesMatchTheJavaContract`: `dotnet build` の後、5つのcaseを実行して一致を確かめる。業務拒否と技術障害が**別の軸**で出ること、二つの不変条件が効くこと（業務拒否に効果不明を持たせる形は不正、効果不明の技術障害に盲目的再試行を許す形は不正）、wire名がJava側と同じこと。実行は `dotnet run --project csharp` で、出力の最後が `ALL-CASES-OK` であれば全caseが期待どおりです。
- プロジェクトは自身のソースだけをコンパイルするので、TEIを隣に置いても `dotnet build` の入力は変わらない（§5.4 の第2手順）。



## 5. この例で確認できることと、確認できないこと


**確認できること**は、既存ビルドを壊さずに意味の記述が隣に置けること、`tei validate`が通ること、一致した検査が次の段階（委譲）の候補になり得ることまでです。

**この例は次のことを主張しません。**

- **コード生成は扱いません。** TEIの契約からJava/C#のコードを生成する「生成（置き換える）」方式は、この例の範囲外です。
- **委譲は扱いません。** 既存コードの操作をTEIのOperation/Provider経由に変える段階には進みません。
- **実DBには触れません。** データベースの読み書きやトランザクションは一切行いません。
- **.NET/C#側は扱いません。** このリポジトリの検証環境に.NET SDKが無いため、C#側の併存は実行で確かめていません（設計書 §5.4）。実行できない検証を「動く」とは書きません。
- **Ruleの答えの全較差を検証したわけではありません。** 数量4件での一致は、TEIの`positive`検証と`QuantityCheck.decide`が同じ規則を語ることの一つの証拠にはなりますが、TEIの検証機構そのものの網羅的な試験ではありません。

一致した検査だけを委譲の候補にすること、一致しない場合はどちらが正しいかを人が決めること、決まるまで生成へ進まないことは、設計書 §5.3 の手順の通りです。
