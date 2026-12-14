# ウェブ実行先と判定根拠

Web実行先の構成と、その判定根拠を集める参照ツール。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

この一覧は [`../README.md`](../../README.md) の索引から辿ります。

| 場所 | 役割 |
| --- | --- |
| [`reference-first-web-target/`](../reference-first-web-target/) | 最初のウェブ実行先の参照実装 |
| [`reference-first-web-target-architecture-evidence/`](../reference-first-web-target-architecture-evidence/) | ウェブ実行先の構成根拠の確認 |
| [`reference-first-web-target-evidence-audit/`](../reference-first-web-target-evidence-audit/) | ウェブ実行先の根拠一式の監査 |
| [`reference-first-web-target-gate-c-readiness-audit/`](../reference-first-web-target-gate-c-readiness-audit/) | Gate C判定資料の検査 |
| [`reference-first-web-target-manifest-capture/`](../reference-first-web-target-manifest-capture/) | 固定した投影結果の取得 |
| [`reference-first-web-target-r7a-handoff/`](../reference-first-web-target-r7a-handoff/) | R7A引継ぎ根拠の検査 |
| [`reference-first-web-target-r7b-intake/`](../reference-first-web-target-r7b-intake/) | R7B入力根拠の確認 |
| [`reference-first-web-target-r7b-qualification-receipt-audit/`](../reference-first-web-target-r7b-qualification-receipt-audit/) | R7B検証済み記録の検査 |
| [`reference-first-web-target-r7b-replay-plan/`](../reference-first-web-target-r7b-replay-plan/) | R7B再生手順の検証 |
| [`reference-first-web-target-visual-evidence-audit/`](../reference-first-web-target-visual-evidence-audit/) | 表示根拠の監査 |
| [`reference-first-web-target-visual-replay/`](../reference-first-web-target-visual-replay/) | 表示検証の再生処理 |
| [`reference-frozen-manifest-target/`](../reference-frozen-manifest-target/) | 固定した投影結果を使う最小起動例 |
| [`reference-gate-b-final-evidence/`](../reference-gate-b-final-evidence/) | Gate Bの最終根拠の収集・照合 |
| [`reference-gate-b-readiness-artifact-audit/`](../reference-gate-b-readiness-artifact-audit/) | Gate B判定用成果物の監査 |
| [`reference-gate-b-repository-evidence/`](../reference-gate-b-repository-evidence/) | Gate Bのリポジトリ根拠の確認 |
| [`reference-generated-artifact-evidence/`](../reference-generated-artifact-evidence/) | 生成成果物の再現性根拠の確認 |
| [`reference-golden/`](../reference-golden/) | 参照用の期待出力の生成 |
| [`reference-target-package-evidence/`](../reference-target-package-evidence/) | 実行先パッケージの構成根拠の確認 |
| [`reference-critical-path-evidence-audit/`](../reference-critical-path-evidence-audit/) | クリティカルパスの根拠一式の事前検査 |
| [`reference-first-web-frozen-world-generate/`](../reference-first-web-frozen-world-generate/) | 正規化したWorldを、既存のSource loaderから書き出す構築専用の診断出力器 |
| [`reference-first-web-frozen-world-verify/`](../reference-first-web-frozen-world-verify/) | 同じ型付きIRとencoding/json規約でWorldを再直列化する読取り専用の診断 |
| [`reference-first-web-host-admission/`](../reference-first-web-host-admission/) | E1のApplication単位の選択を、Hostが保持する現在の受理snapshotと照合する検査 |
| [`reference-first-web-two-unit-e1/`](../reference-first-web-two-unit-e1/) | 第一Web TargetをBrowserとLinux/APIの二成果物へ生成し、局所的に確かめるE1実証（#1182） |
| [`reference-consumer-own-row-deployment/`](../reference-consumer-own-row-deployment/) | 消費者の行Scopeの四段を実PostgreSQLの保存先で組み立てる配備参照 |
| [`reference-identity-link-deployment/`](../reference-identity-link-deployment/) | Identity Link の provision と resolve を一つのHostに組み立てる配備参照（#3412） |

