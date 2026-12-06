-- 公開カタログの一覧。
--
-- 掲載されている商品だけを、分類で絞って（分類を渡さなければ全部）、商品コード順に見せる。
-- 注文や在庫の履歴を結合していないので、行の重複（fan-out）は起こらない。
--
-- 分類は省略できる入力（optional）である。渡さなければ NULL が束縛され、
-- NULL との比較はどの行も選ばないので、`:category IS NULL` が「絞りなし」になる。
-- 分類の値が NULL の商品は、どのみち比較でも選ばれない。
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
ORDER BY code
