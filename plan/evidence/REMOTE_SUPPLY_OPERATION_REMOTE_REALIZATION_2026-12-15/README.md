# 遠隔供給回答の縦断実測（業務Operation → 公開契約 → 取込み → 実送出 → 照会 → 再実行 → 合成）

2026-12-15。worktree `tei-wt-remote15`、branch `feat/external-operation-remote-1215`、base `a16e14fea2`。

## 選んだ課題と根拠

[plan/NOW.md](../../NOW.md) の「外部API・連携の現在地」は、PR #8808 で `tei external-call`（取り込み→実送出→照会→再実行）まで動く（ローカル実HTTP・実CLI）としたが、**TEIの業務Operationと外部呼出し経路の接続**は例が無かった。#2619 の遠隔合成（2026-12-13 コメント）の研究用受入1「同じ契約にlocal fixtureと実HTTP providerを接続し、利用側の業務記述が不変」を、既存機構だけで実装・検証した。新Core概念・Capability→外部呼出しの結合宣言は作らない（U14/U18の未決判断を推測で埋めない）。

## 実現した経路

1. **業務Operation → 公開契約**: `examples/remote-supply` の capability `supply.answer.request`（effect create）＋command pattern＋`bind http-api`（route/method/body/secret名）＋environment `resource secret`＋database永続化。派生create操作が origin=overridden（overriddenBy=pattern）になり、`tei operation-api` が `paths {POST /supply/answers}`・型付きschema（`x-tei-type` 付き）・`x-tei-transport.security = supply-api-credential`（方式名だけ。値は `inject environment`）を導出する。
2. **公開→取込み**: `tei external-contract` が公開文書を1操作として取込む。`tei external-utilization` が起点URL・資格情報を blocking、timeout・再試行・冪等を unspecified として返す。
3. **実送出→照会→再実行**: `tei external-call` が呼出し元Binding（環境変数名だけのcredential）で実HTTP送出。202 は accepted-pending（externalEffect=unknown）、`-lookup` は観測、`-rerun` はjournal判定（受信済み拒否／通常send重複拒否／結果不明→照会not-found→同一キー再送許可）。秘密値はstdout・`-out`・URL・エラーへ出ない。
4. **本体非開示の供給側**: `tools/reference-remote-supply` はTEIを読まず、自社の内部在庫モデルで公開文書だけを実装する。required・未宣言項目・宣言型をリクエストごとに公開文書から検査する。
5. **実現方式の選択**: 同一 `composition.Contract` を local実装（在庫表を直接計算）と remote実装（上記の遠隔経路）で満たす。未pinningの `InspectWiring` は `ambiguous-providers` で拒否し、pinningは候補＋検証対象を返す——選択は消費者の判断。遠隔の失敗は消費側へ伝わり、fallback・自動再試行はしない。

## 検証

`go test ./tools/reference-remote-supply`（1本で縦断。出荷CLIを実バイナリで `go build` して実argv・実終了コードを使用）:

| 試験 | 結果 |
| --- | --- |
| `TestPublishedDocumentMatchesTheDerivation` | PASS — 公開文書と導出のbyte一致（手編集の公開文書は負例で落ちる） |
| `TestTheDisclosureNamesWhatItDoesNotSupply` | PASS — 取込み1操作・POST /supply/answers。**取込みが運ぶsecurityは空**（下記の既知の隙間）。utilization が base-url/credential を blocking として返す |
| `TestExternalCallVertical`（7サブテスト） | PASS — dry-run無接触／202受領（receipt有り・秘密非漏洩）／照会観測／受信済みrerun拒否／通常send重複拒否／401は回答であって過程の失敗ではない／ undisclosed 項目は供給側が拒否 |
| `TestRerunAfterUnknownFollowsTheJournal` | PASS — server-error（lookup_first）→照会not-found→同一キー再送（replay=same-key-previously-attempted）→202 |
| `TestTheSameContractIsServedLocallyAndRemotely` | PASS — 独立Expected（A-100→5・2026-12-18、B-200→2・2026-12-19）を両実現で照合。bindingのProviderIDが実現を運ぶ |
| `TestRemoteFailureIsVisibleToTheConsumer` | PASS — 遠隔の失敗が消費側へ伝わり、fallbackしない |

補助: `go test ./internal/externalcall/ ./internal/composition/ -count=1` PASS、`go run ./cmd/tei ael check -root . -format text` 変更前後とも findings=0、`go test ./tools/repository-plan-check -count=1` PASS。

## 既存機構の再利用と重複を増やさない判断

- 公開文書は **`operation-api` の導出そのもの**。手書きの第二文書正本を作らない（同和試験が守る）。
- 遠隔呼出しの送出・照会・再実行は `internal/externalcall`、実現方式の選択は `internal/composition`、秘密は既存の `resource secret`＋`inject environment`、操作の受理は既存の派生操作経路。新しい結合宣言・実行基盤・Registryは作らない。
- capabilityの実装を遠隔呼出しへ束ねる宣言は **意図的に作らない**（U14/U18の未決判断。推測で埋めることは保証境界 §7 の規律に反する）。

## 発見した隙間（仕様へ還元する候補）

1. **security方式名が取込み投影を渡らない**: 導出文書は方式名を `x-tei-transport.security` 拡張に置き、OpenAPI標準の `security`/`securitySchemes` は書かない。`external-contract` が運ぶ操作のsecurityは空。**公開文書と取込みの間で認証方式の宣言が落ちる**——試験 `TestTheDisclosureNamesWhatItDoesNotSupply` がこの事実を固定した。次の判断候補: (a) 導出文書が標準位置へも書く、(b) 取込み投影が拡張を読む、(c) 現状維持（utilizationのblockingで代用）。U13/U18の判断と合わせてOwnerへ還元する。
2. **照会応答の本文は結果に乗らない**: `external-call -lookup` は状態・digest・適合を返し、業務回答の値は呼出し側が読む。遠隔実装のアダプタがこの形（観測はTEI、本文は呼出し側）を示す。外部応答の値をTEIの意味へ受領する経路（U15）の未決判断の範囲。

## 非主張

- 第三者サービス・TLS・流量制御・課金・性能の実測（相手はローカル実HTTPサーバ）。
- 外部効果の成立・相手の受領確認。2xx・照会応答は証拠にしない。
- 業務上の意味（単位・期間・相手先・見積期限）の可搬性。公開文書は述べず、utilization が欠落として名指すまで。
- Clientの実生成・OpenAPI文書全体の適合検査。
