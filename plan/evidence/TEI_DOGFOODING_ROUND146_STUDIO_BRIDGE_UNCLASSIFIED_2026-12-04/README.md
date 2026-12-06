# 私の8つの PR を赤くしているのは `tei-studio` の未分類の公開メソッドだった（2026-12-04、第146ラウンド）

- 起票: [#7024](https://github.com/hat47x/tei-platform/issues/7024)
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139〜145ラウンドの証拠は PR #6980・#6985・#6993・#6996・#7000・#7005・#7010・#7017 上にあり main には未着）
- 状態: **前ラウンドの「赤が解消した」は誤りだった。別の赤（`tei-studio`）にすり替わっていた。**

## 1. 目的

前ラウンドで「main の `TestExportedStringConstantsHaveATestOrAnEntry` が解消し、7つの PR から失敗が消えた」と記録した。**その後の CI settle で8つすべてが `repository-health` で失敗したため、原因を測り直した。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `bbac95724`（`origin/main`） |
| CI run | `47350911579` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測: 赤の正体は `tei-studio` の3試験

```text
--- FAIL: TestStudioReadmeBridgeMethodCountMatchesTheService (0.00s)
    README.md says 19 StudioBridge methods and main.go declares 20
      ([... SettingsProjection ...])

--- FAIL: TestNormalStudioBridgeUsesHostSelectedLocalInspector (0.01s)
    Studio Bridge exported surface changed

--- FAIL: TestServerBridgeExportedMethodInventoryRequiresReview (0.00s)
    new Wails Server exported method "SettingsProjection" has no exposure classification;
      review before adding it to the shared-host surface
    NOT PUBLIC-QUALIFIED: loopback Wails Server currently registers privileged/non-read
      surfaces: ExecuteCommand=reference command, ... OpenShoDocument=external child
      process / file path, ...
```

**`repository-health` の6ステージは PASS**（gofmt・build・vet・test・validate・claim・ADR）。**落ちたのは `FAIL nested Go modules are declared and verified` の1ステージだけ。**

## 4. 前ラウンドの記録は誤りだった

前ラウンドは「**失敗が1つも無い**」と書いた（`#7005 4 pass / 4 pending / 0 fail` 等）。**その時点では本当に pending だけで失敗が無かった。** しかし**settle 後に8つすべてが失敗した。**

**原因の認識が誤っていた**わけではない。**「pending の間に『失敗が無い』と書いた」のが早すぎた。** **pending は「まだ判らない」であって「失敗しない」ではない。**

## 5. 私の変更とは無関係であることの確認

私の8つの PR の中身:

| PR | 変更 |
| --- | --- |
| #7005 | `internal/threeelement/crud.go` の1行（`var gaps` → `gaps := []CRUDGap{}`） |
| #7017・#7010・#7000・#6996・#6993・#6985・#6980 | docs のみ（計画と証拠） |

**`cmd/tei-studio` を1行も触っていない。** 赤は main の状態に由来する。

## 6. ローカルで再現できない理由

`cmd/tei-studio` は**入れ子の Go module** であり、かつ **GUI のシステムライブラリを要する**:

```text
No package 'webkitgtk-6.0' found
Package 'gtk4' was not found
Package 'libsoup-3.0' was not found
Package 'gio-unix-2.0' was not found
FAIL	tei/cmd/tei-studio [build failed]
```

**したがって CI の値だけが根拠である。** この制約は記録に残す。

## 7. 起票

[#7024](https://github.com/hat47x/tei-platform/issues/7024) に、3試験の実測・`SettingsProjection` が分類を持たないこと・README の数（19 対 20）・提案（分類へ登録／README 更新／`host_selected_test.go:34` を名指しへ強化）を書いた。

**`server_bridge_surface_test.go:85` の `NOT PUBLIC-QUALIFIED`（`ExecuteCommand` 系・`OpenShoDocument`・`ResumeShoDocument`・`PlanCommand`）は `SettingsProjection` とは別の、既存の指摘である**ことも区別して書いた。

## 8. NOT RUN

- 修正と再検証（本ラウンドは起票のみ）。
- ローカルでの `cmd/tei-studio` 試験（**GUI ライブラリ不足で不可**）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 9. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 10. 位置付け

**「pending を『失敗が無い』と読んだ」のが誤りだった回**である。前ラウンドは `0 fail` を見て「緑へ向かった」と書いたが、**pending は未確定であって成功ではない。**

**第131ラウンドで「`ok:true` は成功とは限らない」を学び、第140ラウンドで「形が違う＝欠陥とは限らない」を学び、今回は「pending は成功とは限らない」** —— **同じ形の誤りを3度繰り返している。** 共通する教訓は **「観測した状態が、期待する状態と同じ名前でも中身が違う」**。
