-- 商品の単票照会。商品コードで一意に読む。
--
-- 掲載されている商品だけを返す。非掲載（listed=false）の商品は、一覧と同じく
-- 単票でも見せない（客が URL を直打ちしても読めない）。
-- 在庫の有無（orderable）は、在庫が正かどうかを SQL 側で読む（採用済みの方針）。
SELECT
    product_id,
    code,
    name,
    price,
    stock,
    category,
    stock > 0 AS orderable
FROM public.products
WHERE code = :code AND listed
