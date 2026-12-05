# `commands` の広告と `-h` の実体が両方向で一致することを224個のフラグで確かめた（2026-12-05、第156ラウンド）

- 前段: [第155ラウンド](../TEI_DOGFOODING_ROUND155_DUPLICATE_SECTION_FIX_2026-12-05/README.md)
- 状態: **44の enveloped コマンドについて、`commands` の広告と各コマンドの `-h` を両方向で照合した。不一致ゼロ。**

## 1. 目的

`tei commands` は各コマンドの `requiredFlags` / `optionalFlags` を広告する。**その広告が実体（各コマンドの `-h`）と一致しているかを、両方向で確かめた。**

**片方向だけでは足りない。**
- 広告にあって実体に無い → **呼び手が存在しないフラグを打つ**
- 実体にあって広告に無い → **呼び手が存在するフラグを知らない**

## 2. 固定した入力

| 要素 | 値 |
| --- | --- |
| Source | `d4ce8dc99`（`origin/main`） |
| CLI実行物 | `sha256:38429fef70cdd7911d3becd26d96e9ebeaf0bbfef8047603c96ee2b4e3543fe4` |
| 対象 | `jsonContract: enveloped` の **44コマンド** |
| 環境 | WSL2 Ubuntu 22.04.5、Go `1.26.11 linux/amd64` |

## 3. 実測（方向1）: 広告されたフラグが実体に存在するか

`commands` の `requiredFlags` と `optionalFlags` を集め、**各コマンドの `-h` に `-flag` として現れるか**を照合した。

```text
checked=224  missing=0
```

**224個すべてが `-h` に存在する。**

## 4. 実測（方向2）: 実体にあるフラグが広告されているか

逆方向として、**各コマンドの `-h` の使用法ブロックに現れる `-flag` を集め、`commands` が広告していなければ報告**する形にした。

```text
unannounced: 0
```

**広告されていないフラグは1つも無い。**

## 5. 副産物: 広告の形が揃っている

`commands` の `requiredFlags` / `optionalFlags` は**フラグ名だけ**（`-` 無しの裸の名前）で、`required` / `optional` は**説明文つき**である。実測した例:

```text
version            required=[]  optional=[json]
model catalog      required=[workspace]  optional=[namespace]
model locate       required=[workspace,subject-kind,subject-id]  optional=[limit,expected-fingerprint]
model search       required=[workspace]  optional=[term,kind,limit,offset]
```

**「機械可読な裸の名前」と「人向けの説明」が別の欄に分かれている。** 呼び手は前者で分岐でき、人は後者を読める。

## 6. NOT RUN

- `plain`（`decide`・`decisions`）と `raw`（`world`）の3コマンドのフラグ照合（**`enveloped` のみ測定**）。
- サブコマンドを持つコマンド（`model`・`three-element`）の**サブコマンド単位の照合**（親コマンドの `-h` のみ）。
- 実際に各フラグを渡したときの挙動（**存在の照合のみ**）。
- 実DB・実Provider・実Host、HTTP・Desktop。

## 7. 委任

- **Step 3.7 Flash**・**Step 5 Preview**（Step Code）: API キーファイル `D:\GIT\hat47x\STEP_API_KEY.txt` が消失しており `No models available` で未実行。
- **Codex CLI**: usage limit で未取得。委任結果は事実として使っていない。

## 8. 位置付け

**「広告と実体の一致を、両方向で確かめた回**である。**片方向だけなら「呼び手が存在しないフラグを打つ」は見つかるが、「呼び手が存在するフラグを知らない」は見つからない。** 224個・0不一致という結果は、**この面では広告が実体から独立していない**（＝片方だけ直す事故が起きていない）ことを示す。

**私はこれまで `commands` を「読む対象」として扱ってきたが、今回は「実体と照合する対象」として扱った。** **広告は自己申告であり、自己申告は検証されなければ信用できない** —— 第149ラウンド（`view -format` の案内が実体と食い違った）と同じ問いを、より広い面に当てた形である。
