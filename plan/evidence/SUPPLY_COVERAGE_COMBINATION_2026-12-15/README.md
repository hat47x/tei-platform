# 需要・在庫・入荷・供給回答の組み合わせ実測（2026-12-15）

worktree `tei-wt-shortage15`、branch `feat/supply-coverage-1215`、base `7e435aefb0`（PR #8888 統合後）。

## 選んだ課題

#8888 の遠隔供給縦断の上で、#2619 の研究受入「需要・在庫・入荷の不足計算、公開供給回答と発注の分離」を既存機構だけで検証する。出荷Operatorに算術は無いため、**不足算術は消費側の業務計算の参照実装**として記録し、TEIは入力の既知性（値・NULL・未取得）と発注の確定（effectcommit）を担当する分割を明示した。

## 実測

| 検査 | 結果 |
| --- | --- |
| `Shortage` 独立Expected表（(9,3,2)→4、(9,3,1)→5、(9,3,0)→6、未取得→undecidable、負入力拒否） | PASS |
| `OrderRemainder`（(4,2)→2、(4,4)→0、(4,5)→拒否、未取得→undecidable） | PASS |
| 供給者A/Bが同一公開契約に各自の回答（A: A-100→5/12-18、B: A-100→3/12-22。独立Expected） | PASS |
| composition 未pinning → `ambiguous-providers`、pinning → 選んだ供給者の回答 | PASS |
| 供給者A故障注入 → 消費側はAの失敗を観測、Bへの照会回数0（実HTTP計数） | PASS |
| 期限切れ引用符の消費側拒否・有効引用符の受理 | PASS |
| 識別3組（品目・単位・要求版）の食い違い拒否 | PASS |
| 不足4→引用2→発注残2→effectcommit `committed`／同一ID再送 `replayed`／同ID異内容 `resource-conflict` | PASS |
| buyer Workspaceの `tei validate`（発注数量正の規則と例の表、数量0はnot-satisfied・空はundecided） | ok |

`go test ./tools/reference-remote-supply` 全体もPASS。`ael check` は変更前後で findings=0。

## 追加の検証（実行権限・鮮度・実現方式の一致）

| 検査 | 結果 |
| --- | --- |
| 認可失効は境界前に消費側で拒否（境界begins=0）、境界の`StatusDenied`と業務拒否の`StatusDenied`が同一であることを記録 | PASS |
| 版競合（同一OperationID・異内容）→`resource-conflict`、拒否と読まない | PASS |
| 拒否時に確定記録も版も変わらない | PASS |
| 鮮度: 古い観測（1時間前・上限30分）を拒否、新しい観測（5分前）を受理、未来時刻を拒否、再照会の値で不足4→残2 | PASS |
| local実装と遠隔供給者が同じ照会に同じ可用数を返し、残り不足が一致 | PASS |

**発見（Owner判断候補）**: `effectcommit` は認可拒否と業務拒否（`ErrBusinessDenied`）を同じ `StatusDenied` で返す。結果だけから原因を区別できないため、消費側は自分の現在の認可状態で分類する必要がある。拒否の原因を結果に載せるかは未決判断であり、参照実装はその穴を記録するだけで新しい欄を追加していない。

## 追加の検証（再帰的合成＝2段の連鎖）

| 検査 | 結果 |
| --- | --- |
| 第1段の合計 = 自社在庫3 + 上流引用2 = 5（独立Expected）。下流へ公開する本文は合計だけで、上流の数量・供給者名を含まない | PASS |
| 上流が取得不能・古い・期限切れ・識別違い・観測時刻なしのいずれでも第1段は拒否（自社在庫3で代替しない） | PASS（5サブケース） |
| 実HTTP連鎖: buyer→第1段→第2段で合計5、不足4を覆う。被覆する引用は `ErrQuotationExceedsShortage` で拒否され、消費側が自分で上限を決めて残0にする | PASS |
| 上流失敗時は下流へ拒否として伝わり、上流呼出しは1回のみ（別Providerへの無条件切替なし） | PASS |

## 追加の検証（ID scopeと資格情報の非伝播、2026-12-16）

| 検査 | 結果 |
| --- | --- |
| `ComposeInquiryKey` が供給者ごとに別の上流キーを綴り（`UP-supplier-2/Q-1` と `UP-supplier-3/Q-1`）、同じ入力で安定 | PASS |
| 2社の独立供給者へ同じ下流キーで合成（実HTTP・各社別資格情報）: 上流キーが別、合計は同じ、各社が観測したAuthorizationは**自分の**トークンのみ（下流呼出し元のトークンは届かない） | PASS |
| 公開本文は合計だけで、上流の供給者名もトークンも含まない | PASS |

## 区別を運ぶ欄



- **供給回答と発注**: 回答は `lookup-observed` の観測。発注は別capability `purchase.purchase_request.request` で、effectcommit の Receipt（OperationID・RequestHash）を運ぶ。回答だけでは発注入力が揃わない（消費者の判断が要る）。
- **計算と外部作用**: 不足算術は参照関数。effectcommit だけが「確定」を運ぶ。
- **受付と確定**: 202（照会受領）と `StatusCommitted`（発注確定）を別の語彙で保持。同一ID再送は `StatusReplayed`。
- **遠隔とローカル代替**: A故障 → B自動切替なし（B照会回数0を実HTTP計数）。Bへの問い合わせは消費者の明示選択として別テストで実施。
- **見積期限・識別3組**: 供給者語彙（`quote_valid_until`・`quote_revision`・`supplier_name`）と消費側の明示対応（`matchQuotationIdentity`）。TEI機構は未決（U15/U18の範囲と記録）。
- **部分取得**: `ErrShortageUndecidable` — 未取得入力で不足を0と計算しない。

## 非主張

- 第三者サービス・TLS・実DB判定（不足算術の実DB評価は出荷Operatorに算術が無く未表現）。
- 見積有効性・識別対応のTEI宣言機構（参照実装の振る舞いの記録）。
- 分散原子性・相手の受領確認。発注確定は消費側自店の効果確定。
- 索引・状態文書の更新は統合担当（lead）が実施。