## 何を記録するか

対話チャネル設計 §11.3（実音声・実NLUの接合）の未決を、**導出だけの往復の実測**で純化した。

ASR/TTS/NLUを前提にせず、参照実装（`tools/reference-dialogue-ui`、`-channel voice`）で音声チャネルの1操作を導出のみで一巡できることを実CLIで確かめた:

```console
$ reference-dialogue-ui ... -channel voice -say "school.student を登録" \
    -answer "student_id=S9,class_id=C1,full_name=Ada,score=80,status=active" -report created
  cli: tei view -input class_id=C1 -input full_name=Ada -input score=80 -input status=active -input student_id=S9
  報告: created (Student)
```

句の照合・スロットの質問・値の束縛・実行入力・報告の言葉が**すべて導出から来て、入口側の業務語彙は0行**（PR #7380で実測済みの§10の測定）。

## 結果

未決は「ASR/TTS/NLUをどれにするか」に**純化**した。音声UIの構造（何を尋ね、どう受け、何と言うか）は導出で既に決まり、残る選択は音声の変換器だけである。決めるまでの間、この往復を音声入口の材料として使える。

## 検証

- 参照Workspace（roster）の実CLIで往復を実測（上の記録）。
- 文書のみの変更。設計文書 §11.3 に実測と読み方を追記。

## 未実施

実ASR・実TTS・実NLUでの観測は未実施（本PRの成果ではない）。実行そのもの（`tei view`の実呼出し）も往復の外である。
