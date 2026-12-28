-- 選んだ顧客の鍵で1行だけ読む。読取りのみ。名称では引かない。
SELECT customer_id, postal_code, phone, address_line1, address_line2
FROM public.customers
WHERE customer_id = :customer_id
