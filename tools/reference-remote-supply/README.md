# reference-remote-supply

供給側の参照実装。`examples/remote-supply/published/supply-answers.openapi.json` に公開された契約だけを実装する、TEI非依存のHTTPサーバです。

## 何を示すか

- **本体非開示での合成**: サーバはTEI Workspaceも意味モデルも読みません。在庫の数と期日は自社の内部モデル（`Inventory`）にあり、公開するのは導出された契約だけです。
- **公開文書が形を決める**: required・未宣言項目・宣言型は、リクエストごとに公開文書から読んで検査します。文書と実装の食い違いは負例として落ちます。
- **受付と確定結果の区別**: `POST /supply/answers` の202は照会の受領（公開文書どおりのecho）であり、回答ではありません。回答は `GET /supply/answers/{key}` の結果照会で観測します。同一 `Idempotency-Key` の再送は行を増やさず `X-Idempotent-Replayed: true` を返します。
- **認証**: すべての経路で `Authorization: Bearer <token>` を要求します。tokenは供給側が保持する値で、公開文書は方式名しか述べません。

## 試験

```sh
go test ./tools/reference-remote-supply
```

| 試験 | 確かめること |
| --- | --- |
| `server_test.go` | 公開文書どおりの受理・拒否、冪等再送、結果照会、401。在庫の期待値は手決めの独立Expected |
| `published_chain_test.go` | **出荷CLIの実argv・実終了コード**で、公開文書と導出の同和、取込み、dry-run、202受領、照会、rerun判定（受信済み拒否／通常send重複拒否／結果不明→照会not-found→再送）、401・未知項目、秘密値の非漏洩 |
| `composition_realization_test.go` | 同一 `composition.Contract` を local実装と遠隔実装で満たす。未pinningの選抜は曖昧として拒否され、pinningは候補＋検証対象を返す。遠隔の失敗は消費側へそのまま伝わり、fallback・自動再試行はしない |
| `chain_scope_test.go` | 同じ下流キーを使う二つの合成を、別々のローカルHTTP受信先で検証する。各受信先で送信時の冪等キーと照会時のパスを観測し、供給者別のキーが両方で使われることを確認する。資格情報は受信先の想定値との一致だけを記録する。 |
| `process_host_test.go` | 既存の `composition.Registry` で供給Providerを明示選択し、案件側の参照アダプターを別プロセスの供給Hostに接続する。公開文書で送信を組み立て、202の受付後に結果を照会し、案件側の型で読む。異なる資格情報では401で止まり、回答を返さない。Providerの選択はHTTPへの実行権限を付与しない。受信側が照会を記録した後に応答を失うケースでは、実CLIで照会前の再送拒否、照会での記録の観測、その後の再送拒否を検証する。受信側の記録で、最終確認の照会までにPOSTが1回だけだったことも照合する。観測は業務確定とみなさない。 |

## 主張しないこと

- 遠隔呼出しが業務capabilityの実装を束ねる機構（U14/U18は未決）。
- 照会応答の業務本文がTEIの結果に乗ること（`external-call` は観測を返す。本文は呼出し側が読む）。
- 第三者サービス・TLS・流量制御・課金の検証。
