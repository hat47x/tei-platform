# 第一Web Targetの画面が読みの結果を二重に載せていたのを測って直した（#3790）

- 記録日: 2026-12-02
- 対象: `tools/reference-first-web-target` の Custom UI（`/custom-submit`）と、その実PostgreSQL読み
- 関連: #3790（開発環境の応答性能）、#1119（第一Web Target）、#1177（traceの段別費用）

## 何を確かめたか

`/custom-submit` は、同じScenario結果を**二度**ページへ載せていた。一度は画面の各欄（受注・顧客・明細・規則の答え）として、もう一度は `<details>` の中の "Diagnostic raw Scenario result" として、`json.MarshalIndent` で整形したJSON全文である。二つ目は人が読むための写しで、転送の正本ではない。大量の明細を読むと、この写しがページの大半を占める。

実PostgreSQLに大量データを入れ、変更前後で同じ読みを実行して測った。

## 実測環境

- Windows 11 / Go 1.27.0 / Intel Core i7-8750H（6コア12スレッド）/ 64 GiB
- PostgreSQL 17.12（使い捨てクラスタ `127.0.0.1:55481`、trust認証）
- 変更前: `33a403de3a9`（`origin/main` の系譜）。変更後: 同じHEADに本変更だけを載せたもの
- データ: `reference/workspace` の宣言から `tei desired-schema -format sql` で作った表に、
  `testdata/destination-order-change/seed-orders.sql`・`seed.sql` の5行へ加えて、
  **受注118,005件・明細276,005行**をSQLで足した。うち受注1001に**20,003行**、受注130000に**20,000行**の明細を持つ
- 起動: 出荷するのと同じ起動関数に `-serve-read-from-db`・`-diagnostic-unaccepted-source` を渡し、
  `TEI_WEB_READ_PG_DSN` で実PostgreSQLを指した。**正式なHost受理を通した読みではない**（診断経路）
- 測り方: `curl` の `time_total` と `size_download`。各条件3回。ページは
  `loginId`・`credential`・`from`・`row=0` をPOSTして得た

`from` を変えて、browseが返す件数だけを1,001／50,001／118,003行と変えた。選ばれる受注130000の明細は20,000行で固定である。

## 実測1: ページの大きさと時間（変更前 → 変更後）

| browse行数 | 変更前 bytes | 変更後 bytes | 変更前 time（3回） | 変更後 time（3回） |
| ---: | ---: | ---: | --- | --- |
| 1,001 | 40,271,599 | 14,138,894 | 8.08 / 3.32 / 4.41 s | 4.14 / 3.76 / 4.16 s |
| 50,001 | 76,200,940 | 14,138,894 | 6.49 / 5.06 / 7.54 s | 2.85 / 3.14 / 6.41 s |
| 118,003 | 126,030,630 | 14,138,894 | 13.07 / 11.63 / 8.45 s | 10.68 / 8.61 / 9.40 s |

- 変更前は、ページの大きさがbrowse件数に比例して増えていた（40 MB → 76 MB → 126 MB）。
- 変更後は **14,138,894 bytes で一定**。この14 MBは明細20,000行ぶんの表で、browse件数には依存しない。
- 選んだ受注が同じなら、**画面に出る明細・規則の答えは変更前後で同じ**である。減ったのは写しの分だけ。

## 実測2: 写しが占めていた割合

20,000行の明細を持つ受注130000の画面（変更前）を分解した。

| 部分 | bytes | 割合 |
| --- | ---: | ---: |
| `Diagnostic raw Scenario result` の `<pre>` | 26,132,949 | 65% |
| それ以外（明細表・規則の答え・各欄） | 14,138,491 | 35% |
| 合計 | 40,276,199 | 100% |

`&#34;`（JSONの引用符の実体参照）が1,318,334個あった。同じ内容をHTMLへ載せるために、JSONを整形し、さらにHTMLエスケープしていた費用である。

## 何を変えたか

`customSubmitDiagnosticJSON` を足し、写しを**256 KiB**で上限づけた（`customSubmitDiagnosticJSONLimit`）。

- 上限以下: 従来どおり、整形したJSONを `<pre>` に載せる。
- 上限超: 写しを載せず、**「何bytesを載せなかったか」と上限、同じbytesがJSON側の入口から読めること**をページに出す（`<details id="diagnostic-result-omitted">`）。黙って一部だけ出すと、完全な結果に見えてしまうため。
- 整形は `json.MarshalIndent` から `json.Marshal` + `json.Indent` へ変えた。結果の型を2回走査せずに済む。

**意味は変えていない。** 明細・規則の答え・coverage・read identityは従来どおり全部出す。上限がかかるのは診断用の写しだけである。

## 実測3: 残る費用

変更後の14 MBは明細20,000行の表そのもので、1行あたり約707 bytes。`/scenario/read`（JSON）は同じ読みで
browse 118,003行・明細20,000行のとき 68,088,650 bytes、約3.0〜5.9秒だった。
つまり**画面の残りの費用は、読んだ行を全部HTMLの表にする仕事**であり、写しの問題ではない。
ここを縮めるなら「どの行まで画面に出すか」という表示の判断が要るので、別の変更として扱う。

## 試験

`TestCustomSubmitDiagnosticJSONIsBoundedAndStatesOmission` を足した。

- 小さい結果は写しに載り、JSONとして読み戻せて、整形されていること
- 上限を超える結果は写しに載らず、**上限と実bytesを述べた文**が返ること
- ページが、載せなかったことを `id="diagnostic-result-omitted"` で示し、空の「完全な写し」を描かないこと

既存の `TestCustomSubmit*`（9件。ランナー共有、credential非保持、行と答えの位置ずれ拒否、業務拒否の表示など）は
変更なしで通る。`tools/reference-first-web-target` の全試験も通る（`go test ./tools/reference-first-web-target`）。

## この記録が言わないこと

- 正式なHost受理・Grantを通した読みの性能ではない。診断経路（`-diagnostic-unaccepted-source`）の値である。
- 本番相当の同時負荷・ネットワーク越しの転送時間・ブラウザの描画時間は測っていない。`curl` が受け取る時間だけである。
- 14 MBのページを実ブラウザがどう描くかは未測定。表の行数を絞る変更はしていない。
- 1回の計測は同一ホストでも数倍振れる（上の表のとおり）。示したのは**同じ条件での変更前後の対**であり、絶対値の上限ではない。