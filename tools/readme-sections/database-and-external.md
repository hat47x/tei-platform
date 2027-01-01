# データベースと外部接続

実DB・外部接続を扱う参照ツール。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

この一覧は [`../README.md`](../../README.md) の索引から辿ります。

| 場所 | 役割 |
| --- | --- |
| [`reference-data-first-persistence/`](../reference-data-first-persistence/) | Dataに手書きの宣言を重ね、実PostgreSQLで実行前の確認・書込み・別接続の再読込を一巡する確認（生成・認可・製品E2は対象外） |
| [`reference-external-query-evidence/`](../reference-external-query-evidence/) | 外部問合せの実行根拠を確認 |
| [`reference-cache-full-vs-incremental-verification/`](../reference-cache-full-vs-incremental-verification/) | フルビルドと増分ビルドの所要時間を同一条件で測り、検証フレームワークの入力を比べる（#4277） |
| [`reference-external-role-dispatcher/`](../reference-external-role-dispatcher/) | ロール別の作業取得・モデル選択・排他 lease・エスカレーション・PR レビューを一つの CLI で確認（#4218。DSH adapter は dry-run 既定で、実際の自動起動は行わない） |
| [`reference-month-end-close-correction/`](../reference-month-end-close-correction/) | 技術検証用サンプル`month-end-close-correction`の工程1〜6。版つきの営業日カレンダーから締め日・ジョブの予定・支払期日を確定して改訂の影響を記録し、CP932の固定長ファイルを宣言した仕様で取り込んで模擬のメッセージと一つの事象に照合し、対象月を業務キーとする締めジョブをDBの時計による貸与とDB側のフェンシングトークン検査で実行する。締めの後に順不同で届く事象を版と方針で受け付け、有効時点と記録時点の二つの軸の単価で赤黒の伝票を計上し、請求書単位・税率別の税額をPostgreSQL、Go、SQLiteで比べて締め時点の帳票をバイト単位で再出力する(PostgreSQLの一つのインスタンス。合成のファイル、模擬のメッセージ、合成の事象。SQLiteはPythonの標準モジュールでのメモリ上の計算) |
| [`reference-order-confirm-slice/`](../reference-order-confirm-slice/) | 受注確定一件を実PostgreSQLで行い、操作の文脈（業務日付を一度だけ固定し時計を読まない）、採番の確定単位（`gaps: not-allowed`は業務と同じトランザクション、`allowed`は別の短いトランザクション）、結果の三軸（入力・実行・業務）とCLIの終了コード・標準エラーへの投影を同じ試行で確かめる（#5798・#1129・#5821の最初の縦の検証）。`-mode confirm-batch`は同じ確定を注文の集合へ広げ、対象集合の一度だけの固定、宣言した確定単位（`whole`／`per-customer`／`per-order`、既定なし）、単位ごとの結果の集約と部分成功の導出を確かめる（#1130の二つ目の縦の検証）。宣言は`*.tei.md`から読まず、生成コードではない |
| [`reference-stock-movement-slice/`](../reference-stock-movement-slice/) | 第2の業務アプリケーション（`examples/stock-ledger`）の入出庫を、製品の正式な effect-commit 境界（`internal/security/effectcommit`）へ通して使い捨て実PostgreSQLへ書き、入力・実行・業務の三軸で結果を返す。業務規則（数量は正・入出庫日は棚卸基準日より後でない）は所有者のルーチンが同じ取引の中で判定し、拒否・資源競合・入力誤りを別の信号にする。再送は再書込みせず受領を返し、不明時は照会で確かめる。**参照ツールであり製品の実装ではない。在庫の現在高は更新せず、並行実行も確かめていない**（#1129・#5821） |
| [`reference-order-entry-persistence/`](../reference-order-entry-persistence/) | `order_entry`の注文を、Persistence Mappingから導いたDDLの使い捨てPostgreSQLへ書き込み、別プロセスが読み戻す確認（#1127）。実行前に物理schemaとSource revisionを別々に確かめ、書込み直前の許可確認を経て更新する。Source・Host許可は合成で、通常のWeb経路・生成CRUD・人的受理・製品E2は対象外 |
| [`reference-order-assist-provider-offline/`](../reference-order-assist-provider-offline/) | 技術検証用サンプル`order-assist-provider`の拡張工程7・8と複合シナリオC5。見積の規則の第2世代を、端末(JavaScript)、サーバ(実行体)、一括の見直し(WASI)へ配布する途中で旧版の実行先を判定から外し、オフラインの模擬端末(`reference-offline-storage`に保存)から操作単位で同期して項目単位の競合と旧単価を再検証で止め、旧世代の端末の未知の項目を保つ。値引きの承認を見積の照合値と規程の版に固定し、期間つきの代理、差戻し、規程の移行を扱い、別プロセスの模擬の外部与信の結果不明を照会で確定し、補償の途中で止めた作業者を収束させる(PostgreSQLの一つのインスタンス、同じ機械の上の模擬の端末と外部与信) |
| [`reference-order-data-realization/`](../reference-order-data-realization/) | 技術検証用サンプル`order-data-realization`の工程1〜10の通しの検証。複製した作業領域の受注へ属性を一つ加え(直接編集)、外部番号を共通受理で業務キーとして受理し、一意制約を宣言した最終版の照合値を、標準機能候補、旧構造のDBからの移行の計画と適用、一覧と親子明細、登録と別接続の再読込、SQLiteでの往復まで引き継ぐ。計画後の構造変更での停止、旧版の書き手と共存する移行と縮約の拒否、同じ外部番号の同時登録、登録後の再読込の喪失、欠番と採番元の停止、方言の差による値の変化を注入する(PostgreSQLの一つのインスタンス。SQLiteはPythonの標準モジュールでのファイル。手書きの登録アダプター、同じ機械の上の模擬の採番元) |
| [`reference-order-migration-dual-db/`](../reference-order-migration-dual-db/) | 技術検証用サンプル`order-migration-dual-db`の工程1〜6。旧DBの観測と照合値付きの移行計画、全件の写し、区切りごとの移行と効果記録を経由した参照系DBへの引当、論理デコーディングによる並走中の変更の反映、得意先マスタの項目ごとの正本と名前の分割、請求システムへの冪等な送信、切替の関門、逆同期と巻戻しの訓練を、PostgreSQLの三つのインスタンスで実行する(異種DBの要件は対象外) |
| [`reference-order-rollout-host-continuity/`](../reference-order-rollout-host-continuity/) | 技術検証用サンプル`order-rollout-host-continuity`の工程1〜5の通しの検証。開始記録の最初の命令`sales_expand/apply`を、製品の`Registry`と隔離の実行部で、別プロセスのホストAから子プロセスの移行ツールへ貸与つきで一回呼び、ホストAを止めて期限の後にホストBが排他トークンで引き継ぎ、製品の再接続で実行状態へ戻り、命令の後に取り直した観測でだけ完了とする。所有記録・貸与の権限・耐久呼出の記録はPostgreSQLに置く(サンプル固有)。貸与の更新・心拍の失敗、時計のずれ、環境計画の更新、実行状態の不明と喪失、拡張の間の旧版の書込み、秘密と具体の参照先の漏れを注入する(PostgreSQLの一つのインスタンス、同じ機械の上のホストと移行ツールの別プロセス) |
| [`reference-order-web-delivery-member/`](../reference-order-web-delivery-member/) | 技術検証用サンプル`order-web-delivery`の工程6。工程1の読込計画(`reference/web-api-contract`)から会員と社員の射影を導き、会員向けと社内向けを別プロセスの配備単位としてPostgreSQLで動かす。他人の注文と社内向けの項目を返さないこと、会員の照会の急増を429と`Retry-After`で抑えて社内の確定の応答時間を守ること、表示用キャッシュの古さを宣言した上限以内に保ち判断は正本で行うこと、一方の配備単位での剥奪が他方で上限以内に効き縮小後の行が見えないことを確かめる(PostgreSQLの一つのインスタンス、同じ機械の上の合成の負荷) |
| [`reference-oracle-local-fixture/`](../reference-oracle-local-fixture/) | 別用途の既存Oracleに一時的な検証用データを作り、ドライバー・名前付きバインド・読取り専用の効き方・検証根拠の受入れを確認 |
| [`reference-postgres-header-detail-runtime/`](../reference-postgres-header-detail-runtime/) | PostgreSQL上の親子明細処理の参照実装 |
| [`reference-postgres-integration/`](../reference-postgres-integration/) | PostgreSQL接続の統合確認 |
| [`reference-remote-supply/`](../reference-remote-supply/) | TEIが導出した公開契約（`examples/remote-supply`）だけを実装するTEI非依存の供給側HTTPサーバと、出荷CLIの実argv・実HTTPで取込み→実送出→照会→再実行を縦断する試験。公開文書と導出の同和、冪等再送、秘密値の非漏洩、同一`composition.Contract`のlocal/remote両実現を固定する。第三者サービスへの実接続は行わない |
| [`reference-postgres-migration-rendering/`](../reference-postgres-migration-rendering/) | PostgreSQL向け移行SQLの生成確認 |
