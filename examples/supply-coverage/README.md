# 需要・在庫・入荷・供給回答を組み合わせる例

PR #8808（HTTP送出・照会・再実行）と #8888（業務Operationからの公開契約導出・遠隔供給・実現方式選択）を土台に、需要・在庫・入荷・供給回答を組み合わせます。状態は分けて扱います。

- **供給回答と発注**：供給者の回答は見積の観測であり、発注とは別の買い手Operationです。回答だけから発注を導出しません。
- **計算と外部作用**：不足（需要−在庫−入荷）と追加要求量は消費側参照実装の計算です。未取得は`ErrShortageUndecidable`とし、0として扱いません。
- **受付・観測・確定**：POSTの202は受領、GETは回答の観測です。いずれも業務確定ではありません。買い手DBへのPurchaseRequest保存は、別の買い手CLI操作です。
- **API契約と買い手の判断**：公開契約はPOSTの要求・echo形を記述し、GET結果の応答schemaは記述しません。サンプルHostのGET本文にある可用数・供給者・見積revision・期限は公開契約外の供給者固有語彙です。購入者の参照試験は明示的なproject mappingでこれを読みます。単位と要求版は独立して対応づけ、`quote_revision`を要求版とみなしません。
- **DB所有境界**：`buyer/` Workspaceが買い手のPurchaseRequestとDB mappingを宣言します。別プロセスの供給Hostは買い手DBを書きません。202/lookup後は買い手テーブル0件、買い手CLIのcreate後は独立読取でExpected行1件を確かめます。
- **Provider選択と補償**：曖昧なpinningは拒否し、障害時に別Providerへ無条件切替しません。契約にキャンセルoperationがないため、補償を推測しません。

## 確かめられること

1. `Shortage`と`OrderRemainder`を独立Expectedで照合します。需要9・在庫3・入荷2の不足4に、明示した見積2を当てた追加要求量は2です。
2. Provider候補が未pinningなら`ambiguous-providers`で拒否し、供給者Aの失敗後にBへ自動切替しません。
3. 品目・単位・要求版の不一致、見積期限切れ、鮮度上限超過を消費側mappingが拒否します。
4. `tools/reference-remote-supply`の別プロセス試験が、導出公開文書と出荷`external-call` CLIでHTTPを送受信し、202・lookup・journal・再送判断の差を検査します。
5. **実PostgreSQL opt-in試験**`TestSupplyInquiryAndBuyerPurchaseStaySeparateAgainstRealPostgres`は、生成OpenAPI→`external-call`→別OSプロセスの供給Host→買い手が明示した回答mapping→出荷`view -execute -postgres-store`→独立SQL読取の順を通します。買い手は書き込みの前に、自分のWorkspaceが宣言する正数量規則を**宣言から読んで**評価します（規則名・種類・対象属性を試験側で写さない）。不足0は発注行為なしとして拒否され、CLIを呼ばず買い手行も増えません。GET応答schemaが契約に無いことを保ち、POST/lookup後に買い手行が増えないこと、買い手操作後に固定Expectedの1行だけが読めることを検査します。あわせて次の拒否を実DBで固定します: 同一business keyの再作成は置換されず拒否され行数1のまま、allow-list外の呼出しは`COMMAND_UNAUTHORIZED`で書込みなし、未送信キーの照会は`lookup-not-found`で送信でも書込みでもない、他品目・他単位・他要求版・期限切れの見積りは明示的な対応の拒否として発注に使われない。専用CI workflowは実DBテストを名指しし、SKIPをPASSに数えません。
6. `buyer/` WorkspaceのPurchaseRequest・正数量規則・Postgres persistenceを`tei validate`で受理し、導出operationの6入力とcreate effectを照合します。positive validationは生成contract/operation projectionの規則として見え、その規則名が入力`quantity`の`x-tei-checks`に載ることも照合します。ただし現行の`view -execute -postgres-store`はこの規則を実行前に評価しないため、意味Validationを書き込み経路が実行したとは主張しません。実DB Expectedには独立した`CHECK (quantity > 0)`を置き、このCHECKが守るのは物理DB制約であってTEIが意味Validationを実行した証拠ではないことを区別します。規則の評価は上記5の買い手side stepが行います。

## 実PostgreSQL試験を手元で実行する場合

空の使い捨てDB `tei_supply_buyer_e2e`だけを使用してください。DSNと明示的なDB名確認の両方が必要です。

```sh
TEI_SUPPLY_BUYER_PG_DSN='postgres://<user>:<password>@localhost:5432/tei_supply_buyer_e2e?sslmode=disable' \
TEI_SUPPLY_BUYER_PG_CONFIRM_ISOLATED=tei_supply_buyer_e2e \
TEI_COMMAND_STORE_PG_DSN='postgres://<user>:<password>@localhost:5432/tei_supply_buyer_e2e?sslmode=disable' \
go test ./tools/reference-remote-supply -run '^TestSupplyInquiryAndBuyerPurchaseStaySeparateAgainstRealPostgres$' -count=1 -v
```

試験は専用fixture表`public.supply_coverage_purchase_requests`だけを作成・削除します。DB自体は削除しません。本番DBや共有DBは使用しないでください。

軽量確認:

```sh
go test ./tools/reference-remote-supply
go run ./cmd/tei validate -workspace examples/supply-coverage/buyer
```

## 確かめられないこと

- 第三者サービス、TLS、本番資格情報、Ownerによる受理や実運用認可。
- 公開契約にないGET結果schema、単位・要求版・見積期限の業務上の正しさ。テストのproject mappingはfixtureで明示した判断であり、API契約ではありません。
- 企業間原子性、発注後の供給者応答、出荷・納品、契約に記載されていない補償。
- `external-call` CLIによるGET本文の業務値への取り込み。これはbody digestとtransport観測を出力するため、この試験の別の明示的なproject mapping/HTTP clientで応答本文を読む経路とは異なります。
