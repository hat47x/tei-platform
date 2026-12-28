# 参照 Pattern の一行読取り 独立検証キット

任意の `tei` バイナリが、通常の `tei view -environment` で参照 Pattern を型付きキーから読めるかを、実 PostgreSQL で判定する。期待値は確定設計と `workspace/`・`seed.sql` の宣言だけから導いた。データはすべて合成。

## 実行

DB 名は `tei_reference_read_e2e` か `tei_reference_read_e2e_b` だけを受け付ける。使い捨て DB を使う。`seed.sql` が `members` `copies` `loans` `loan_items` を作り直す。

```sh
export TEI=/path/to/tei
export BASELINE_TEI=/path/to/base-tei   # 任意。header-detail の出力一致を確認する
export TEI_VIEW_PG_DSN='<使い捨てDBのDSN>'
export PSQL='psql -h 127.0.0.1 -U <user> -d tei_reference_read_e2e'   # 同じDBへの独立接続
export EVIDENCE=evidence.json
python3 -I verify.py
```

終了コードは全件 PASS で 0、FAIL があれば 1。`BASELINE_TEI` がなければ一致確認は SKIP と表示する(合格ではない)。

## 接続先の確認

開始時に `PSQL` で書いた乱数を CLI で読み、同じ DB だと確かめる。読めなければ実行しない。参照読取りができない版(基準版など)もここで止まる。

## 任意属性の見分け

`members.memo` だけは任意列。`member_optional` の一行読取りで、NULL(`m-005`)は `lib.member.memo` キーを持つ JSON `null`、空文字(`m-006`)は `""`、値(`m-001`)は文字列、行なし(`m-999`)は `rowCount` 0 と区別できることを確認する。

## 返った行のキーの確認

件数の検査は、SQL がキーで絞ったことを示さない。キーで絞らない SQL が別の行を返す場合と、必須のキー列を返さない場合は拒否する。任意のキー列を返さない宣言は読め、そのキーの `matchedInRow` が `false` になる(`delivery-candidate/view_reference.py` の S1・S3)。`char(n)` の埋め草の空白は同じキーとして扱う。大文字小文字を区別しない列など、DB だけが等しいとみなす値は拒否する。

## 無変更の確認が見る範囲

CLI 呼び出しごとに前後を比べる。利用者 schema の全テーブルの行数と行内容の md5、schema・relation・制約・関数の一覧、sequence の現在値。見ないもの: 一時テーブル、role・権限・設定、統計、トランザクション ID、他の database。読取り専用トランザクションそのものは観測せず、INSERT を含む realization の拒否と無変更で代替する。

## 証明しないこと

- 基準版はすべての参照読取りを拒否するため、拒否ケースの PASS は基準版でも出る。合否は全件で判断する。
- 拒否理由の文言は設計で固定していないので、接続失敗と区別できることと主要語だけを見る。
- REPEATABLE READ の指定、生成物・UI での実行、PostgreSQL 16 以外、部分 index・式 index による一意性、複数 persistence mapping、decimal・日時型キーの型不正、browse の回帰は未確認。
