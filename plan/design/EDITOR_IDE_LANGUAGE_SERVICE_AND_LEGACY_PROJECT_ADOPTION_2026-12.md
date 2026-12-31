# 既存開発環境への統合：言語サービス・デバッグ・既存Java/C#プロジェクトへの導入

- **文書の役割**：設計本文。複数の課題にまたがる「既存の開発環境（Eclipse・VS Code 等）へTEIを統合する」ための段階構成、各段階の受入条件、現在地をまとめる。
- **正本との関係**：作業の進行と完了条件はGitHubの課題、採用した設計判断はADR、現在の実装状況は[実装状況](../../docs/status.md)が正本。本文書はそれらを一つにまとめた設計本文であり、課題・ADR・実装状況の代わりにはならない。本文書の記述だけで新しい受理・権限・製品資格を発行しない。
- **対象範囲**：TEIのSource（`*.tei`・`*.sql`・`*.tei.md`）を、既存のエディタ・IDEの中で読む・診断する・定義へ移動する・参照を辿る。加えて、Scenario実行に対してブレークポイント・変数・ステップ実行に相当する観測を返す経路。最後に、既存のJava/C#プロジェクトへTEIを段階的に導入する方式。
- **現在の結論**：E0（読み取り専用の言語サービス）とE1（実IDEでの接続、**診断とナビゲーション、F2・quick fix・非ASCII・絵文字行**）が動く。E2は**改名計画の算出・読み取り専用での提示・適用**まで動き、入口はLSPとCLI（`tei rename-plan`）である。E3の三方式（**併存・委譲・生成**）は実行例で確かめた。C#の失敗契約も検収した（E2の値渡しの型どおり。§5.4）。D0は**観測・各操作の答えと読んだ値とその型・ブレークポイント相当の停止と再開・判定の中身**まで動き、CLI旗（`-execute -breakpoint`）もある。未実装は、E1の描画の見た目と残るクライアント、E2の実IDE経由の適用接続、E3の委譲と生成、C#の実行、D0の入力の**型**と判定の中身。
- **何を主張しないか**：本文書は製品採用、Ownerの意味受理、実IDEでの検証完了、Java/C#統合の実証、任意クライアントとの互換性を主張しない。

## 1. なぜ「既存開発環境」を入口にするか

TEIは独自の常駐Hostを必須にしない。設計判断[ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md)は、CLI・MCP・HTTP・Web・Desktopが同じ型付きアプリケーション操作を使うと定め、[ADR-0043](../adr/0043-target-native-artifacts-without-tei-host.md)はTEI Hostを必要としない成果物の生成を扱う。開発者が普段使うエディタも、この「別のConsumer」の一つとして扱える。

