# 再送の同一性の根拠を、取り込んだ契約から読む（2026-12-16）

worktree `tei-wt-keybasis15`、branch `feat/contract-key-basis-1216`、base `1bfde94c15`。

## 選んだ課題

`tei external-call` の同一キー再送は「先行試行の照会が `lookup-not-found` を記録したときだけ許す」と決めている（`CheckRerun`）。この判断は**受信者が呼出し元の冪等ヘッダーを読む**ことに依存するが、これまでその根拠をどこからも読んでいなかった。取り込んだ公開契約がヘッダーを宣言している場合と、呼出し元のBindingだけが名指している場合は、同じ3語（`lookup-observed`/`lookup-not-found`/`lookup-error`）でも証拠の強さが違う。

## 実装（新しい意味を作らない）

- `internal/externalcall/keydeclaration.go`: `KeyDeclarationFor(contract, selector, header)` が契約の宣言済みヘッダー（既存の `ExternalOperation.HeaderParameters`）とBindingのヘッダー名を突き合わせ、閉じた4語で答える:
  - `declared-by-contract`（契約がそのヘッダーを宣言している。契約が名指す別の冪等ヘッダーは `contract-names-another-key`）
  - `caller-asserted`（契約は冪等ヘッダーを宣言していない。同一性は呼出し元の主張）
  - `no-caller-key`（Bindingがキーヘッダーを名指していない）
  - 操作を解決できない・文書が読めない場合はエラー（「読めなかった」を「沈黙」と読まない）
- `cmd/tei` の `external-call` 応答 `retry.keyBasis`・`retry.keyBasisDetail` に根拠と証拠を載せる（dry-run でも答える）。
- `-rerun` は**矛盾だけを拒否**: 契約が別の冪等ヘッダーを名指しているのにBindingが別名を使う場合、その同一性は受信者が読むと文書化されていないので、送信前に `RERUN_KEY_NOT_DECLARED_BY_CONTRACT` で拒否する（受信0回）。契約が沈黙しているだけの場合は拒否せず、`caller-asserted` として報告する（文書がAPIより狭いことはあり得るので、沈黙を禁止にしない。判断は呼出し元に残す）。

## 検証（実CLI・実HTTP・独立Expected）

| 検査 | 結果 |
| --- | --- |
| `KeyDeclarationFor` の6ケース（宣言あり・大小文字無視・別ヘッダーのみ・ヘッダー無し・別名の冪等ヘッダー・キー無し） | PASS（`internal/externalcall`） |
| 未宣言セレクタはエラー（「読めない」≠「沈黙」） | PASS |
| 実CLI: 保存fixture（`X-Correlation-Id`のみ宣言）の送信結果が `keyBasis=caller-asserted`、detail に宣言済みヘッダー名 | PASS |
| 実CLI: 契約が `X-Idempotency-Key` を宣言しBindingが `Idempotency-Key` を使う再送 → `RERUN_KEY_NOT_DECLARED_BY_CONTRACT`、受信0回 | PASS |
| 出荷example `examples/remote-supply` の公開文書が冪等ヘッダーを宣言していない事実（＝同一キー再送の根拠は呼出し元の主張）と、結果照会の経路が契約の操作として宣言されていない事実 | PASS（`tools/reference-remote-supply`） |
| `go test ./internal/externalcall ./cmd/tei`（関連範囲）、`ael check` clean、`repository-plan-check` PASS | PASS |

## 区別の保持

- **API受理・実行・観測・業務確定**: 契約が保証するのは「受信者がその経路・ヘッダーを読むと文書化されている」ことまで。応答の受理も、外部効果の成立も、業務確定も引き続き別（`externalEffect=unknown` のまま）。
- **照会優先**: 再送の可否は従来どおり「記録済みの `lookup-not-found`」を必要とする。本変更はその根拠の出所を加えるだけで、照会を飛ばす経路を作らない。
- **補償・再送の条件**: 契約が別名の冪等ヘッダーを名指す矛盾は送信前拒否。契約が沈黙する場合は拒否せず根拠を明示する（どちらも呼出し元の判断を奪わない）。

## 出荷exampleでの実CLI確認（2026-12-16 追加）

`tools/reference-remote-supply/key_basis_cli_test.go` が、`examples/remote-supply` の公開文書に対して出荷CLIを実argvで動かす。

| 検査 | 結果 |
| --- | --- |
| dry-run（受信0回） | `retry.keyBasis=caller-asserted`、detail に「header parameters を宣言していない」と `Idempotency-Key` を明示 |
| 文書変種（create操作に `X-Idempotency-Key` を宣言）での `-rerun` | `RERUN_KEY_NOT_DECLARED_BY_CONTRACT`、封筒は失敗、送信なし |

`examples/remote-supply/README.md` に4語の意味とCLI例を追記した（README駆動BDD）。

## 未実施・非主張

- 契約が宣言しない冪等ヘッダーを使う再送の**禁止**（沈黙を禁止と読むか）は未決判断として残す。
- 補償（compensation）そのものの実行条件を契約から導くことは未実施。
- 第三者サービス・TLS・実DBは範囲外（相手はローカル `httptest`）。
