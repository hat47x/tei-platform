# 記録された再現コマンドの再実行

- 実行日時: 2026-12-14（Asia/Tokyo）
- 作業ディレクトリ: `D:\GIT\hat47x\.scratch\wt-p03-base`
- `git rev-parse HEAD`: `d62d7ca8dbc5d60bb535d7968db041fb7d11e9e2`

## ビルド

| コマンド | exit | 結果 |
| --- | --- | --- |
| `go build -o .tmp-repro-tei.exe ./cmd/tei` | 0 | 成功（`.tmp-repro-tei.exe` 47,274,496 バイト）。以降の実行はすべてこのバイナリによる |

両文書の再現手順はビルドを含むが、指定どおりバイナリ名を `.\.tmp-repro-tei.exe` に統一したため、ビルドは1回だけ実行した。

## 実行結果

コマンド中の `$pkg` はすべて `plan\evidence\PLUGIN_CLI_LIFECYCLE_MATRIX_2026-12-14\tei-memo-store-package.json` を指す。環境変数・DB は不要で、実行できなかったコマンドは無い。

| 出典 | コマンド | exit | ok | 文書の主張 | 実測 | 判定 |
| --- | --- | --- | --- | --- | --- | --- |
| measure-install §4 | `go build -o .tmp-tei.exe ./cmd/tei`（名前のみ変更して実行） | 0 | — | ビルド成功 | ビルド成功 | 一致 |
| measure-install §4 | `plugin-plan -workspace reference\workspace -environment development -action install -package plan\...\tei-memo-store-package.json` | 0 | true | `candidates:["tei.memo.store"]`、`additional:["tei.memo.store"]`、`confirmationRequired:true`、`restartRequired:["tei.memo.store"]`、`snapshot.incoming.definitionFingerprint` と `artifactDigest` あり、`trust.signature:"not-asked"`、`revocationAsked:false` | `candidates:["tei.memo.store"]`、`additional:["tei.memo.store"]`、`confirmationRequired:true`、`restartRequired:["tei.memo.store"]`、`definitionFingerprint:"4dd64a6e…"`、`artifactDigest:"sha256:a9e1d5ec…"`、`trust.signature:"not-asked"`、`revocationAsked:false` | 一致 |
| measure-install §4 | `plugin-package-adoption -workspace reference\workspace -environment development -package plan\...\tei-memo-store-package.json` | 0 | true | `verification.verified:true`、`adoption.adoptable:false`、`blockers[0].code:"ADOPTION_ENVIRONMENT_DOES_NOT_SELECT"` | `verified:true`、`adoptable:false`、`blockers[0].code:"ADOPTION_ENVIRONMENT_DOES_NOT_SELECT"` | 一致 |
| measure-composition §再現コマンド | `go build -o .tmp-comp-tei.exe ./cmd/tei`（上と同一のビルド） | 0 | — | ビルド成功（exit 0） | ビルド成功 | 一致 |
| measure-composition #1 | `plugin-candidate-set -workspace examples\first-plugin -package $pkg -capability-kind database-provider -capability-id database.memo` | 0 | true | `result.environment:""`、`requirements[]` 1件（`plugin:"database.memo"`、`major:0`、`capability:"database-provider database.memo"`、`candidates:[tei.memo.store@1.0.0 fingerprint 4dd64a6e…]`、`ambiguous:false`、`missing:false`）、`ambiguousRequirements:[]`、`missingRequirements:[]`、`notEstablished` 9項目 | `environment:""`、`requirements` 1件（`plugin:"database.memo"`、`major:0`、`capability:"database-provider database.memo"`、`candidates:["tei.memo.store@1.0.0","fingerprint":"4dd64a6e…"]`、`ambiguous:false`、`missing:false`）、`ambiguousRequirements:[]`、`missingRequirements:[]`、`notEstablished` 9項目 | 一致 |
| measure-composition #2 | `plugin-dependency-closure -workspace examples\first-plugin -package $pkg` | 0 | true | `package.verified:true`（`bytesDigest sha256:a9e1d5ec…`、`bytesLength:452`、`findings:[]`、`checked:[]`）、`closure.root:"tei.memo.store"`、`version:"1.0.0"`、`complete:true`、`nodes:[]`、`direct:0`、`transitive:0`、`missing:[]` | `verified:true`、`bytesDigest:"sha256:a9e1d5ec…"`、`bytesLength:452`、`findings:[]`、`checked:[]`、`root:"tei.memo.store"`、`version:"1.0.0"`、`complete:true`、`nodes:[]`、`direct:0`、`transitive:0`、`missing:[]` | 一致 |
| measure-composition #3 | `plugin-dependency-closure -workspace examples\first-plugin`（`-package` 無し） | 2 | false | `error.code:"INVALID_ARGUMENT"`、`error.message:"plugin-dependency-closure requires -package"` | `error.code:"INVALID_ARGUMENT"`、`error.message:"plugin-dependency-closure requires -package"` | 一致 |
| measure-composition #4 | `plugin-dependency-coupling -workspace examples\first-plugin -package $pkg` | 0 | true | `closure` は #2 と同一、`coupling.root:"tei.memo.store"`、`rows:[]`、`unresolvedRows:[]`、`capabilityCount:0`、`directCount:0`、`transitiveCount:0`、`notEstablished` 11項目 | `closure` は #2 と同一（`complete:true`、`nodes:[]`、`direct:0`、`transitive:0`）、`root:"tei.memo.store"`、`rows:[]`、`unresolvedRows:[]`、`capabilityCount:0`、`directCount:0`、`transitiveCount:0`、`notEstablished` 11項目 | 一致 |
| measure-composition #5 | `plugin-inventory -workspace reference\workspace -environment development` | 0 | true | `environment:"development"`、`scanState:"complete"`、`settingsVersion:null`、`confirmed:false`、`resolver:{resolved:true}`、`rows` 8件（各 `reasonCodes:["grant-unverified","runtime-unverified"]`、`remediation:["supply-plugin-lock"]`、`impact:"unknown"`、`notModelled:["install","enable","init-failure","invocation","effect"]`）、`totals:{pluginsDeclared:8,pluginsSelected:8,pluginsResolved:8,pluginsWithGaps:8,pluginsTotal:8}` | `environment:"development"`、`scanState:"complete"`、`settingsVersion:null`、`confirmed:false`、`resolver:{resolved:true}`、`rows` 8件（全件 `reasonCodes:["grant-unverified","runtime-unverified"]`、`remediation:["supply-plugin-lock"]`、`impact:"unknown"`、`notModelled:["install","enable","init-failure","invocation","effect"]`）、`totals:{pluginsDeclared:8,pluginsSelected:8,pluginsResolved:8,pluginsWithGaps:8,pluginsTotal:8}` | 一致 |
| measure-composition #6 | `plugin-resolve -workspace reference\workspace -environment development` | 0 | true | `environment:"development"`、`plugins` 8件（すべて `1.0.0`）、`capabilities` 12件、`resolver` 鍵と `notEstablished` 鍵は無い | `environment:"development"`、`plugins` 8件（全て `1.0.0`）、`capabilities` 12件、`resolver` 鍵なし、`notEstablished` 鍵なし | 一致 |
| measure-composition S1（補助） | `plugin-candidate-set -workspace examples\first-plugin -package $pkg`（能力フラグ無し） | 0 | true | `requirements:[]`、`ambiguousRequirements:[]`、`missingRequirements:[]` | `requirements:[]`、`ambiguousRequirements:[]`、`missingRequirements:[]` | 一致 |
| measure-composition S2（補助） | `plugin-inventory -workspace reference\workspace -environment development -plugin-lock reference\workspace\.tei\plugin-lock.json` | 0 | true | 各 row の `reasonCodes:null`、`impact:"resolved"`、`totals.pluginsWithGaps:0`、`confirmed:false` と `settingsVersion:null` は不変、`levels` の `editor.database_workbench` は `unsupported`/`feature-not-provided` のまま | 8 row 全て `reasonCodes:null`、`impact:"resolved"`、`totals.pluginsWithGaps:0`、`confirmed:false`、`settingsVersion:null`、`editor.database_workbench` は `status:"unsupported"`・`reasonCodes:["feature-not-provided"]` | 一致 |
| measure-composition S3（補助） | `plugin-candidate-set -workspace reference\workspace -package $pkg -capability-kind database-provider -capability-id database.absent` | 0 | true | `requirements[0]` が `plugin:"database.absent"`、`major:0`、`capability:"database-provider database.absent"`、`candidates:[]`、`ambiguous:false`、`missing:true`、`missingRequirements:["database-provider database.absent"]` | 同左（`candidates:[]`、`ambiguous:false`、`missing:true`、`missingRequirements:["database-provider database.absent"]`） | 一致 |
| measure-install §1 表（§4 外の補助） | `plugin-plan -workspace examples\first-plugin -environment development -action install -package $pkg` | 0 | true | `candidates:[]`、`additional:[]`、`confirmationRequired:false`、`reasons[0].code:"plan-tampered"`（メッセージ: `plugin tei.memo.store is already declared at 1.0.0; install would repeat the declaration`） | `candidates:[]`、`additional:[]`、`confirmationRequired:false`、`reasons[0].code:"plan-tampered"`、メッセージは文書と同一 | 一致 |
| measure-install §1 表（§4 外の補助） | `plugin-plan -workspace examples\first-plugin -environment development -action install -package $pkg -signature <存在しないパス>` | 2 | false | `INPUT_LOAD_FAILED`、`open <path>: The system cannot find the file specified.` | `error.code:"INPUT_LOAD_FAILED"`、`error.message:"open plan\evidence\...\does-not-exist.sig: The system cannot find the file specified."` | 一致 |
| measure-install §1 表（§4 外の補助） | `plugin-plan -workspace examples\first-plugin -environment development -action disable -plugin tei.memo.store` | 0 | true | 計画は返る（`-action disable` は trust 材料を受け取らない） | `action:"disable"`、`confirmationRequired:false`、`ok:true`（計画を返した） | 一致 |
| measure-install §1 表（§4 外の補助） | `plugin-package-adoption -workspace examples\first-plugin -environment development -package $pkg` | 0 | true | `verified:true`、`adoptable:false`、`ADOPTION_PACKAGE_ALREADY_DECLARED` | `verified:true`、`adoptable:false`、`blockers[0].code:"ADOPTION_PACKAGE_ALREADY_DECLARED"` | 一致 |

