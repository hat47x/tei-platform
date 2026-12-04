# 私が起票した2件（#7003・#7024）がどちらも別の PR で解消され、私は自分の PR を引っ込めた（2026-12-05、第147ラウンド）

- 解消: [#7003](https://github.com/hat47x/tei-platform/issues/7003)（PR #7005 で merge）・[#7024](https://github.com/hat47x/tei-platform/issues/7024)（PR #7029 で merge）
- 前段: [第136ラウンド](../TEI_DOGFOODING_ROUND136_TAUTOLOGICAL_CODE_TEST_2026-12-03/README.md)（第139〜146ラウンドの証拠は PR #6980・#6985・#6993・#6996・#7000・#7010・#7017・#7026 上にあり main には未着）
- 状態: **2件とも解消。私は #7028（#7024 の重複）を close した。**

## 1. 目的

前ラウンドまでに起票した #7003（`crud-gaps` の `gaps: null`）と #7024（`tei-studio` の未分類 `SettingsProjection`）の**現在の状態を main で実測した。**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| main | `ab9ada454` |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. #7003 は解消していた（PR #7005 で merge）

```text
$ tei three-element crud-gaps -model testdata/three-element/tei-self-model/model.json
  raw gaps: "gaps":[
  parsed:   []   type: list
```

**`null` ではなく空配列 `[]`。** 型のコメントが約束した「`Gaps` は決して null でない」が実装で守られている。

**私が出した PR #7005 がそのまま merge された。**

## 4. #7024 は #7029 で解消（私の #7028 は重複として close）

`SettingsProjection` が4つの台帳すべてに載っている:

| 台帳 | `SettingsProjection` |
| --- | --- |
| `server_bridge_surface_test.go`（露出分類） | 1 |
| `host_selected_test.go`（表面数 tripwire） | 1 |
| `README.md`（メソッド数） | 1 |
| `main.go`（実装） | 3 |

**私は同じ修正を PR #7028 で出したが、#7029 が12分早く統合され、かつ範囲が広かった**（4台帳＋`-tags server`/既定の両方の実測付き）。**#7028 を close した。**

## 5. 私の指摘のうち1つは誤りだった

**「README が 19 と書いている」は誤りだった。** README は既に「`StudioBridge`の**20メソッド**」と書いていた。

**原因は、CI のエラーメッセージを現在の状態として信じたことである。**

```text
README.md says 19 StudioBridge methods and main.go declares 20
```

**それは「その run の時点」の状態であり、その後 #6997 が README を直していた。** 私は `grep '19|20 '` で古い行を拾い、その出力を読み違えた。

**教訓: CI のエラーメッセージは「現在」ではなく「その run の時点」を語る。** 現在の状態は、**今のファイルを直接読んで測る。**

## 6. 並行作業の重複について

今回、同じ欠陥に複数のセッションが同時に着手していた:

| 欠陥 | 私の PR | 他の PR | 結果 |
| --- | --- | --- | --- |
| #7003 | #7005 | — | **#7005 が merge** |
| #7024 | #7028 | #7021・#7027・#7029 | **#7029 が merge（12分早い）**、#7028 は close |

**先に統合された方が勝つ。** #7029 は私より範囲が広く、**負けたのは範囲の広さ**だった。**「4つの台帳すべて」を最初から見ていれば、私が勝っていた可能性がある。**

## 7. NOT RUN

- 実DB・実Provider・実Host、HTTP・Desktop。
- `cmd/tei-studio` のローカル試験（**GUI ライブラリ不足で不可**）。
- docs PR の conflict 解消（#6980・#6985・#6993・#6996・#7000・#7010・#7017・#7026 が main の51コミットと conflict。**本ラウンドでは扱わない**）。

## 8. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 9. 位置付け

**「自分の PR が不要になったことを、main の実測で確認して引っ込めた回**である。#7028 の close は正しい判断だった。

**そして、私の指摘の1つ（README が 19）は誤りだった。** CI のエラーメッセージを現在の状態として読んだのが原因である。**エラーメッセージは「その run の時点」を語る。**

**並行作業で負けた理由も明確だった。範囲の広さである。** #7029 は4台帳を一度に見ており、私は2台帳だけを見て「これで足りる」と判断した。
