# 実行中の処理を別の実行環境から引き継ぐ例

この例は、実行環境Aが管理していた処理を、実行環境Bが新しい識別値で引き継ぐ流れを、メモリ上の保存領域だけで確かめる最小の例です。Goの開発環境だけで動きます。データベースも外部サービスも使いません。

## 何を確かめられるか

絶対に避けたいのは、**停止したはずの古い実行環境が、あとから同じ処理を続けてしまう**ことです。二つの実行環境が同じ処理を同時に動かすと、外部への作用が二重になります。

そのため、処理の引き継ぎには世代を表す番号（fencing token）を使います。番号は引き継ぎのたびに増え、古い番号を持つ実行環境からの操作は拒否されます。この例は次を確かめます。

1. 実行環境Aの識別値（`fencingToken: 1`）で保存された処理を、実行環境Bが `fencingToken: 2` で引き継げる。
2. 引き継ぎ後の結果が `outcome: "reattached"`、`supervisorOwnerId: "host-b"`、`fencingToken: 2` になる。
3. 引き継ぎ後に、古い番号 `1` で再接続しようとすると拒否される。

## 実行する

リポジトリのルートから実行します。

```sh
go run ./examples/runtime-reattach
```

標準出力に引き継ぎ後の状態が JSON で出て、標準エラーに拒否の記録が1行出ます。

```text
stale host rejected: runtime handle runtime://reference/atlas-001 rejected stale fencing token 1; active=2
```

**この拒否の行は失敗ではありません。** 古い実行環境が拒まれることが、この例の確認内容です。終了コードは0です。

## 読み方

| 項目 | 意味 |
| --- | --- |
| `outcome` | `reattached` は、保存された処理を新しい実行環境へ引き継いだことを示す |
| `handle.revision` | 保存された記録の版。引き継ぎで2へ増える |
| `handle.supervisorOwnerId` | いま処理を監督している実行環境 |
| `handle.fencingToken` | 世代番号。小さい番号の操作は拒否される |
| `handle.lifecycle` | 処理の状態 |

## この例で確かめられないこと

- 実行環境の再起動をまたいだ引き継ぎ。保存領域は `NewMemoryInvocationHandleStore` というメモリ上の実装で、プロセスが終わると記録も消えます。
- 実際のプラグインのプロセスを引き継いだこと。この例の `NewReferenceReattachableRuntime` は、引き継ぎの手順を確かめるための代役です。
- 外部への作用が一度だけであること。世代番号は二重実行を防ぐための仕組みで、外部の状態を観測した証拠ではありません。

永続的な保存領域と実際のプロセスを組み合わせた確認は、[M0.24 実プロセス 準拠確認](../../docs/conformance/process-runtime-m0.24.md)の範囲です。

## 関連する文書

- [外部プロセスとして動くプラグインの参照例](../process-plugin/README.md)
- [手順9：実行中のプロセスを別の実行環境から引き継ぐ](../../docs/getting-started.md)
