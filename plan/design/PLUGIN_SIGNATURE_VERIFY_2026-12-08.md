# Publisher署名検証の設計（2026-12-08）

Issue: [#2044](https://github.com/hat47x/tei-platform/issues/2044)・[#5877](https://github.com/hat47x/tei-platform/issues/5877)・[#6055](https://github.com/hat47x/tei-platform/issues/6055)

## 1. 現在の天井と、この文書が決めること

SB-1 パッケージの検査（`VerifyPluginPackage`）は、バイト列が正準であり、指紋が一致し、定義が正しいため、拒否を返す。しかし検査結果は毎回 `notEstablished[]` に **`publisher-signature`** と列挙する。**バイト列が正しくても、誰が作ったかは検査していない。**

外部開発者によるサードパーティ製プラグインを配布・導入する場合、呼び手が信頼する根拠は:

- パッケージのバイト列が改竄されていないこと（`BytesDigest` が既に観測できる）
- **そのバイト列をPublisherが署名したこと**（未確立）

この文書は publisher-signature の天井を、観測できる機能へ進めるための設計を決める。

## 2. 暗号の選択（ed25519）

- **ed25519** を使う。Go 標準ライブラリ `crypto/ed25519` のみで完結し、外部依存を増やさない
- 署名の対象は **SB-1 パッケージのバイト列そのもの**（`BytesDigest` が指すバイト列）。正準JSONへの再エンコードと一致するバイト列なので、署名対象の曖昧さがない
- 署名値は **64バイトの ed25519 署名の hex 文字列**。公開鍵は **32バイトの hex 文字列**

## 3. パッケージ形式（SB-1 sig 形式）

SB-1 マニフェスト（`PluginPackageManifest`）は artifact-free でなければならない。署名をmanifestに入れると**自己言及の循環**が生じる。そこで署名は**パッケージの外**に置く。

### 3.1 署名ファイル（sidecar 形式）

```json
{
  "formatVersion": 1,
  "package": "sha256-<BytesDigest>",
  "publisher": "<canonical publisher id>",
  "publicKey": "<64-hex>",
  "signature": "<128-hex>",
  "signedAt": "<RFC3339 UTC>"
}
```

- `package` は**署名対象のバイト列のダイジェスト**。署名がバイト列に結びつくのはこの欄による
- `signedAt` は記録として残すが、**検証では比較しない**（時刻に依存する検証は、時計がずれた環境で誤拒否を生む）

### 3.2 検証の規則

1. sidecar の `package` が、検証中のパッケージの `BytesDigest` と一致しなければ拒否
2. `publicKey` が正規の ed25519 公開鍵でなければ拒否
3. `signature` が正規の ed25519 署名でなければ拒否
4. `ed25519.Verify(publicKey, packageBytes, signature)` が失敗すれば拒否
5. **検証は決定論的**。同じバイト列・同じ鍵・同じ署名は、何度検証しても同じ答えになる

## 4. 鍵の管理と信頼の根拠

この検査は**署名が鍵に対して有効か**だけを答える。**その鍵が信頼できる Publisher のものかは別の問い**であり、この検査は答えない。

- 鍵の束縛（どの鍵がどの Publisher のものか）は **別の投影**（`PublisherKeyBinding`）で扱う。この増分では実装しない
- 呼び手は検証結果の `publicKey` を見て、**自分の信頼する鍵と照合する**責務を負う。検査は `publisher` と `publicKey` をそのまま報告するので、呼び手が照合できる

**「署名が有効」は「Publisherが信頼できる」とは違う。** この区別を保つため、検査結果は毎回 `publisher-key-binding` を `notEstablished[]` に列挙する。

## 5. 実装の形（既存の入口に足す）

### 5.1 検査の追加（`VerifyPluginPackage`）

`PackageVerifyInput` に次を足す:

- `SignatureBytes []byte` — 呼び手が読んだ sidecar のバイト列。空なら署名検査は試みられない

`PackageVerification` に次を足す:

- `Signature *SignatureEvidence` — 署名検査を試みたときだけ現れる。`Status`（`verified`/`refused`/`not-attempted`）と、拒否コード・Publisher・公開鍵を持つ

### 5.2 作成の追加（`MaterializePluginPackage` は変えない）

署名の作成は**別の関数** `SignPluginPackage` にする。materialize は決定論的なバイト列を作る機能であり、鍵を扱わない。署名はその後の独立した一手順である。

## 6. CLI の入口

- `tei plugin-package-verify` に `-signature <sidecar のパス>` を足す。指定がなければ現行の検査だけを行い、`notEstablished[]` は従来どおり `publisher-signature` を列挙する
- **新しい拒否コードは既存の `findings` の語彙に足さない**。署名の拒否は `Signature.Status = refused` とその中のコードで返す。**検査の語彙は入口ごとに閉じる**（第五の語彙を作らない）

## 7. 何を確立し、何を残すか

この設計で確立する:

- 署名の作成（`SignPluginPackage`）と検証（`VerifyPluginPackage` の署名段）
- 検証の決定論性と、改竄・鍵不一致・署名不一致の拒否

この設計で確立しない（`notEstablished[]` に残す）:

- `publisher-key-binding` — 鍵が信頼できる Publisher のものか
- `revocation` — 署名の失効
- `install-or-enable` — 導入・有効化の実行

## 8. 試験で観測すること

- 正しい署名が `verified` になること（決定論的に2回検証して同じ答え）
- バイト列を1ビット改竄すると `refused` になること
- 鍵が違うと `refused` になること
- sidecar の `package` が別のパッケージのダイジェストなら `refused` になること
- `-signature` なしでは `notEstablished[]` に `publisher-signature` が残ること（**署名なし検査が署名ありと偽らない**）

## 9. 署名を検査した後の天井の読み方（2026-12-09、証跡で観測された曖昧さの語彙判断）

証跡（[PLUGIN_SIGNATURE_INSTALL_2026-12-09](../evidence/PLUGIN_SIGNATURE_INSTALL_2026-12-09/README.md)）の観測02で、**署名を検査して `signature.status:"verified"` が返っても、パッケージ観測の `notEstablished[]` が `publisher-signature` を列挙し続ける**ことが実測された。この曖昧さを語彙判断で解消する。

### 判断: 天井は投影ごとに固定する。答えは、その問いを担う層の欄で読む

- **`notEstablished[]` の `publisher-signature` は「このバイト水準の検査は署名を検証しない」という、検査についての記述である。** パッケージが未署名だという主張ではない
- **署名の問いの答えは、同じ封筒の中の `signature.status` で読む。** 欄が現れない＝問いが聞かれていない。`verified`／`refused` ＝答えられた
- **検査しても天井から `publisher-signature` を外さない。** 天井が封筒の中身に依存して変化すると、投影の天井は「投影を知れば読める」性質を失う。**天井が投影ごとに固定であることは、Lockが信頼できるのと同じ理由である**——再読しても同じ答えになる

### 捨てた選択肢（なぜ捨てたか）

- **検査後に天井から外す**: 封筒の中身で天井が変わる。投影の天井は読み手が投影を学べば確定するべきで、封筒の構成に応じて動くと、語彙が第二の意味を持つ
- **天井に `signature-checked` のような第三の語彙を足す**: 第五の語彙を作ることになる。署名の状態は既に `signature.status` が返している。同じ問いに二つの欄は要らない

### 読み手のための規則

1. 署名の問いを聞いたか: `signature` 欄の有無
2. 署名の答え: `signature.status`（`verified`／`refused`）
3. バイト水準の検査の限界: `notEstablished[]`（**この検査が**確立していないことの列挙。署名の答えを上書きしない）

この規則を、CLIの試験で固定する（検査後も天井が変化しないことの観測）。