# 性能計測の罠：このホストで測るときに踏んだ3つ（2026-12-04）

TEIの性能を測る手順そのものの記録。値を読む前に、測り方の限界を先に書く。
`plan/evidence/FIRST_WEB_PAGE_DIAGNOSTIC_JSON_BOUND_2026-12-02.md` と
`plan/evidence/RELATION_STORAGE_INDEX_ACCESS_PATH_2026-12-02.md` の数値を読む前提でもある。

## 1. PowerShellの `*>` は時間と大きさを歪める

`Measure-Command { .\tei.exe view ... -format html *> out }` で測ると、同じ読みが
**31秒・13.9 MB** になった。`cmd /c "... > out"` で測り直すと **2.6秒・6.7 MB** である。
PowerShellのリダイレクトは子プロセスの出力をいったんPowerShell側で受けて書き直すため、
大きな出力で費用が上乗せされる。**製品の費用を測るつもりが、シェルの費用を測っていた。**

同じ理由で、`*>` で受けたJSONは目視用の整形と実体参照(`&#34;`)の分だけ大きくなる。
`Get-Item out.json` のサイズを「CLIの出力バイト数」として読んではならない。

**以後の測り方**：時間は `cmd /c` のネイティブリダイレクトか `curl -w '%{time_total}'`、
バイト数は書かれたファイルの実サイズで取る。シェルを変えたら同じ条件で測り直す。

## 2. PowerShellの `>` はUTF-16LEで書く

`.\tei.exe world -workspace reference/workspace > reference/world.json` は、
**UTF-16LEのworld.json**を書く（先頭バイトが`255,254`）。TEIのJSON読み手はUTF-8を前提に
するので、`invalid character '\xff' looking for beginning of value` で落ちる。
`world.json`のように**リポジトリへ入る生成物**は、必ず`cmd /c`のリダイレクトか
`[IO.File]::WriteAllText(..., UTF8Encoding($false))`で書く。

## 3. 1台のホストの1回の測定は、数倍振れる

同じ条件の5回が `418 / 773 / 1183 / 1225 ms` のように振れた（2行の読み）。
バックグラウンドのGoビルドやウイルス対策が重なるためである。したがって:

- **対で測る。** 変更前と変更後を同じ時間帯・同じデータ・同じ手順で交互に測る。
- **中央値を採る。** 単発の最速値・最遅値を結論にしない。
- **効果が小さいときは、製品経路の下の層で確かめる。** 例：GUIのページ全体は14 MBの表が
  支配的で索引の差が見えないが、同じ読みのSQLは `125 ms → 1.6 ms` と78倍で、そこでは
  明確に出る。差が見えない層で「効果が無い」と結論しない。
- **同時に走らせない。** `go test ./...` を並列度既定で流しながら測ると、
  `build CLI: exit status 1` のような**測定と無関係な失敗**が出る。実際にこれを踏んだ。

## 4. 試験の失敗を、変更の失敗と読み違えない

上の並列実行で`cmd/tei`の12件が落ちたが、個別に流すと全部通った。逆に、
`TestDriveSelfBuildInKeepsTheChildAsTheRecordedBuilder`は変更前のmainでも
Windowsで落ちる（`/bin/sh`が無い）。**落ちた試験が、自分の変更の前から落ちていたか**を
`git stash`で確かめてから、変更のせいだと判断する。

## この記録が言わないこと

- これらの罠を避ければ値が正しい、とは言わない。測ったのは1ホスト・1データセットであり、
  本番の同時負荷・ネットワーク越しの転送・実ブラウザの描画は別に測る必要がある。
- 罠の一覧は、このセッションで実際に踏んだものだけである。