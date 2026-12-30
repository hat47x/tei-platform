# 直下の実行用ファイル

`tools/` 直下に置く実行用ファイル。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

この一覧は [`../README.md`](../../README.md) の索引から辿ります。

| ファイル | 役割 |
| --- | --- |
| [`generate-externalanalysis-fixtures.ps1`](../generate-externalanalysis-fixtures.ps1) | REA保存済み解析の合成Fixtureを用意するPowerShellスクリプト。実ツールの新規観測やOwner意味受理を示すものではない |
| [`ci-workflows-test.py`](../ci-workflows-test.py) | 手動CIの版ずれ・作業領域検査と、自動健全性CIの公開PR境界・mainへのpush経路（コミットごとの同時実行集合、検査手順のシェル）を、隔離したGit環境で再現する回帰試験（`python3 tools/ci-workflows-test.py`）。本物のCIの実行、実際のpushイベントの挙動、TEI全体検証は扱わない |
| [`verify-critical-path-e1-archive.py`](../verify-critical-path-e1-archive.py) | E1合成証拠の8件原本と固定SHA目録、R0/R1/R2・未資格状態を照合する（製品Gateの検査ではない） |
| [`test-critical-path-e1-archive.py`](../test-critical-path-e1-archive.py) | E1保全検査の改ざん・欠落・偽資格の回帰試験 |
| [`verify-month-end-close-correction.py`](../verify-month-end-close-correction.py) | `reference-month-end-close-correction`の全試験(工程1〜6)を、Dockerで起動した使い捨てのPostgreSQLで実行し、skipが0件であることと観測値、PythonとSQLiteの版をreceiptへ残す。作ったコンテナーだけを終了時に削除する |
| [`verify-order-assist-provider-offline.py`](../verify-order-assist-provider-offline.py) | `reference-order-assist-provider-offline`の全試験(工程7・8、C5)を、Dockerで起動した使い捨てのPostgreSQLで実行し、skipが0件であることと観測値、GoとNode.jsの版、C5の通しの記録の要約をreceiptへ残す。作ったコンテナーだけを終了時に削除する |
| [`verify-order-data-realization.py`](../verify-order-data-realization.py) | `reference-order-data-realization`の全試験(工程1〜10)を、Dockerで起動した使い捨てのPostgreSQLで実行し、skipが0件であることと、通しの記録(失敗注入と完了条件の合否)の要約、GoとPythonとSQLiteの版をreceiptへ残す。作ったコンテナーだけを終了時に削除する |
| [`verify-order-migration-dual-db.py`](../verify-order-migration-dual-db.py) | `reference-order-migration-dual-db`の全試験を、Dockerで起動した三つの使い捨てPostgreSQLで実行し、skipが0件であることと観測値をreceiptへ残す。作ったコンテナーだけを終了時に削除する |
| [`verify-order-rollout-host-continuity.py`](../verify-order-rollout-host-continuity.py) | `reference-order-rollout-host-continuity`の全試験(工程1〜5)を、Dockerで起動した使い捨てのPostgreSQL(乱数のパスワード)で実行し、skipが0件であることと観測値、通しの記録の要約、試験の出力にパスワードと接続先がないことをreceiptへ残す。`--race`で競合検出つき。作ったコンテナーだけを終了時に削除する |
| [`verify-order-rollout-host-continuity-test.py`](../verify-order-rollout-host-continuity-test.py) | 上の検収スクリプトのreceipt判定の回帰試験。親試験のPASSが、子試験の欠落やskipを隠さないことを、Dockerを起動しない合成の試験イベントで確かめる（本物のPostgreSQL実行やreceiptの内容そのものは扱わない） |
| [`verify-order-web-delivery-member.py`](../verify-order-web-delivery-member.py) | `reference-order-web-delivery-member`の全試験(工程6)を、Dockerで起動した使い捨てのPostgreSQLで実行し、skipが0件であることと観測値、通しの記録の要約をreceiptへ残す。作ったコンテナーだけを終了時に削除する |
| [`verify-plugin-build-supply.py`](../verify-plugin-build-supply.py) | `reference-plugin-build-supply`の全試験(工程1〜4)を、清浄な複製(作業ブランチのコミットの浅いcloneなど)の上で、ネットワークからモジュールとツールチェーンを取得せずに実行し、skipが0件であることと観測値、通しの記録の要約、Goの版、試験の後も作業ツリーが清浄であることをreceiptへ残す。Dockerは使わない |
| [`verify-order-multilingual-operation.py`](../verify-order-multilingual-operation.py) | `reference-order-multilingual-operation`の全試験(工程1〜6)を、清浄な複製の上で、Dockerで起動した使い捨てのPostgreSQLで実行し、skipが0件であることと、通しの記録(失敗注入、完了条件、条件付きの条件の合否)の要約、Go・Python・SQLite・Nodeの版、試験の後も作業ツリーが清浄であることをreceiptへ残す。作ったコンテナーだけを終了時に削除する |
| [`verify-external-adoption-authority.py`](../verify-external-adoption-authority.py) | `reference-external-adoption-authority`の全試験(工程1〜4)を、清浄な複製の上で、ネットワークからモジュールとツールチェーンを取得せずに実行し、skipが0件であることと、通しの記録(失敗注入と完了条件の合否、信頼の時点)の要約、Goの版、試験の後も作業ツリーが清浄であることをreceiptへ残す。Dockerは使わない |
| [`verify-order-rule-design.py`](../verify-order-rule-design.py) | `reference-order-rule-design`の全試験(工程1〜6)を、清浄な複製の上で、ネットワークからモジュールとツールチェーンを取得せずに実行し、skipが0件であることと、通しの記録(失敗注入と完了条件の合否、未検証の一覧)を確かめて受領記録を出す。Node.jsとOpenSSHが要り、Dockerは使わない。`--repeat N`で判定と診断の安定を比べる |
| [`self-build-ci-contract-test.py`](../self-build-ci-contract-test.py) | セルフビルド専用CIの起動漏れと証拠欠落を、ワークフロー定義から検査する局所回帰試験 |
| [`verify-critical-path-e1-e2-join.py`](../verify-critical-path-e1-e2-join.py) | 保存済みのE1とE2a-1の二つの記録を、証拠の差し替えや水増しなしに突き合わせる。同一の実行系列であることは示さない |
| [`test-critical-path-e1-e2-join.py`](../test-critical-path-e1-e2-join.py) | 上記の突き合わせに対する、証拠の差し替え・水増しの回帰試験 |
| [`verify-e2a1-postgres-archive.py`](../verify-e2a1-postgres-archive.py) | 保存済みのE2a-1実PostgreSQL試験記録1件について、保存内容の不変と試験限りの範囲を照合する。PostgreSQLの再実行はしない |
| [`test-e2a1-postgres-archive.py`](../test-e2a1-postgres-archive.py) | E2a-1保存記録の改ざんを想定した回帰試験 |
| [`check-core-isolation.sh`](../check-core-isolation.sh) | 合成基盤の隔離試験と別モジュールからの公開API試験 |
| [`check-real-postgres-skip.sh`](../check-real-postgres-skip.sh) | `go test -v` のSKIPが実PostgreSQLのDSN理由で起きていないことを、SKIP行の直前の診断行から確かめる。DSNゲート試験の名前付きPASS必須要求を補う |
| [`verify-composition-reference.sh`](../verify-composition-reference.sh) | 固定したクリーンな版で合成基盤・項目対応・実Process・中核独立性を検査し、結果を標準出力へ返す。全体健全性と本番移行の判定は別に行い、申し送りは[#1223](https://github.com/hat47x/tei-platform/issues/1223)へ記載する |
| [`repository-health-check.sh`](../repository-health-check.sh) | 形式、静的検査、全Goテスト、参照Workspaceの検証 |
| [`run-business-procedure-gate-a.sh`](../run-business-procedure-gate-a.sh) | 業務手順Gate Aの検証 |
| [`run-first-web-target-gate-c-evidence.sh`](../run-first-web-target-gate-c-evidence.sh) | Gate C用のウェブ実行根拠の取得 |
| [`run-first-web-target-r7a-handoff.sh`](../run-first-web-target-r7a-handoff.sh) | R7A引継ぎ根拠の取得 |
| [`run-first-web-target-r7b-intake.sh`](../run-first-web-target-r7b-intake.sh) | R7B入力根拠の取得 |
| [`run-first-web-target-r7b-local-qualification.sh`](../run-first-web-target-r7b-local-qualification.sh) | R7Bのローカル検証 |
| [`run-first-web-target-r7b-replay-plan.sh`](../run-first-web-target-r7b-replay-plan.sh) | R7Bの再生計画検証 |
| [`run-knowledge-portability-reference-evidence.sh`](../run-knowledge-portability-reference-evidence.sh) | 知識移植の参照根拠の取得 |
| [`run-repository-local-qualification.sh`](../run-repository-local-qualification.sh) | リポジトリのローカル検証 |
| [`verify-cli-c1-local.sh`](../verify-cli-c1-local.sh) | CLIのC1検証 |
| [`verify-first-web-target-r7b-integration-receipt.sh`](../verify-first-web-target-r7b-integration-receipt.sh) | R7B統合記録の照合 |
| [`verify-first-web-target-r7b-post-merge.sh`](../verify-first-web-target-r7b-post-merge.sh) | R7B統合後の状態検査 |
| [`business-procedure-gate-a-critical-tests.txt`](../business-procedure-gate-a-critical-tests.txt) | Gate Aの確認対象となる重要テストの一覧 |
| [`check-core-identity-isolation.sh`](../check-core-identity-isolation.sh) | 合成基盤の識別子まわりの隔離試験 |
| [`check-core-subject-isolation.sh`](../check-core-subject-isolation.sh) | 合成基盤の主体まわりの隔離試験 |
| [`check-reference-plugin-bundle-isolation.sh`](../check-reference-plugin-bundle-isolation.sh) | `reference-plugin-bundle`の隔離試験 |
| [`check-reference-plugin-wasi-smoke.sh`](../check-reference-plugin-wasi-smoke.sh) | `reference-plugin-wasi-smoke`の実行 |
| [`check-reference-project-plugin-isolation.sh`](../check-reference-project-plugin-isolation.sh) | 案件専用参照プラグインの隔離試験 |
| [`check-transform-evidence-mutation.sh`](../check-transform-evidence-mutation.sh) | Transform Engineのソース変更が、再現可能な構築・Build Plan・Evidence v2へ伝わるかの確認 |
| [`check-transform-wasm-approved-invoke.sh`](../check-transform-wasm-approved-invoke.sh) | 署名済みReference Hostの承認を要求して、測定済みのWasm CLIを起動する確認 |
| [`check-transform-wasm-conformance.sh`](../check-transform-wasm-conformance.sh) | js/wasmの実行がネイティブのTransform wire契約を保つことの確認 |

R7Bの一回限りの準備・公開・後処理を行うスクリプトは、統合と対象ブランチの終了後に削除しました。現在の根拠確認や再現に使う検査・取得ツールは上の一覧に残しています。
| [`reference-self-build-two-stage/`](../reference-self-build-two-stage/) | stage1で作った実行ファイルをstage2のinvokerとして実起動し、invoker一致・同一レシピ・artifact一致を別々に判定する。Seed Trust・受入・権限は扱わない（#2831 SB-C1） |
| [`reference-harness-wire-summary/`](../reference-harness-wire-summary/) | 外部AIハーネスがMock Providerへ送ったHTTP要求bodyを、モデル入力と拡張field（`dsh_session_log`）を別欄で要約する参照。bodyのbyte数・SHA-256・最上位キー・event種別・水位・合成markerの出現位置を出し、既存の出力を上書きしない。送出の許可・実OS隔離・Provider側の保存は判定しない（#2515 P0-b / #2509） |
| [`reference-harness-answer-presence/`](../reference-harness-answer-presence/) | 外部Harnessの回答が、同じ実行物のCLI応答に現れた事実（属性ID・型・記号、関係、Source path・digest、World指紋、診断コード）を含むかを機械的に確かめる参照。正答の採点はせず、Reviewer-onlyの独立Expectedを置き換えない（#2509 / TAI #168） |
| [`dsh-session-evidence/`](../dsh-session-evidence/) | 外部AIハーネス（DSH）のH2 Tool-only／H3 Product Skill比較試験で、参加者Rootの構築・検証済みslot同期・1 Sessionの完全な起動証拠（CLI・引数・cwd・exit・stdout/stderr・Session ID・usage）・永続Session Logの全zstd frame展開とTool call↔result相関・TEI argv分類・Skill Tool記録・trial-group JSON組み立てを行う。合成fixtureの独立回帰テスト付き。正答・Skill効果・OS/Network強制は評価しない（#2509 / TAI #168） |
| [`reference-hash-id/`](../reference-hash-id/) | （追記） |
