-- 商品の単票照会。商品コードで一意に読む。
--
-- 掲載されている商品だけを返す。非掲載（listed=false）の商品は、一覧と同じく
-- 単票でも見せない（客が URL を直打ちしても読めない）。
SELECT
    product_id,
    code,
    name,
    price,
    stock,
    category
FROM public.products
WHERE code = :code AND listed
