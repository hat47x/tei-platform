-- 公開カタログの一覧。
--
-- 掲載されている商品だけを、分類で絞って（分類を渡さなければ全部）、
-- 商品コード順に見せる。注文や在庫の履歴を結合していないので、行の重複
-- （fan-out）は起こらない。
--
-- 分類・続き・1頁の行数は、いずれも省略できる入力（optional）である。
-- 渡さなければ NULL が束縛され、NULL との比較はどの行も選ばないので、
-- `:category IS NULL` が「絞りなし」、`:after IS NULL` が「最初の頁」になる。
-- 分類の値が NULL の商品は、どのみち比較でも選ばれない。
--
-- 続き（after）は、前の頁で最後に見えた商品コードである。コード順の頁送りを
-- 安定させるため、等しくない比較（> ）で次の頁を読む。1頁の行数（page_size）
-- は客の読む量であり、渡さなければ全行を返す（LIMIT なし）。
SELECT
    product_id,
    code,
    name,
    price,
    stock,
    category
FROM public.products
WHERE listed
  AND (category = :category OR :category IS NULL)
  AND (code > :after OR :after IS NULL)
ORDER BY code
LIMIT (SELECT CAST(:page_size AS bigint))
