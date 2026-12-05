# 自然言語入口の参照実装（reference-dialogue-ui）

操作契約から導出した材料だけで、**自然言語の入口が実際に組める**ことを確かめる参照実装です。製品UIではなく、第二の意味の正本でもありません。

## なぜ置くか

`tei operation-dialogue`（チャネル）・`tei operation-dialogue-index`（起動時索引）・`tei operation-dialogue-session`（会話状態）は、それぞれ単体では「材料が出る」ことしか確かめていません。**材料だけで入口を組めるのか**は、組んでみないと分かりません。

この実装は、**Data・スロット・促し文・確定結果を一切持っていません**。すべてを導出から読みます。持っているのは次の三つだけです。

1. 索引の `phrase` と入力文を**完全一致**で照合する
2. 一致した操作の会話を始め、与えられた答えを `Answer` に渡す
3. 全スロットが揃ったら、既存コマンド経路が取る入力を表示する

## 動かす

```bash
go build -o /tmp/tei-nlui ./tools/reference-dialogue-ui

# 何が言えるかを読む
/tmp/tei-nlui -workspace reference/model-driven-pattern/workspace -application roster

# 言って、答える
/tmp/tei-nlui -workspace reference/model-driven-pattern/workspace -application roster \
    -say "キー class_id で school.class を表示する" -answer "class_id=C1"
```

出力:

```text
→ roster.read.school.class
  答えた:
    - class_id = C1
  次のターン: 入力した条件で読み取ります。よろしいですか
  実行に渡す入力:
    - class_id = C1
  cli: tei view -input class_id=C1
```

音声チャネルも同じ実装で動きます（`-channel voice`）。句が短くなるだけで、照合も会話も同じ導出から来ます。

## 何を確かめられるか

| 試験 | 固定する内容 |
| --- | --- |
| `TestReferenceDialogueUIMatchesTheDerivedPhrases` | 導出が公開した**すべての**句が、その句を公開した操作へ一致すること（実Workspace） |
| `TestReferenceDialogueUIRefusesAnUnknownPhrase` | 知らない句を拒否し、**代わりに言える句を名指す**こと |
| `TestReferenceDialogueUIKeepsTheChannelsApart` | チャネルごとの索引で照合し、混ぜないこと |
| `TestParseAnswersIsStrict` | `=` の無い組・二重回答を拒否すること |

## 何を確かめられないか

- **言語理解はしない。** 照合は導出が公開した句との完全一致のみです。「注文を見せて」と「注文を表示」の名寄せはしません。これは NLU の責務であり、この参照実装には持ち込んでいません（設計文書 §11 の未決）
- **実ASR/TTS は無い。** 発話の取得と読み上げは行いません
- **操作を実行しない。** 全スロットが揃うと入力を表示して止まります。実行は既存の `tei view` 経路が持ちます
- 実PostgreSQL を経由した観測ではありません

## 位置づけ

- 意味の正本は `data`／`capability`／`validation`／`persist` のまま。この実装は `internal/operations` の導出を読むだけです
- [対話チャネルの設計](../../plan/design/OPERATION_DIALOGUE_CHANNEL_DESIGN_2026-12.md) の「材料だけで入口が組めるか」を実測する材料
- 製品採用を決めたものではありません