既存の[#3788](https://github.com/hat47x/tei-platform/issues/3788)は、保存前診断・参照移動・安全な改名を通常の編集入口へ接続する課題として、Eclipse Xtext/Sirius/GLSP、JetBrains MPS/IntelliJ、VS Code/LSP、Vim/Emacs系の比較を整理している。本文書はその比較結果をやり直さず、**実装と検証の順序**だけを定める。

守る制約は三つある。

1. **薄いAdapterに留める。** 第二のParser・Validator・Source Index・Canonical解釈を作らない。既存の`internal/operations`と`internal/workspace`を呼び、プロトコルの形へ変換するだけにする。
2. **位置の正本はSource byteのまま。** [ADR-0004](../adr/0004-source-to-canonical-traceability.md)はbyte offsetを基準にすると定める。エディタの文字位置は境界で変換する。
3. **読取りと書込みを分ける。** 診断・定義・参照・補完は読取り。改名・Code Actionの適用は既存のSource編集・共有受理の経路へ渡す。

## 2. 段階構成

段階は「動く」「試験だけ」「未実装」の三語で状態を書く（[NOW](../NOW.md)の変更の決まり4）。

| 段階 | 内容 | 状態 | 受入の要旨 |
| --- | --- | --- | --- |
| **E0** 読み取り専用の言語サービス | 保存済みWorkspaceを読み、診断・definition・references・documentSymbol・hover・補完をLSPで返す参照Adapter | **動く**（参照Adapter。`tools/reference-lsp-readonly-adapter/`） | 実プロセスとのstdioハンドシェイクで診断と定義位置が返ること。CLIと同じ操作を呼び、第二の解釈を持たないこと |
| **E1** 実IDEでの接続確認 | E0を一つの実クライアント（VS Code拡張、またはEclipse LSP4E）から起動し、同じ対象で同じ診断・定義を読む | **動く（VS Code、診断とナビゲーション）**。`reference/tei-vscode-lsp-client/`について、`@vscode/test-electron`で**本物のVS Codeの拡張ホスト内で試験を走らせ**、`vscode.languages.getDiagnostics`が**エディタの保持する診断**を、`vscode.executeDefinitionProvider`が**宣言位置**を返すことを確認した（`diagnostics=1 code=RULE_PHYSICAL_ENFORCEMENT_UNDECLARED range=6:11-6:47`、`definition=...order.tei:6:5-6:10`）。**残りのreferences・documentSymbol・補完と、描画の見た目は未確認** | 実クライアントの実画面で、CLIと同値の診断・定義が出ること。クライアント名・版・設定を記録する |
| **E2** 変更提案の編集入口への接続 | 一件の論理識別子について参照集合・変更候補・影響を返し、適用は既存のSource編集・共有受理へ渡す | **一部動く（計画の算出と、読み取り専用での提示）**。`internal/sourceedit`が計画を作り、`tools/reference-lsp-readonly-adapter`が`textDocument/prepareRename`と`textDocument/rename`で答える。**答えはWorkspaceEditではなく計画で、適用はしない**。参照集合が確定できないときは`complete: false`と未収載の場所を出す（設計は[#3788](https://github.com/hat47x/tei-platform/issues/3788)のED-01〜09） | 参照集合を確定できないとき停止すること。適用範囲と復旧方法が分かること。改名の応答を受理済みSource変更と同一視しないこと |
| **E3** 既存Java/C#プロジェクトへの導入 | 既存資産の隣にTEIのSourceを置き、段階的に意味へ写像する | **一部動く（Java併存のみ）**。`examples/legacy-java-adoption/`が、既存Javaコードを変更せずにTEIの検査とJavaの判定が一致することを実行で確かめる。委譲・生成・C#は未実装 | 既存ビルドを壊さずに併存できること。写像していない範囲を「未対応」として示すこと |
| **D0** 実行観測のデバッグ相当 | Scenario実行の途中状態（どのStepの、どの規則が、どの値で、どう判定したか）を読む | **一部動く**（実行記録の読取り専用投影 `internal/executionobservation/`。停止・再開、値と規則の観測は未実装） | ブレークポイント相当は「そのStepで止める」ではなく「そのStepの観測を読む」として実装すること。実DBの状態を変更して止める機構は別の受入 |

E0を先に置く理由は、E1以降のすべてがE0の応答を比較対象にするからである。E0が無いままIDE統合を始めると、IDE側の表示だけが先に進み、何を正しいとするかの基準が無くなる。

## 3. 言語サービス（E0）

### 3.1 何を既存に委ねるか

| 能力 | 委譲先 |
| --- | --- |
| Workspaceの読み込み | `workspace.Load`・`workspace.LoadForValidation` |
| Source Index（Subjectと出現位置） | `workspace.BuildSourceIndex` |
| 意味の診断 | `operations.ValidateWorkspace` → `operations.WorkspaceValidationReportFrom` |
| 構文の診断 | `workspace.LoadForValidation` が返す `*workspace.SourceErrors` |
| Subjectの内容 | `operations.InspectSubject` |
| 位置の算術 | `sourceindex.Position`・`PositionAt`・`OffsetAt` |

Adapterが持つのはプロトコルの状態（開いている文書、版、Content-Lengthフレーミング）だけである。意味の判断は持たない。

### 3.2 位置の契約

[ADR-0004](../adr/0004-source-to-canonical-traceability.md)のbyte offsetを正本とし、LSPの境界で変換する。LSP 3.17以降は`initialize`の結果で`positionEncoding`を宣言できる。TEIのSource位置は有効なUTF-8に対してはUTF-8のコード単位と一致するため、Adapterは、クライアントが`utf-8`を挙げれば**`utf-8`を選び、挙げなければLSP既定の`utf-16`を選んで答える**。受け取る位置も返す範囲も、選んだ単位で数える。

相手が挙げていない`utf-8`で答えると、LSP既定のUTF-16を前提にしたクライアントが非ASCII行で位置を取り違える。選んだ単位を答えることと、実装が実際にその単位で数えることは別の性質であり、両方を試験で固定する。

UTF-16の位置と範囲がUTF-8と同じバイトを指すことは、試験で確かめた（`position_encoding_test.go`）。実エディタの実測（§6）は、常に`utf-8`を答えていた時点（2026-12-08）のものである。単位を選ぶようにした後（[#8111](https://github.com/hat47x/tei-platform/pull/8111)）に、VS Codeでどちらが選ばれるかは記録していない。**答えた単位を無視するクライアント**との整合は、それぞれの実装次第であり、未検証である。検証しない限り、その組み合わせで正しいとは書かない。**BMP外の絵文字**（UTF-16で2符号、UTF-8で4バイト）についても、実エディタで確かめた（§6。絵文字が上にあっても位置がずれない）。

### 3.3 E0の受入で確かめること

1. フレーミング（分割読み・連続メッセージ・ヘッダ大小文字・Content-Length欠落の拒否）。
2. 版の単調性（古い版の変更で診断を再送しない）。
3. 位置変換（マルチバイト・絵文字・CRLF・LF）。
4. 実Workspaceに対する`definition`・`references`・`documentSymbol`が、同じ操作を直接呼んだ結果と一致すること。`documentSymbol`は、そのファイルの定義と、作成・実装などのSource参照を並べ、使用だけのSubjectは含めない。使用は`references`で返す。
5. 診断が該当ファイルに位置付きで出ること。該当が無いファイルには空配列を送ること（クライアントが古い診断を消せるように）。
6. 実プロセスとのstdioハンドシェイクで、上が実際に返ること。
7. 補完が、**宣言済みSubjectのID接頭辞**に限って候補を返すこと。空の接頭辞では何も返さないこと。上限（100件）を超えないこと。返す`kind`が`documentSymbol`と同じ写像であること（同じSubject種別について二つの答えが食い違わないこと）。

**確かめないこと**：実IDEでの表示、UTF-16の実クライアントとの整合、未保存バッファの意味解析、複数Workspaceの同時購読、インクリメンタル同期、意味・型に基づく補完、補完候補の自動適用。

## 4. デバッグ（D0）

### 4.1 「ブレークポイント」を何に置き換えるか

TEIの実行は、Scenario・Driver・Hookの位相・規則の判定からなる。汎用のDAPを先に作らない。代わりに、**実行の各Stepが残した観測を、Stepの位置から引く**経路を検討する。

| DAPの概念 | TEIでの対応候補 | 現在地 |
| --- | --- | --- |
| ブレークポイント | 指定したStep・規則・Source位置で、実行を止めずに、そのStepの観測を記録対象にする | 未実装 |
| ステップ実行 | 実行計画のStepを一つずつ進め、各Stepの観測を返す | 未実装（`run-plan`の進捗記録は既にある） |
| 変数 | そのStepで読んだ値・判定した値・未読（`not-fetched`）・値なし（NULL）を区別して返す | 既存の三値表現を再利用する候補 |
| スタックトレース | Hookの位相・呼出した能力・規則の評価経路 | 一部は既存の実行記録にある |

「実行を止める」を先に作らない理由は、実DBのトランザクションを開いたまま待つと、他の作業を止める危険が大きいからである。まず**止めずに観測を増やす**方向で作り、本当に停止が必要かを実測で判断する。

### 4.2 受入の分離

- 観測が返ること（読み取り）。
- 観測が実DBの状態と一致すること（独立した再読取り）。
- 停止・再開ができること（制御）。

この三つを混ぜない。第一が出来ても第二・第三の証拠にはならない。

**第一は一部動く**（`internal/executionobservation/`）。実行記録を読み、Runごとに最新の試行・完走したStep・試行の履歴と、`running`／`completed`／`blocked`／`failed`を返す。**第二と第三は未実装**である。

### 4.3 観測の読み方で守ること

- **`blocked`は失敗ではない。** 前提が満たされず何も試みなかった状態であり、試みたが失敗した状態とは別である。この二つを同じ「失敗」にまとめると、原因の切り分けができなくなる。
- **記録が無いことと、読めていないことを区別する。** `Observe`の`Complete`が真のときだけ、「そのRunは開始されていない」を事実として読める。偽のときは読取りが途中で止まっており、記録が無いことは何も証明しない。
- **記録は値の正しさを証明しない。** 実行記録が記録した値は、その実行がそう記録したという事実であって、値が正しいことでも、DBに反映されたことでもない。

## 5. 既存Java/C#プロジェクトへの導入（E3）

### 5.1 前提として確認したこと

この環境で確認した範囲では、**Javaは動く（Temurin 11.0.20.1）が、.NET SDKは入っていない**（`dotnet --list-sdks`が空、`dotnet --version`が失敗する）。したがってC#側の導入方式は、この環境では実行で確かめられない。実行できない検証を「動く」と書かない。

TEI側には既にJava向けの生成物がある（`tools/reference-generator-selection/templates/`の`Main.java.tmpl`・`TeiFailure.java.tmpl`・`LineAmounts.java.tmpl`と、その選択試験）。C#/.NET側は[#4435](https://github.com/hat47x/tei-platform/issues/4435)が評価課題として存在するが、生成器は未実装である。

### 5.2 導入の三方式と、選ぶ順序

既存プロジェクトへ入れる方式は三つある。どれも「既存のビルドを壊さない」ことを先に確かめる。

| 方式 | 何をするか | 既存資産への触れ方 | 向く場面 |
| --- | --- | --- | --- |
| **併存（隣に置く）** | 既存プロジェクトの隣にTEIのWorkspaceを置き、意味はTEIで書き、実行は既存コードのまま | 触らない | 最初の一歩。意味の記述だけを試す |
| **委譲（境界を作る）** | 既存コードの一つの操作を、TEIのOperation/Providerとして宣言し、呼出しだけをTEI経由にする | 一つの入口だけ変える | 意味と実装の対応を確かめたい |
| **生成（置き換える）** | TEIの契約からJava/C#のコードを生成し、既存の一部を置き換える | 置き換えた範囲の所有者が変わる | 定型部分が十分に大きい |

この順序を飛ばさない。併存で意味が書けたことを確かめずに生成へ進むと、置き換えたコードと意味の対応を検証する基準が無い。

### 5.3 併存方式の最小手順

1. 既存プロジェクトのルートの隣に、`tei.workspace.yaml`と`semantic/`だけを持つWorkspaceを置く。既存のビルド定義（`pom.xml`・`build.gradle`・`*.csproj`）には触らない。
2. 既存の一つの型（例：受注を表すクラス）を、TEIのDataとして書き写す。**既存コードから生成しない**。手で書き、既存との差分を人が確認する。
3. 既存の一つの検査（例：数量が正であること）を、TEIのRuleとして書く。
4. `tei validate`が通り、そのRuleの例が実装と一致することを確かめる。ここまでで**既存コードは一行も変わっていない**。
5. 同じ検査を既存コード側でも実行し、両方の答えが一致することを確かめる。一致しない場合は、どちらが正しいかを人が決める。決めるまで生成へ進まない。
6. 一致した検査だけを、次の段階（委譲）の候補にする。

この手順の要点は、**写し書きの差分を消さないこと**である。既存コードからTEIを自動生成すると、既存の誤りもそのまま意味として受理される。手で書き、差分を見ることで、意味の側に何を採用したかが残る。

**手順1〜5は、Javaについて実行例がある**（[`examples/legacy-java-adoption/`](../../examples/legacy-java-adoption/README.md)）。既存の`legacy.Order`と`legacy.QuantityCheck`を変更せず、TEI側の`legacy.order.quantity_positive`と、記載した規則から独立に計算した期待値と、実際のJavaの判定が一致することを、`javac`/`java`を起動する試験で確かめる。**手順6（委譲）と生成は未実装**である。

### 5.4 C#側で先に確かめること

**この三つは実行例で確かめた**：[`examples/legacy-java-adoption/csharp/`](../../examples/legacy-java-adoption/README.md) と `csharpverify_test.go`。`dotnet build` が通ること、TEIのWorkspaceを隣に置いてもビルドの入力が変わらないこと（プロジェクトは自身のソースだけをコンパイルする）、`TeiFailure`相当の失敗契約をC#へ写したとき業務拒否と技術障害が別の軸で出ること（Java側の`TeiFailure.java.tmpl`と同じ四軸・同じwire名。二つの不変条件が効くことも確かめた）。.NET SDKが無い環境では、テストは理由を示してスキップする。

### 5.5 委譲方式

併存で一致した検査を、**既存コードの一つの入口をTEI経由に変える**形へ進める。既存コードの本体は変更しない。変わるのは、その入口を呼ぶ箇所だけである。

1. **一致した検査をTEIのOperationとして宣言する。** 併存で書いたRuleの上に、Capability・Pattern（`application.tei`）を足す。既存の`legacy.QuantityCheck.check`が呼ぶのと同じ入力（`order`）を受け取り、同じ三値（受理・拒否・技術障害）を返す契約にする。
2. **既存コードの入口を、TEIの呼出しへ一行だけ変える。** Javaでは、`legacy.QuantityCheck.check` の本体を「TEIの検収済み生成物の呼出しへの委譲」に変えるか、呼出し側をTEIのRuntimeへの呼出しに変える。**判定の中身は既存のまま残し、結果との比較を残す期間を設ける**（両方の答えを記録し、一致を確認する期間。併存の手順5の繰返しである）。
3. **比較期間の記録は実行記録（`internal/runlog`）へ書く。** 観測（D0）が読める形である。観測が、TEIの答えと既存の答えが一致した試行を返す。
4. **一致が続いたこと（試行の回数と期間）を、次の段階（生成）へ進める根拠にする。** 観測の`Complete`が真で、比較の不一致が記録されていないことが根拠である。

**この段階は実行例がある**：[`examples/legacy-java-adoption/`](../../examples/legacy-java-adoption/README.md) の `delegation_test.go` が、上の4段階を確かめる（宣言・入口の変更・比較期間の記録・一致の確認）。Javaは動く（Temurin 11.0.20.1）。併存の検収（手順5）が通っていることが前提である。

### 5.6 生成方式

委譲の比較期間が一致を続けたこと（§5.5 の第4手順。観測の`Complete`が真で、比較の不一致が記録されていない）が、生成へ進める根拠である。生成は**置き換えた範囲の所有者が変わる**方式であり、設計は既存の誤りを意味として受理しないための守りを中心に置く。

1. **何を生成するか：TEIの契約から、既存の言語のターゲットを生成する。** 入力は契約（`tei.reference.generator-contract/v0`。参照は [`tools/reference-generator-selection/testdata/line-amount/contract.json`](../../tools/reference-generator-selection/testdata/line-amount/contract.json)）であり、既存コードからは生成しない（併存の手順の要点と同じ）。
2. **生成器は版付き成果物として扱い、由来ではなく適合で選ぶ**（ADR-0034）。参照は [`tools/reference-generator-selection/`](../../tools/reference-generator-selection/README.md)：複数の生成器候補を同じ期待値fixtureで比較し、receiptに記録する。
3. **生成物は DO NOT EDIT であり、生成器が所有する。** 人が編集した生成物は、次の生成で上書きされる。修正は意味（TEIのSource）へ入り、再生成する。
4. **置き換えは、委譲の入口を差し替える形で行う。** 委譲 adapter（§5.5）が呼んでいた既存の判定を、生成ターゲットの呼出しへ変える。既存コードの本体は変わらない。**比較期間は続ける**：生成ターゲットの答えと、委譲期間に記録された既存の答えとの一致を、同じ試行で確認する。
5. **不一致の扱い：生成ターゲットが既存の答えと一致しなければ、生成は取り消し、委譲へ戻す。** どちらが正しいかを人が決め、意味（TEIのSource）を直してから再生成する。決めるまで置き換えない。

**この段階は実行例がある**：[`examples/legacy-java-adoption/`](../../examples/legacy-java-adoption/README.md) の `generation_test.go` が、宣言からJavaターゲットを生成し、既存の検査と同じfixtureで一致を確かめる（Javaは動く。Temurin 11.0.20.1）。生成器が解釈する範囲は、この例では種別 `positive` と型 `std.integer` の一つであり、範囲外の意味は黙って生成しない。

**残る隙間（他の担当との境界）**：種別 `relation-unique`（Relation とそのtarget側Attribute を参照する）は、例の単一Attributeの生成器の形に収まらない。その生成は、規則機械（決定表・typed predicates）の担当が機械の形を確定させてからの課題であり、本設計は受け入れ側（生成ターゲットへの写し方と、比較期間の継続）を先に確かめた段階である。生成器の範囲を広げる仕事は、範囲外の意味を黙って生成しないという第1手順の守りを壊さない形で、規則機械の確定後に行う。
#### 5.4.2 E2の実IDE経由の適用の設計（設計・未検証）

CLI入口（`tei rename-plan -apply`）は動いた。実IDE経由の適用は、**サーバは書かず、エディタが書く**形で設計する。これはLSPの自然な流れであり、TEIの原則（元のSourceと編集位置を保持する）と一致する。

1. **計画はサーバが算出する**（`PlanRename`。全体か無か）。
2. **計画をWorkspaceEditへ写す。** occurrenceのバイト区間は位置へ変換済み（`rangeToLSP`）なので、`documentChanges` の各編集は計画の `Text` から、その出現の `Replacement` への置換になる（宣言は新しい綴り、使用箇所は修飾子を保つ）。
3. **サーバは `workspace/applyEdit` でエディタに頼む。** エディタが自分のバッファへ適用し、保存する。**サーバは1バイトも書かない** — 読み取り専用の境界は、サーバが書かないという形で保たれる。書く権限はエディタの保存経路にあり、保存されたSourceは既存の意味受理と共有受理を通る。
4. **計画は保存済みのSourceに対して算出し、エディタの本文と一致するときだけ返す。** 開いている文書のどれか一つでも保存済みの内容と違えば（BOMと改行の種類の差は、行と桁を動かさないので除く）、サーバは計画を返さず、保存を求める（同じ位置が別の識別子を指し得る。別ファイルの未保存の使用箇所は計画に入らない）。BOM付きのファイルは、エディタ側と桁の数え方が違い得るので同じく返さない。
   - **書いてよいかはサーバが `applicable` で答える。** CLIの `-apply` と同じ適用前検証（`sourceedit.VerifyRename`。Workspaceの外の一時コピーへ適用し、読込・検証・参照先の対応を確かめる）を通った計画だけが `true` になる。通らない計画は、理由（`refusal`）を付けて提示だけする。
   - **クライアントは書く直前に計画を取り直す。** 人が読んだ計画と一致し、対象の本文が保存済みで、計画の範囲に計画のTextがあるときだけ `applyEdit` へ渡す。取り直してからエディタが適用するまでの間の入力は、防げない。
5. **`Uncovered` がある計画はWorkspaceEditへ写さない。** 部分的な適用は、Subjectが二つの綴りで呼ばれるSourceを残す。`Complete: false` なら、未収載の場所を読むようエディタへ答える（計画は提示するが、applyEditは頼まない）。

**計画からWorkspaceEditへの写しは確かめた**：`planToWorkspaceEdit` が、完全な計画をURI順のdocumentChangesへ写す（各編集は計画のTextから、その出現のReplacementへの置換）。**部分的な計画は写さない** — 適用するとSubjectが二つの綴りで呼ばれるSourceが残るため、変換が拒む（実測： 試験が拒否を確かめる）。範囲は計画と同じbytesから計算されるので、offsetsが別のbytesを指すことはない。**実エディタでの適用も確かめた**：クライアント拡張が `applyPlan.applyRenamePlan` で計画をWorkspaceEditへ写し、`Workspace.applyEdit` に渡す。実測は `raw-plan complete=true occurrences=1` と `apply-path=applied`（バッファが新しい綴りを持ち、古い綴りは消える）。別ファイルに使用箇所を2つ持つ属性でも、適用と保存のあと、エディタの「定義へ移動」が両方の使用箇所から改名後の宣言へ届いた（VS Code 1.91.0、Windows）。未保存の本文、BOM付きのファイル、同じIDの宣言の重複、改名前から検証に落ちるWorkspace、外側の参照が残るdata改名は、本文もファイルも変えずに拒否した。**サーバは1バイトも書いていない。**

#### 5.4.1 失敗契約のC#への写し方（設計・未検証）

Java側の`TeiFailure.java.tmpl`は四軸を一つの型に持つ。C#へ写すとき、**例外ではなくレコード**で写す。理由は二つある。

**C#の例外は制御の流れであり、契約ではない。** Java版が`RuntimeException`を継ぐのは、Javaの例外階層に乗るためである。C#では、呼出し側が`catch`で四軸を受け取る代わりに、戻り値として受け取る。業務拒否は呼出し側が次に何をするか決めることなので、制御の流れとして例外に載せるより、値として渡す方が、呼出し側が四軸を見てから決められる。

**wire名はJava側と同じにする。** Java版が`toJson()`で`{"code","kind","retryable","effectUnknown"}`を出すのは、境界の両側が一つの名前の集合で分岐できるためである。C#の`record`はJSONへ同じ形で出せる。

```csharp
// 未検証：この環境ではdotnet buildを実行できないため、コンパイルすら確かめていない。
// Java側 TeiFailure.java.tmpl と同じ四軸・同じwire名。値は文字列の集合で受け渡す。
public sealed record TeiFailure(
    string Code,
    string Kind,        // business_rejection | technical_failure | partial_success
    string RetryPolicy, // retryable | not_retryable | lookup_first
    bool EffectUnknown,
    string Message)
{
    // Java版の二つの不変条件を同じ意味で守る:
    //  - 業務拒否は再試行不可能で、効果不明を持たない（何も変える前に拒まれた）
    //  - 効果が適用されたかもしれない技術障害は盲目的に再試行不可能（同じidentityで照会してから）
    public static bool IsValid(TeiFailure failure) => failure switch
    {
        { Kind: "business_rejection" } => failure.RetryPolicy == "not_retryable" && !failure.EffectUnknown,
        { Kind: "technical_failure", EffectUnknown: true } => failure.RetryPolicy == "lookup_first",
        _ => true,
    };
}
```

写すときにJavaと変えるのは**継承の有無**だけである。Java版が業務拒否と技術障害を別の例外クラスに分けるのは、Javaの`catch`の型で区別するためである。C#の上の形は一つの型に四軸を持つので、分岐は`switch`で書く。**分岐の位置が変わるだけで、軸の意味はJavaと同じ**である。

この設計の位置づけは、**E2の改名計画のC#への写し方と同じ**である（§5.2の`PlanRename`）。計画は値であり、適用は呼出し側の判断である。失敗契約も同様に、C#の`record`は**値として渡されるもの**であり、Java側の`catch`は**制御の流れとして受け取るもの**である。どちらも軸の意味は同じであり、受け取る側の言語の慣習に従う。

実行する環境が用意できたとき、最初に確かめるのは**コンパイル**である。次に、`IsValid`の三つの分岐に対応する三つの負例を書き、Java側の`TeiFailure.java.tmpl`の試験と同じ結果になることを確かめる。ここまでで併存方式の第5.3節の第5手（両方の答えの一致）へ進める。

## 6. 現在地と次の一歩

- **動く**：E0の参照Adapter（診断・definition・references・documentSymbol・hover・補完、stdio、起動時Workspace固定）。E3のJava併存例（`examples/legacy-java-adoption/`）。
- **試験だけ**：E0の各能力は上の受入1〜7をテストと実プロセスで確認済み。ただし実IDE・UTF-16の実クライアント・複数Workspaceは未検証。Java併存例はjavac/javaが使える環境でのみ実行され、.NET SDKの無いこの環境ではC#側を確かめていない。
- **一部動く（D0）**：`internal/executionobservation/`が、既存の実行記録（`internal/runlog`）を読み取り専用で投影する。**実行の入口がこれらを書く経路も通った**：`CapabilityStepRunner` が、capabilityが宣言する入力ごとに reads を記録する。Runごとの最新試行・完走したStep・**効果の適用が確認できていない操作**（`unresolved`。完走したStepとは別に返す）・**各操作が答えたことと、答えるときに読んだ入力の値**（`stepResults`。runnerの三値`resolved`／`blocked`／`failed`とdetail、そして`reads`：入力ごとの値。**読んでいない入力は`unread`として返し、空として読んだこととは区別する**。レコードの状態語彙とは別の語彙で検証する）・試行が動いた宣言とSourceの版・全試行の履歴と、`running`／`completed`／`blocked`／`failed`の区別を返す。**`blocked`を失敗と混同しない。** 記録が無いことと読めていないことを`Complete`で区別する。**実行の入口がこれらを書く経路も通っている**：`CapabilityStepRunner`が、capabilityが宣言する入力ごとにreadsを記録する（呼出し側が値を渡したものは値を、渡していないものは`unread`を）。
- **動く（E1、診断とナビゲーション）**：`reference/tei-vscode-lsp-client/`について、`run-in-editor.mjs`が`@vscode/test-electron`で**本物のVS Codeを起動し、拡張ホストの中で試験を走らせ**、エディタのAPIで**実際に保持しているもの**を読む。五つの経路を、**利用者が触るのと同じコマンド**で確かめた。実測は`diagnostics=1 code=RULE_PHYSICAL_ENFORCEMENT_UNDECLARED range=6:11-6:47`、`definition=...order.tei:6:5-6:10`、`references=3 at=["order.tei:21","validation.tei:8","validation.tei:12"]`、`documentSymbols=22`、`completions=24 includes-sales.order`である。対象は読み取り専用の`reference/workspace`。
- **この一連の検査が実際に見つけて直したもの**：`go run ./tools/...`のcwd誤り（Workspaceを渡すと起動しない）、エージェント環境由来の`ELECTRON_RUN_AS_NODE`でVS CodeがNodeとして起動してしまうこと、`@vscode/test-electron`が自前の user-data を使うため`settings.json`が読まれないこと、`vscode-languageclient` v12がVS Code ^1.91.0を要求すること、**構文エラーのあるWorkspaceにはSource Indexが無くdefinitionに答えられない**こと。**「コマンド文字列がそれらしい」「拡張が受け付けられた」だけでは、いずれも見えなかった。**
- **一部動く（E2、改名計画の算出と読み取り専用での提示）**：`internal/sourceedit`が計画を作り、`tools/reference-lsp-readonly-adapter`が`textDocument/prepareRename`（カーソルがある出現の文字列と範囲）と`textDocument/rename`（**WorkspaceEditではなく計画**）で答える。対象は**名前ではなくSubject**で選び、宣言と使用を同じ計画に載せる。参照集合が確定できないときは`complete: false`と未収載の場所を出して、人が判断できるようにする。実データで確かめたところ、Source Indexは全出行を載せるのでなく、**永続化マッピングとSQL書き換えが書く場所も未収載になる**（参照Workspaceで3件）。このため、計画の完全性は断言できない。
- **動く（E1、F2とquick fixの経路）**：`e1-editor.test.ts`が、エディタ自身の `executeDocumentRenameProvider`（F2が押す道）と `executeCodeActionProvider`（quick fixが押す道）を呼び、**読み取り専用の境界そのもの**を確かめた。実測は`rename-path=not-applicable`（改名計画は提供され、何も適用されない）と`codeActions=0`（Adapterが宣言しないので、0件が正しい答え）である。もし改名経路がWorkspaceEditを返していたら、Adapterが読み取り専用の境界を破っており、試験がFAILする。
- **動く（E1、非ASCII行の整合）**：`e1-editor.test.ts`が、**日本語の見出しを持つ**`predicates.tei.md`の`sales.code_non_empty`を、エディタの標準コマンドで問い、**宣言位置へ届いた**ことを確かめた（実測： `match=true`）。この実測は、Adapterが常に `positionEncoding: "utf-8"` を答えていた時点のものである（§3.2）。
- **動く（E1、絵文字行の整合）**：`e1-editor.test.ts`が、**BMP外の絵文字（😀）を日本語の見出しに含む**`emoji-probe.tei.md`の`sales.emoji_probe`を、エディタの標準コマンドで問い、**宣言位置へ届いた**ことを確かめた（実測： `match=true`）。fixtureはlauncherが作る一時copyへ置く。**tracked な `reference/workspace` に置くと、受理baselineを固定している定数が壊れる**（実測： CIの`tagged-target-binaries`が赤になった）。確かめ用のfixtureは共有の対象ではなく、各自の一時copyに置く。
- **動く（E2、実IDE経由の適用）**：クライアント拡張の `applyPlan.applyRenamePlan` が、完全な計画をWorkspaceEditへ写して `Workspace.applyEdit` に渡す。**書く権限はエディタの保存経路にあり、サーバは書かない**（§5.4.2の設計どおり）。部分的な計画は拡張側でも拒む（adapterの `planToWorkspaceEdit` と同じguard）。サーバが検証していない計画（`applicable` が `true` でない）、取り直すと変わる計画、未保存の本文も拒む。
- **動く（E2、CLI入口）**：`tei rename-plan` が、計画の算出と適用の**二つの入口のうちのCLI側**を提供する。既定は読み取り専用（計画を答えて何も書かない）、`-apply` で `ApplyRename` 経由の**全体か無か**の適用（diskが計画と違えば `RENAME_APPLY_REFUSED` で拒否し、何も書かない）。旗は `{-workspace, -subject-kind, -subject-id, -new-name, -apply}`。**計画することと適用することは二つの決断**であり、既定が書かないのはそのためである。
- **一部動く（E2、適用）**：`internal/sourceedit.ApplyRename` が、改名計画をSourceへ書く。**計画は適用されるか、何も起きないかのどちらか**である。全fileをまず検査し、どれか一つでも計画が記録したtextとdisk上のbytesが違えば、**1バイトも書かずに拒否する**（`stale_plan`）。部分的な改名は、Subjectが二つの綴りで呼ばれるSourceを残すので、設計が禁じる。部分的な計画（`Complete: false`）は、未収載の場所を読むまで適用を拒む（`incomplete_plan`）。
- **動く（D0、ブレークポイント相当の停止）**：`internal/execution.Breakpoints` が、**どの操作の前で止めるか**を名指す（行番号ではなく操作単位）。CLI入口は `tei run-plan -execute -breakpoint <operation>`（繰返し可能）である。**boundaryは止まった操作を1度も実行しない**（`PlanRunRequest.Breakpoints` の試験が確かめた）。`RunPlanWithBreakpoints` が止まり、**recordはそこまでに動いたStepを保持する**ので、同じrun keyで再実行すれば止まった位置の続きから始まる。止まったStepのdetailは「ブレークポイントで止まった」ことを名指し、**操作が拒んだのと区別できる**。呼出し側自身の停止理由はそのまま保たれる（ブレークポイントに付け替えない）。
- **動く（D0、読んだ入力の型）**：`reads` が**宣言済み入力の型**を運ぶ（`std.identifier`・`std.text` など。capabilityの宣言そのもの）。**値と並べて型がある**のは、デバッガの変数ペインと同じ形である。この項目が存在する前に記録されたreadsには型が無く、それは「未記録」であり「型無し」ではない。
- **動く（D0、判定の中身）**：`decision` が、**その操作が決めたこと**をboundary自身の言葉で運ぶ。capabilityが宣言して適用した効果（`effectKind`・`effectData`）と、独立観測の確認（`persistence`）。**デバッガのスタック相当は、フレームとその変更を示すものであり、これはStepごとのそれである。** リクエストで失敗したStepは決定を持たず、それは「決定なし」であり「決定不明」ではない。
- **動く（E3、委譲）**：`examples/legacy-java-adoption/delegation_test.go` が、§5.5の委譲方式を確かめる。検査をCapability・Pattern・RunPlanとして宣言し、呼出しをTEIのコマンド境界（`RunPlanThroughCommands`）へ変え、**判定の中身は既存のlegacy Javaへの委譲として残す**（`delegatingJavaExecutor`）。比較期間の記録は実行記録へ書き（読んだ入力は型付き）、観測が読んで一致を返す。語彙の写し（`not-satisfied`→`not_satisfied`）はadapterが運ぶ。
- **動く（E3、生成）**：`examples/legacy-java-adoption/generation_test.go` が、§5.6の生成方式を確かめる。宣言からJavaターゲットを生成し（生成器が解釈するのは種別 `positive` と型 `std.integer` のみ）、既存の検査と同じfixtureで一致を確かめる：生成ターゲットの答えが、明記された業務規則と、直接既存コードを呼んだ答えの、両方と一致する。生成物は DO NOT EDIT であり、一時ディレクトリへ出される（リポジトリは書かない）。
- **隙間（生成器の範囲）**：種別 `relation-unique` はRelationとtarget側Attributeを参照するため、例の単一Attributeの生成器の形に収まらない。その生成は規則機械（決定表・typed predicates）の確定後の課題であり、受け入れ側（写し方と比較期間）はこの例で確かめた。
- **動く（E3、C#の検収）**：`csharpverify_test.go` が、§5.4の三つを確かめる。`TeiFailure.cs` が、Java側と同じ四軸・同じwire名・同じ二つの不変条件を持つC#のレコードである（§5.4.1 の設計どおり）。5つのcase（正当な形2つ、不正な形2つ、効果確定の技術障害1つ）とwire名の一致を実行で確かめ、`ALL-CASES-OK` を出す。.NET SDKが無い環境ではスキップする。
- **未実装**：E1の残り（描画の見た目、Eclipse LSP4E、**宣言を無視する他のクライアント**）。

E1の次の一歩は、**描画の見た目をスクリーンショットで確認すること**である。経路は揃った。見た目は別の受入である。

D0の「実行の入口からこの答えを届けること」は届いた。`internal/execution.CapabilityStepRunner` が、capabilityが宣言する入力ごとに reads を記録する（呼出し側が値を渡したものは値を、渡していないものは`unread`を）。実行の入口がjournalを書けば、観測が返す項目（steps・unresolved・stepResults・reads）が実測として届く。

## 7. 関連

- [#3788](https://github.com/hat47x/tei-platform/issues/3788) 保存前の診断・参照移動と安全な改名（E1/E2の正本）
- [#1824](https://github.com/hat47x/tei-platform/issues/1824) TEI Studio（Wails第一候補のまま。LSPは別入口）
- [#2513](https://github.com/hat47x/tei-platform/issues/2513) Java型付きLibrary生成
- [#4435](https://github.com/hat47x/tei-platform/issues/4435) .NET/C# Target Generatorの評価
- [ADR-0048](../adr/0048-shared-application-api-and-transport-adapters.md) 共通アプリケーションAPIと入口別Adapter
- [ADR-0004](../adr/0004-source-to-canonical-traceability.md) SourceからCanonicalへのbyte基準の追跡
- [ADR-0043](../adr/0043-target-native-artifacts-without-tei-host.md) TEI Hostを必要としない成果物
- [`tools/reference-mcp-readonly-adapter/`](../../tools/reference-mcp-readonly-adapter/README.md) 同じ薄いAdapterの先例（MCP）
- [`tools/reference-lsp-readonly-adapter/`](../../tools/reference-lsp-readonly-adapter/README.md) E0の実装
- [`examples/legacy-java-adoption/`](../../examples/legacy-java-adoption/README.md) E3のJava併存例
- [`internal/executionobservation/`](../../internal/executionobservation/README.md) D0の読取り専用投影
- [`reference/tei-vscode-lsp-client/`](../../reference/tei-vscode-lsp-client/README.md) E1のVS Codeクライアント
