# 署名の作者側の入口——外部開発者が製品CLIだけで「作る→署名する→渡す」を通す（2026-12-13）

Issue: [#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)

## 1. 現在地と、この設計が決めること

署名の検査（`plugin-package-verify -signature`）・鍵台帳の束縛（`-trusted-keys`）・失効の拒否（`-revocations`）・決定の入口への材料供給・適合性と切替・適用前の照合まで積んだ。**利用者側の問いは、製品CLIで全部できる。**

しかし**作者側が開いていない**。`internal/plugin.SignPluginPackage` は実装済みだが、`origin/main` を通して呼ぶ製品コードはなく（呼び出しは試験のみ）、外部開発者は sidecar を作るのに Go を書くか、証跡用の補助プログラムを使うしかない。**最初の要求（外部開発者によるプラグイン開発）に対して、輪が片側だけ開いている。**

この設計が決めること:

1. 作者が**自分の鍵で sidecar を作る**入口
2. **正規のSB-1バイト列にだけ署名する**（署名はバイト列に対するもの）
3. 秘密鍵を**決して出力しない**
4. 既存ファイルを**黙って上書きしない**

## 2. 決定1: 鍵は呼び手が用意し、CLIは読むだけ

- `-key` は**ファイルのパス**。内容は hex で、**32バイトseed か 64バイト秘密鍵**のどちらか
- それ以外の長さは**拒否**する（切り詰めたり補ったりしない）。**読み違いをした鍵で署名すると、作者が持っていない鍵の署名ができる**
- **鍵の生成と保管はこの入口の仕事ではない。** 利用者の運用であり、CLIは「渡された鍵で署名する」だけである（`openssl` などが作った鍵を使える）

**捨てた選択肢**: CLIが鍵を生成する（`-generate-key`）。**鍵の生成は運用の決定**（保管場所・権限・ローテーション）を伴い、署名の入口に混ぜると「生成した鍵をどこかに書く」経路を製品が持つことになる。

**捨てた選択肢**: 秘密鍵を引数で渡す（`-key-hex`）。引数はシェル履歴・プロセス一覧・CIログに残る。**ファイルパスだけを受け、内容は読む**。

## 3. 決定2: 署名するのは正規のSB-1バイト列だけ

- 署名の前に**パッケージを検証**する。`verified:false` なら**署名しない**——拒否されたバイト列への sidecar は、どの検証も通らないパッケージに添える保証であり、利用者を誤らせる
- 拒否のメッセージは**検証の拒否コードを名指す**（`PACKAGE_TRAILING_BYTES` 等）。作者は何を直すかを読める
- これは既存の `plugin-package-verify` と**同じ検証**を使う。**第二の正規形判定を作らない**

## 4. 決定3: 出力は利用者が同じCLIで検査できる形。秘密鍵は出さない

- 書くのは**署名sidecar そのもの**（`tei.plugin-signature/v0`）であり、`plugin-package-verify -signature` がそのまま読める
- 封筒が報告するのは**公開鍵の指紋**（`sha256:` の hex）だけである。**秘密鍵は応答にもログにも出さない**——sidecar が公開鍵を持つのは公開の事実だが、応答で見るべきは「どの鍵で署名したか」の短い名前である
- **`-out` の既存ファイルは上書きしない。** sidecar は配布物であり、利用者が既に握っている写しを黙って置き換えると、その記録が指す中身が変わる。既存の `writeFileNoClobber` を使う
- `-signed-at` は任意（省略時は現在UTC）。**記録であり、検査ではない**——署名sidecar の `signedAt` はどの検査でも比較されない（時計に依存する検査は時計がずれた環境で誤拒否を生む）

## 5. 決定4: 作者と利用者の語彙を増やさない

- 作者側の報告は**新しい拒否語彙を持たない**。拒否は既存の `INVALID_ARGUMENT`・`INPUT_LOAD_FAILED` と、検証の既存コード（`PACKAGE_*`）で述べる
- 天井（`notEstablished[]`）は署名・束縛・失効の既存語を使う: `publisher-key-binding`・`revocation`・`trust-directory`・`install-or-enable`
- **作者の鍵は作者の主張である。** 署名が通ったことは「誰が信頼できるか」を確立しない——それは利用者の信頼集合が答える（`-trusted-keys`）

## 6. 往復（この設計が通す道）

```
作者:  plugin-package-materialize  →  plugin-package-sign  →  （パッケージと sidecar を渡す）
利用者: plugin-package-verify -signature            （署名の答え）
        plugin-package-verify -signature -trusted-keys   （束縛の答え）
        plugin-package-verify -signature -revocations    （失効の答え）
        plugin-package-adoption／conformance／switch／plugin-plan／plugin-plan-recheck
```

**作者が自分の側で `-signature` を付けて読み直せる**ことも、この入口の一部である（署名したものが検査を通ることを、渡す前に確かめられる）。

## 7. 何を確立し、何を残すか

確立する:

- 作者が製品CLIで sidecar を作れること、その sidecar が利用者の `-signature` で同じ答えになること
- 正規形でないバイト列への署名の拒否、鍵の長さの拒否、既存ファイルの非上書き
- 秘密鍵を出力しないこと

残す（他Owner・運用）: **鍵の生成と保管**（利用者の運用）、適用（#2550/#2553）、Lockの形（ADR-0050/#5774）、consumer-adoption・runtime-authority（#1104/#1105/#2604/#951）、build-execution・publication（#2589系）。

## 8. 試験で観測すること

- 署名 → `plugin-package-verify -signature` が `verified` を返し、署名者が一致すること
- 署名 → `-trusted-keys`（同じ鍵を台帳に載せる）が `keyBinding.status:"bound"` を返すこと
- 正規形でないパッケージは**署名しない**こと（検証の拒否コードが応答に載る）
- 32/64 以外の長さの鍵を拒否すること
- 既存の `-out` を上書きしないこと
- 応答に秘密鍵が出ないこと（応答のどこにも鍵の hex が現れない）
- 実CLIで往復を固定すること
