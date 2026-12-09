# 検証・参照用ツール

`tools/`には、構成検査、受入根拠の取得、参照実装、再現可能な実験に使う道具を置きます。製品の再利用可能な実装は`internal/`、入力と期待結果は`reference/`、利用例は`examples/`にあります。

表には、この階層の全ディレクトリと直下の実行用ファイルを載せています。各ツールの固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

独立した参照プラグインの検査入口は [`check-reference-plugin-isolation.sh`](check-reference-plugin-isolation.sh) です。`plugins/`配下の参照実装を一時Goモジュールへ複製してオフラインで検証します。

## 節の索引

この階層の全ディレクトリと直下の実行用ファイルを、分野ごとに分けて載せています。各行の固有の使い方や判定条件は、そのディレクトリ内のREADME・実装・Issueを正とします。

- [リポジトリ検査と共通部品](readme-sections/repository-checks.md): リポジトリ全体の構成・依存・索引を検査する道具と、複数ツールが共有する部品（65件）
- [設計、業務知識、受入れ](readme-sections/design-and-acceptance.md): 設計・業務手順・受入れ根拠を読む/照合する参照ツール（51件）
- [ビルド、配布、実行](readme-sections/build-and-run.md): 生成物のビルド・配布・実行と、その再現性を確かめる参照ツール（39件）
- [ウェブ実行先と判定根拠](readme-sections/web-targets.md): Web実行先の構成と、その判定根拠を集める参照ツール（24件）
- [データベースと外部接続](readme-sections/database-and-external.md): 実DB・外部接続を扱う参照ツール（17件）
- [形式・移行・分野別の参照](readme-sections/formats-and-migrations.md): 形式・版移行・分野別の意味づけを扱う参照ツール（55件）
- [直下の実行用ファイル](readme-sections/direct-executables.md): `tools/` 直下に置く実行用ファイル（47件）

