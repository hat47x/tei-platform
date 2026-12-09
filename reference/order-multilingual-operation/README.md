# 受注業務の英語化運用と原文改訂時の訳の失効(`order-multilingual-operation`)

運用者が、日本語で動いている受注業務を、通常のプラグインにも受注の業務定義にも手を入れずに、後から追加する英語の言語プラグインで英語でも運用できるようにする技術検証用サンプルです。確かめたいのは、日本語の原文を一度改訂したとき、確認メッセージ、画面の表示名、機能名のうち改訂した原文に従属する英訳だけが失効し、他の訳は残るか、という点です。

- 状態: 設計案は提案段階です。工程1〜6の通しの検証を[`tools/reference-order-multilingual-operation`](../../tools/reference-order-multilingual-operation/README.md)に実装しました。合成のホストと模擬の翻訳器を使い、製品の受理機構や翻訳サービスでの確認ではありません。各工程の状況は下の工程表で区別して示します。
- 設計の正本: [技術検証用サンプルの統合設計 4.8節](../../plan/design/TECH_VALIDATION_SAMPLES_DESIGN_2026-10.md#48-受注業務の英語化運用と原文改訂時の訳の失効order-multilingual-operation)。技術検証用サンプルの位置づけ、物語、受け渡しの詳細はそちらを参照してください。
- 各資産の説明と使い方は、それぞれのREADMEが正本です。この入口は工程との対応だけを示します。

## 工程

各資産は単独では別々の合成識別子と版の表記で動きます。通しの検証は、`reference/workspace`の複製と一組の識別子(所有プラグイン`sales.order_entry@1.0.0`、環境`development`、原文言語`ja-JP`、項目名`message-body`と`display-name`)の下で、各資産を変更せずに呼んでつなぎます。

| 工程 | 内容 | 前工程から受け取るもの | 使う既存資産 | 現状 |
| --- | --- | --- | --- | --- |
| 1 | 多言語に依存しない確認メッセージの原文定義 | なし(最初の工程)。日本語で運用中の受注業務(`sales.order.submit`)と、環境・固定情報 | [`reference/standard-messages`](../standard-messages/README.md)。受注業務の正本は[`reference/workspace`](../workspace/)(共有入力) | 通しの検証で実装(作業領域の複製を実際に読み込む。原文宣言は合成) |
| 2 | 英訳の後付けと、束縛・許可・上書きを経た選択 | 工程1のカタログと定義(書き換えない) | [`reference/message-localization`](../message-localization/README.md) | 通しの検証で実装(合成のホストの確認口) |
| 3 | 表示名と機能名の英語化と、版を固定した基準の配布候補 | 工程2と同じ環境・固定情報 | [`reference/multilingual-overlays`](../multilingual-overlays/README.md)、[`reference/multilingual-resources`](../multilingual-resources/README.md) | 通しの検証で実装(作業領域の経路`BuildAcceptedWorkspaceDisplay`は複製で失敗するため使わない) |
| 4 | 日本語原文の改訂と、従属する訳だけの失効・再生成 | 工程1の版、工程2の確認済みの訳、工程3の基準の配布候補とダイジェスト | [`reference/multilingual-overlays`](../multilingual-overlays/README.md)、[`reference/multilingual-resources`](../multilingual-resources/README.md)、[`reference/multilingual-integration`](../multilingual-integration/README.md) | 通しの検証で実装(突合表。`multilingual-integration`は入口がなく呼ばない) |
| 5(条件付き) | 確認メッセージに出す商品説明の訳の実DB保存と翻訳準備 | 前提が成り立った場合に限り、工程4の対象言語と失効判定の形 | [`reference/multilingual-business-data`](../multilingual-business-data/README.md) | 通しの検証で実PostgreSQLとSQLiteに保存して確認。前提(商品コードから商品説明への接続)は不成立で、完了に数えない |
| 6(条件付き) | 一括確定件数の複数形と桁区切りによる英語表示の再生成 | 工程2の確認メッセージ、工程3・4の表示名 | [`reference/multilingual-format`](../multilingual-format/README.md) | 通しの検証でメッセージの整数引数に接続し、GoとJavaScriptで一致を確認。複数形の別形はサンプルの形で、完了に数えない |

工程ごとの補足です。

- 工程4: `reference/multilingual-integration`は三つの資産を一つの合成シナリオから呼ぶ横断の試作で、識別子は一本化していません。通しの完了条件の根拠にはしません。
- 工程5: 受注明細の商品コードから商品説明へたどる接続は作業領域になく、通しの検証は`product:<itemCode>`というサンプルの対応で動かします。前提が成立するまで条件付きです。
- 工程6: 複数形の別形は、メッセージの契約(`named-v0`)にないため、通しの検証が訳の側にサンプルの形で持たせています。

## 取り込むピーキーな要件と失敗注入

要件IDの意味は、設計文書の[2章 ピーキーな要件の目録](../../plan/design/TECH_VALIDATION_SAMPLES_2026-10.md#2-ピーキーな要件の目録)にあります。「固有」は目録にない、このサンプル固有の困難です。保つものと確かめ方の詳細は、4.8節の表を参照してください。

| 要件 | 工程 | 注入する失敗 | 観測する合否 |
| --- | --- | --- | --- |
| P-MIX-03 | 4 | 原文の改訂直後に旧訳が混在したまま表示される | 同じ対象一覧の突合表で、従属訳だけが失効し、他は残る |
| P-DB-02 | 2・3 | 英語表示の許可や受理が失効する。言語プラグインを環境から外す | 英語表示は止まり、日本語の原文表示で業務が続く |
| 固有 | 3・4 | 配布候補を作った後に、環境の固定情報が差し替わる、または訳文だけが書き換えられる | 固定情報の再照合と配布候補の比較で食い違いを検出する |
| 固有 | 5 | 翻訳案の準備中に、別の担当者が原文または訳先を更新する | 現在の版を読み直して競合を拒否し、翻訳案を承認前のままにする |
| P-TX-02 | 5 | 翻訳器の呼出しが失敗、取消し、結果不明になる。機密区分の文章を外部へ送ろうとする | 結果不明を自動で再試行して公開せず、許可のない外部送信を止める |
| P-DB-04 | 5 | 日英の商品説明をPostgreSQLとSQLiteで同じ並びの一覧として取得する | 宣言した並びの鍵で、件数とハッシュが一致する |

## 通しの完了条件

必須の三条件は、[`tools/reference-order-multilingual-operation`](../../tools/reference-order-multilingual-operation/README.md)の通しの検証で、同じ記録の上で成立しました(合成のホスト、模擬の翻訳器、作業領域の複製)。観測値と、確かめていないことは同READMEにあります。

必須の条件は次の三つです。

- 同じ環境と固定情報の下で日本語原文を一度改訂すると、確認メッセージ、表示名、機能名の旧英訳が従属訳だけ失効し、独立した文章、他の言語、他の提供元の訳は残る。改訂前後の同じ対象一覧の突合表で確かめ、別々の試験の足し算では満たさない。
- 再生成した配布候補のダイジェストが改訂前と異なり、改訂前のダイジェストに固定した表示は拒否される。
- 許可、受理、固定情報の失効、または言語プラグインの撤去が起きても、日本語の原文で業務が続き、旧訳を黙って使わない。

工程5と6は、前提の接続が成立した場合に限って条件に加えます。それまでは達成済みとして数えません。

### 実行方法

作業ブランチのコミットを浅いcloneした清浄な複製で、次を実行します。Docker、Go、Python(`sqlite3`)、Nodeが必要です。

```bash
python3 tools/verify-order-multilingual-operation.py --out /tmp/tei-omo-receipt
```

## 部分工程の診断(互換入口)

次の資産は、このサンプルの部分工程の単独の診断として、現在の位置と入口のまま残します。継続的検証のパス、import関係、出力の形式、固定表が現在の配置を前提にしているためです。実行方法は各READMEを参照してください。

| 資産 | 対応する工程 |
| --- | --- |
| [`reference/standard-messages`](../standard-messages/README.md) | 1 |
| [`reference/message-localization`](../message-localization/README.md) | 2 |
| [`reference/multilingual-overlays`](../multilingual-overlays/README.md) | 3・4 |
| [`reference/multilingual-resources`](../multilingual-resources/README.md) | 3・4 |
| [`reference/multilingual-integration`](../multilingual-integration/README.md) | 4 |
| [`reference/multilingual-business-data`](../multilingual-business-data/README.md) | 5(条件付き) |
| [`reference/multilingual-format`](../multilingual-format/README.md) | 6(条件付き) |

## 基盤への改善圧力

見出しだけを示します。現状、求める条件、確認方法は、4.8節の「基盤への改善圧力と現状」を参照してください。

- 固有: 所有プラグイン、環境、原文言語、項目名の識別子が資産ごとに別の合成値である(データ)
- 固有: 原文版の導出規則が資産ごとに異なる(コア)
- 固有: 翻訳の許可と受理の確認口が、表示名とメッセージで別の型と実装になっている(プラグイン)
- 固有: 実際の作業領域に、メッセージ、言語プラグイン、翻訳の宣言がない(データ)
- 固有: メッセージの引数展開と件数書式の接続がない(実行時)
- 固有: 業務データの多言語属性が、意味モデルと受理機構に接続されていない(データ)
- 固有: Goの選択規則とSQLの現在値ビューの直接比較、PostgreSQLでの別接続の読取りと並行更新の検査がない(検証根拠)
- P-MIX-03: 言語別の配布候補の信頼と、表示側での失効の伝播が成立していない(実行時)
- P-TX-02: 翻訳依頼と応答の追跡、受理トランザクション内での再照合が未実装(ツール)
- P-DB-04: 並びと比較の意味を宣言する手段がない(データ)
