# 準拠確認の資料

このディレクトリには、特定の実装版や変更時点について、設計上の条件と実装・検査との対応を説明する資料を置きます。それぞれの資料で対象範囲と確認方法を示し、対応するコードや自動検査を追跡できるようにします。

これらの説明だけでは、現在の実装状態や本番環境での動作は保証できません。現在の状態は[実装状況](../status.md)で確認してください。実際の判定では、対象とする改訂版と検査結果を結び付ける必要があります。

新たな変更に求める条件、受け入れ基準、検査手順は[`plan/gate/`](../../plan/gate/README.md)で管理します。採用前の案や、複数の作業にまたがる機能設計は[`plan/design/`](../../plan/design/README.md)で管理します。準拠確認の説明を計画文書へ重複して置いたり、計画上の条件を確認済みの事実として記したりはしません。

## このディレクトリの資料

各資料は対象の改訂版を固定して書いています。**現在の実装状態を知るためには使わず**、[実装状況](../status.md)を参照してください。

| 資料 | 対象 |
| --- | --- |
| [M0.22.1 プラグインと実行環境の境界の準拠確認](plugin-runtime-m0.22.1.md) | プラグイン境界 |
| [M0.23 入力元から正本までの追跡可能性に関する準拠確認](source-traceability-m0.23.md) | 追跡可能性 |
| [M0.24 別プロセス型プラグイン実行の準拠確認](process-runtime-m0.24.md) | 別プロセス実行 |
| [M0.25 別プロセスの実行形式と引数の準拠確認](process-command-argv-m0.25.md) | 実行形式と引数 |
| [M0.26 PostgreSQLの実状態と期待構造の差分確認](postgres-actual-schema-m0.26.md) | 実DBの差分 |
| [M0.27 外部キーの生成と差分の準拠確認](foreign-key-drift-m0.27.md) | 外部キー |
| [M0.28 一意制約の生成と差分の準拠確認](unique-constraint-m0.28.md) | 一意制約 |
| [M0.29 高度な索引の実際値と差分の準拠確認](advanced-index-actual-diff-m0.29.md) | 高度な索引 |
| [M0.30 高度な索引の期待構造を記述する際の準拠確認](advanced-index-authoring-m0.30.md) | 高度な索引の記述 |
| [M0.31 構造差分で比較未確定を扱う準拠確認](schema-diff-unresolved-m0.31.md) | 比較未確定 |
| [M0.32 提供元固有の式の表現と比較に関する準拠確認](provider-expression-representation-m0.32.md) | 提供元固有の式 |
| [M0.33 オフラインでの物理構造生成方針の準拠確認](offline-physical-realization-policy-m0.33.md) | オフライン生成 |
| [M0.34 提供元固有の索引識別子に関する準拠確認](provider-index-identifier-m0.34.md) | 提供元固有の索引識別子 |
| [M0.35 高度な索引のマイグレーションSQL準拠確認](advanced-index-migration-rendering-m0.35.md) | 索引のマイグレーション |
| [機能の業務結果と実行エラーの準拠確認](capability-business-result-boundary-v1.md) | 業務結果と実行エラー |
| [既存認証の明示的な接続の準拠確認](legacy-authentication-binding-v1.md) | 既存認証の接続 |
| [既存認証仕様への接続アダプターの準拠確認](legacy-authentication-adapter-v1.md) | 認証アダプター |
| [既存認可仕様への接続の準拠確認](legacy-authorization-v1.md) | 既存認可の接続 |
| [CLI C1の追跡統合：検証対象と未確定事項](cli-c1-trace-integration-gate.md) | CLIの追跡統合 |
