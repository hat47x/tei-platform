# plugin-dependency-closure に Workspace 宣言由来の経路を足せるか（実現可能性分析）

git rev-parse HEAD: 392df7c07e4e3efaca4bdf3c2b027741ae0ae6c3

## 1. Workspace から plugin.Definition を取得できるか
- `findDeclaredPlugin` 関数は Workspace が読み込んだカタログ (`w.Plugins`) から ID で直接検索し、`plugin.Definition` を返すだけで依存解決は行わないことが明示されている。`cli_plugin_dependency_closure.go:127-136`
- `plugin.ResolveDependencyClosure` の呼び出し元で `declared, ok := findDeclaredPlugin(w.Plugins, pluginID)` が使用され、既に宣言済みの定義を取得できる。

## 2. ResolveDependencyClosure の入力と非選択事項
- ドキュメントコメントは `dependency_closure.go:99-107` にあり、関数は **「宣言された依存をカタログに対して歩く」** だけを行い、環境選択やプロバイダバインディング等は行わないことが記載されている。
- 具体的には、**environment-selection などは NotEstablished に固定で含まれる** (`dependency_closure.go:86-94`). したがってこの関数は環境決定を行わない。

## 3. Workspace 定義を渡す呼び出しは既存ウォーカーの再利用か新規解決器か
- `cli_plugin_dependency_closure.go` のコメント `14-20` で、`-plugin` モードは **同じウォーカー (`plugin.ResolveDependencyClosure`) に同じカタログを渡すだけ** で、**新しい解決ロジックは追加しない** と明示している。
- したがって Workspace 宣言由来の定義を取得し、既存 `ResolveDependencyClosure` に渡すだけで **再利用** となり、**第二の解決器は作られない**。

## 4. 境界・リスク
- `DependencyClosure.NotEstablished` に `environment-selection` が常に含まれる (`dependency_closure.go:86-94`) ことから、**環境選択は結果に含まれず、呼び出し側が別途実行する必要がある**。
- Workspace から取得した定義が正しく宣言されていない場合は `findDeclaredPlugin` が失敗し、CLI は入力エラーになる (`cli_plugin_dependency_closure.go:80-87`). これは既存のエラーハンドリングでカバーされる。
- 既存の `ResolveDependencyClosure` は **同じ resolvePlugin** を内部で使用し、別途選択ロジックを導入しなければ既存の挙動を変えない。

## 5. 既存 CLI パスで定義取得は可能か
- `cli_plugin_dependency_closure.go` 自体が `-plugin` フラグで **Workspace に宣言されたプラグイン ID を受け取り、内部で `findDeclaredPlugin` を呼び出す** (`cli_plugin_dependency_closure.go:79-89`). したがってこの CLI が**既に** 宣言プラグインの取得と閉包計算を行うモードを提供している。
- 追加の CLI は不要で、`-plugin` モードに ID を渡すだけで目的が達成できる。

## 結論
**足せる**。`-plugin` モードは既存のウォーカー (`plugin.ResolveDependencyClosure`) を再利用し、Workspace 宣言から取得した `plugin.Definition` をそのまま渡すだけで実装でき、第二の解決器を作る必要はない。唯一の注意点は環境選択が `NotEstablished` に列挙されている点で、環境は別途解決する必要があるが、これは既存設計の範囲内である。

## この分析が確認していないこと
- 実際の CLI 実装が `-workspace` と `-world` の相互作用で期待通りにカタログを生成できるか（実行時のロードロジック）。
- 追加のフラグや UI が必要になる場合のユーザー体験への影響。
- 将来的に `ResolveDependencyClosure` の内部実装が変更された際の互換性。