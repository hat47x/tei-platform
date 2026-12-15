# 遠隔に公開した供給回答をTEIの業務Operationから呼ぶ例

この例は、**TEIの業務Operationひとつ**を、供給側が本体を開示しないまま遠隔サービスとして提供し、利用側が同じ経路で呼べることを、出荷CLIと実HTTPで確かめます。

PR #8808 で統合した外部連携経路（`external-contract` 取込み → `external-call` 実送出 → `-lookup` 照会 → `-rerun` 再実行）を、TEIの業務Operationと `composition` の実現方式の選択へ接続します。新しいCore概念・Capability→外部呼出しの結合機構は足しません（U13〜U18の未決判断を推測で埋めない）。

## 確かめられること

1. `tei validate -workspace examples/remote-supply` が `ok`。capability `supply.answer.request` と command pattern、`bind http-api`、environmentの `resource secret`、database永続化が受理される。
2. 派生されたcreate操作 `remote_supply.create.supply.inquiry` は `origin=overridden`（overriddenBy=pattern）。`tei operations` で読める。
3. `tei operation-api -operation remote_supply.create.supply.inquiry` が**公開文書**を導出する:
   - `paths`: `POST /supply/answers`（経路は結合宣言からだけ）
   - request/response schema: 宣言された型（`x-tei-type: std.code|std.integer|std.identifier` 付き。十進数・金額は文字列の規約に従う欄はこの例に無い）
   - `x-tei-transport.security`: `supply-api-credential`——**方式名だけ**。秘密値はenvironmentが `inject environment "TEI_SUPPLY_CREDENTIAL"` で配信する
   - `authorityLimits`: 文書は実行権限・配備・Owner受理ではない
4. `published/supply-answers.openapi.json` は導出結果そのもの。`tools/reference-remote-supply` の同和試験が、公開文書と導出の食い違いを負例で捕まえる。
5. `tei external-contract -document published/…json` が1操作を取込む。`tei external-utilization` が、起点URLと資格情報を**blocking**、timeout・再試行・冪等を**unspecified**として返す——文書が業務上の意味（単位、期間、相手先、有効期限）を述べていないことを名指す。
6. `tei external-call` が、呼出し元のBinding（起点URL・credentialの**環境変数名**・timeout・冪等ヘッダー・照会経路）で実HTTP送出する:
   - `-dry-run` はサーバへ接触しない
   - 202 は `accepted-pending`。**外部効果は常に `unknown`**——2xxは外部効果の証拠ではない
   - `-lookup` は受信側の応答を**観測**として返す。業務完了の判定ではない
   - 終了コード0でも、`result.outcome` が `lookup-error` なら照会は成功していません。[ローカル試験](https://github.com/hat47x/tei-platform/issues/1174#issuecomment-7732508213)で照会が拒否されたときの応答の抜粋です。
     ```json
     {"result":{"outcome":"lookup-error","lookup":{"status":403},"externalEffect":"unknown"}}
     ```
     未適用とみなして再送せず、照会が許可されてから同じキーで照会し直します。
   - `-rerun` はjournalの記録で判定する: 受信済みは照会を要求、拒否済みは再送を拒否、結果不明（server-error・transport-error）は**記録済みの照会 not-found** があるときだけ同じキーで許される
   - 秘密値はstdout・`-out`・URL・エラーへ出ない
7. `tools/reference-remote-supply` は、**公開文書だけ**を読む供給側の実装（自社の在庫モデルは非開示）。同一契約を `composition` のRegistryで local実装と遠隔実装として宣言すると、消費側の要求（Contract）は不変のまま、実現方式の選択だけが変わることを試験で固定する。未pinningの選抜は**曖昧**として拒否され、pinningは候補＋検証対象を返す——選択は消費者（Owner）の判断である。

## 実行

```sh
go test ./tools/reference-remote-supply
```

この1本が縦断を実行します。出荷CLIを実バイナリとして `go build` し、ローカルの実HTTPサーバに対して実argv・実終了コードで検査します。手でも確かめるなら:

```sh
go run ./cmd/tei validate -workspace examples/remote-supply
go run ./cmd/tei operations -workspace examples/remote-supply -application remote_supply
go run ./cmd/tei operation-api -workspace examples/remote-supply -application remote_supply -operation remote_supply.create.supply.inquiry
go run ./cmd/tei external-contract -document examples/remote-supply/published/supply-answers.openapi.json
go run ./cmd/tei external-utilization -document examples/remote-supply/published/supply-answers.openapi.json
```

`external-call` の実送信は試験の中でだけ行います（相手はローカルに立てた参照サーバ）。第三者サービスへの実接続はこの例の範囲ではありません。

## 構成

| ファイル | 内容 |
| --- | --- |
| `semantic/supply/supply.tei` | `Inquiry`・`Answer` の2 Data と capability |
| `applications/remote-supply/application.tei` | アプリケーションとdatabase束縛 |
| `applications/remote-supply/patterns/answer-request.tei` | command pattern と `bind http-api`（経路・動詞・body・secret名） |
| `databases/supply-core/…` | database宣言と Inquiry の永続化（派生create操作のために必要） |
| `environments/dev/environment.tei` | database-instance・bind・`resource secret` |
| `published/supply-answers.openapi.json` | 出荷CLIが導出した公開文書（手で編集しない。同和試験が守る） |

## この例が示さないこと

- **外部効果の成立**: 2xx・照会応答は外部で何が起きたかの証拠ではありません。確定結果の意味受理はOwnerの判断です。
- **業務上の意味の可搬性**: 公開文書は構造と型を述べますが、単位・期間・相手先・見積期限は述べません。それらを結ぶのはU15〜U18の未決判断であり、`external-utilization` が欠落として名指すまでです。
- **security方式名の運搬**: 導出文書は方式名を `x-tei-transport.security` 拡張に置きます。OpenAPI標準の `security`/`securitySchemes` 欄は書かず、`external-contract` の取込み投影が運ぶsecurityは空です——**公開文書と取込みの間のこの隙間は現在の状態**であり、試験がその事実を固定しています。
- **Capability→外部呼出しの結合機構**: 業務capabilityの実装を遠隔呼出しへ束ねる宣言（U14/U18の草案段階）はありません。遠隔呼出しは呼出し元のBindingとCLIで行われます。
- **照会応答の本文**: `external-call` の照会結果は状態・digest・適合を返し、本文は運びません。業務回答の値を読むのは呼出し側です（試験の remote adapter がその形を示します）。
- **第三者サービス・TLS・流量制御・課金**: 試験はローカル実HTTPのみです。
