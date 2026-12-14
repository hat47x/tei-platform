# `-world` 経路での `-plugin` モード実測

- HEAD: `af78c4105d`（branch `feat/p0-3-plugin-cli-matrix`）
- **性質: 実測。** `./cmd/tei` から作った実バイナリで実行し、stdout の JSON を読んだ。
- **委任の記録**: 当初 `oss-world-path-check` 子エージェントへ委任したが、**報告もファイルも残さずに終了した**。本節は私が引き取って実施した。

## 1. world JSON の生成

```powershell
.\.tmp-tei.exe world -workspace examples\first-plugin > .tmp-world-check\world.json
```

exit 0・3,697バイト。トップの鍵は `plugins`・`semantics`・`applications`・`databases`・`persistenceMappings`・`environments`・`queries` で、`plugins` は1件。

## 2. 実測結果

| コマンド | exit | `ok` | `source` | `package`欄 | `declaredPlugin.id` |
| --- | --- | --- | --- | --- | --- |
| `plugin-dependency-closure -world <w> -plugin tei.memo.store` | 0 | `true` | `declared-plugin` | **無い** | `tei.memo.store` |
| `plugin-dependency-closure -world <w> -package <SB-1>` | 0 | `true` | `package-bytes` | **有る** | （無い） |
| `plugin-dependency-coupling -world <w> -plugin tei.memo.store` | 0 | `true` | `declared-plugin` | **無い** | `tei.memo.store` |
| `plugin-dependency-closure -world <w> -plugin tei.absent.xyz` | **2** | `false` | — | — | —（`INVALID_ARGUMENT`） |
| `plugin-dependency-closure -workspace <ws> -world <w> -plugin tei.memo.store` | **2** | `false` | — | — | —（`INVALID_ARGUMENT`） |

**`-world` は `-workspace` と同じく両モードで動く。** 未宣言IDと「両方指定」は入力エラーで止まる。

## 3. `-workspace` と `-world` の一致

同じプラグインを二つの入力経路で読み、次を比べた。

| 比較項目 | `-workspace` | `-world` | 一致 |
| --- | --- | --- | --- |
| `declaredPlugin.fingerprint` | `4dd64a6e4f2c16967c93df1d82f2480a0d6e66403f61f40b8a970da52fe2d303` | 同左 | **一致** |
| `declaredPlugin.version` | `1.0.0` | `1.0.0` | **一致** |
| `closure.complete` | `true` | `true` | **一致** |

**同じ宣言を二つの経路から読むと、同じ指紋と同じ閉包になる。** これは `findDeclaredPlugin` が Workspace の宣言をそのまま引き、walker が同じ catalog を使っていることの観測である。

## 4. 不一致・異常

**なし。** 5回の実行すべてが期待どおりの `ok` と `source` を返した。

## 5. この確認が確認していないこと

- `-world` の JSON が**古い**場合（Workspace を変更した後に再生成していない world を渡す）に、指紋がどうなるかは確かめていない。本実測は同じ時点で生成した world を使った。
- `-world` 経路での `tei.memo.store` 以外のプラグイン（依存を持つもの）は試していない。本実測は依存0のプラグインで、閉包が `complete:true`・`nodes:0` になることだけを見た。**依存を持つ宣言での `-world` 経路は未実測。**
- 実 Provider の呼出し・環境選択・導入の成立は、どちらのモードでも確認していない（そもそも行わない）。
- 子エージェントの出力は存在しないため参照していない。
