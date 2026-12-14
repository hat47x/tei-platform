-- 公開カタログの一覧。
--
-- 掲載されている商品だけを、分類で絞って（分類を渡さなければ全部）、
-- 商品コード順に見せる。注文や在庫の履歴を結合していないので、行の重複
-- （fan-out）は起こらない。
--
-- 分類・続き・1頁の行数・検索語は、いずれも省略できる入力（optional）である。
-- 渡さなければ NULL が束縛され、NULL との比較はどの行も選ばないので、
-- `:category IS NULL` が「絞りなし」、`:after IS NULL` が「最初の頁」、
-- `:q IS NULL` が「絞りなし」になる。分類の値が NULL の商品は、どのみち
-- 比較でも選ばれない。
--
-- 検索語（q）は商品名の部分一致である。大文字小文字を同一視する
-- （客が書いた語の書き方に依らない）。% と _ は SQL の LIKE が持つ
-- まさにそのパターンとして読む（QueryのSQLは呼び出し側が書いたパターンを
-- SQL に渡す。解釈し直さない）。
--
-- 在庫の有無（orderable）は、在庫が正かどうかを SQL 側で読む（採用済みの
-- 方針）。客が注文できるかの告知であり、在庫 0 の商品も一覧には出る。
SELECT
    product_id,
    code,
    name,
    price,
    stock,
    category,
    stock > 0 AS orderable
FROM public.products
WHERE listed
  AND (category = :category OR :category IS NULL)
  AND (code > :after OR :after IS NULL)
  AND (name ILIKE ('%' || replace(:q, '%', '%%') || '%') OR :q IS NULL)
ORDER BY code
LIMIT (SELECT CAST(:page_size AS bigint))
