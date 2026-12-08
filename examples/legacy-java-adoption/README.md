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

## 3. この例で確認できることと、確認できないこと

**確認できること**は、既存ビルドを壊さずに意味の記述が隣に置けること、`tei validate`が通ること、一致した検査が次の段階（委譲）の候補になり得ることまでです。

**この例は次のことを主張しません。**

- **コード生成は扱いません。** TEIの契約からJava/C#のコードを生成する「生成（置き換える）」方式は、この例の範囲外です。
- **委譲は扱いません。** 既存コードの操作をTEIのOperation/Provider経由に変える段階には進みません。
- **実DBには触れません。** データベースの読み書きやトランザクションは一切行いません。
- **.NET/C#側は扱いません。** このリポジトリの検証環境に.NET SDKが無いため、C#側の併存は実行で確かめていません（設計書 §5.4）。実行できない検証を「動く」とは書きません。
- **Ruleの答えの全較差を検証したわけではありません。** 数量4件での一致は、TEIの`positive`検証と`QuantityCheck.decide`が同じ規則を語ることの一つの証拠にはなりますが、TEIの検証機構そのものの網羅的な試験ではありません。

一致した検査だけを委譲の候補にすること、一致しない場合はどちらが正しいかを人が決めること、決まるまで生成へ進まないことは、設計書 §5.3 の手順の通りです。