集計: 再現コマンド節の実行 11件（ビルド2行は同一コマンドのため1回実行）＋ §4 外の補助実行 4件 = 15件。一致 15件、不一致 0件、実行できなかった 0件。

## 不一致の詳細

なし。

## この確認が確認していないこと

1. **HEAD は文書と一致しない。** 文書（measure-install・measure-composition）は HEAD `d19cbcde4f` 時点の実測であり、本再実行は HEAD `d62d7ca8db` で行った。この差があっても上記 15 件の文書の主張はすべて再現したが、文書作成時と同一のコミットでの再現ではない。
2. **JSON の全フィールドは突き合わせていない。** 表の「実測」は文書が名指ししたフィールド（`candidates`、`confirmationRequired`、`trust.signature`、`requirements`、`environment`、`closure.*`、`reasons[].code`、`blockers[].code` など）の値を抜き出したもので、応答全体の完全一致は確認していない。指紋・ダイジェストの値は先頭のみ照合した（例 `4dd64a6e…`）ほかは完全値を確認した。
3. **文書の解釈・「確認したこと」の妥当性は確認していない。** 本確認は「記録されたコマンドが記録どおりの出力を返すか」だけを見ており、各節の主張（例「候補集合は環境を参照しない」等）の論理的妥当性は再検討していない。
4. **「導入された」「有効化された」「署名が検証された」「Grant が得られた」ことは確認していない。** 実行した `plugin-plan`／`plugin-package-adoption` はいずれも読み取り専用の投影であり、`notModelled`／`notEstablished`／`authorityLimits` にその旨が明示されている。実環境の権威ある確定・実起動・実効は本確認の範囲外。
5. **ビルドは文書のバイナリ名と異なる。** 指示に従い `.tmp-repro-tei.exe` を使った。文書は `.tmp-tei.exe`／`.tmp-comp-tei.exe` を記録している。
6. **副作用の有無は git status のみで確認した。** 実行前後で `reference/workspace` と `examples/first-plugin` に差分は出ていない（作業ツリーの未追跡は本レポート自身のみ）。ただしファイル内部の mtime 変化等は追跡していない。
7. **環境変数・DB・外部サービスに依存するコマンドは無かった**ため「実行できなかった」は 0 件だが、これは今回の対象コマンドがすべてローカルの読み取り専用コマンドだったことによる。
