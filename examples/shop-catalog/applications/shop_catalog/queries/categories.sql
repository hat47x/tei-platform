-- 分類の一覧。
--
-- 掲載されている商品が持つ分類を、重複なく、分類名順に返す。
-- 一覧の絞り込み（catalog の category 入力）で客が選べる値の選択肢である。
-- 非掲載の商品の分類は選択肢に現れない。
--
-- browse 読み取りは行を一意に並べるため、各行が商品の鍵を持つ必要がある。
-- 分類ごとに、その分類で最小の商品番号をその行の鍵にする（鍵は一意に
-- なる。分類が重複する行は現れない）。
SELECT
    min(product_id) AS product_id,
    category
FROM public.products
WHERE listed AND category IS NOT NULL
GROUP BY category
ORDER BY category
