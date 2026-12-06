-- 公開カタログの一覧。
--
-- 掲載されている商品だけを、分類で絞って（分類が ALL なら全部）、商品コード順に見せる。
-- 注文や在庫の履歴を結合していないので、行の重複（fan-out）は起こらない。
--
-- 分類に「絞りなし」を表す値として ALL を置いてあるのは、Query の入力に
-- 「省略可」「既定値」の宣言が無く、空文字を渡すと「値が未指定」として
-- 拒否されるためである（この例_README の「確かめていないこと」を参照）。
SELECT
    product_id,
    code,
    name,
    price,
    stock,
    category
FROM public.products
WHERE listed
  AND (category = :category OR :category = 'ALL')
ORDER BY code
