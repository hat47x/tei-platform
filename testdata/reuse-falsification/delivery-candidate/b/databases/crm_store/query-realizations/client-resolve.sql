-- 選んだ顧客の鍵で1行だけ読む。読取りのみ。名称では引かない。
SELECT bld, tel, cref, zip, st
FROM app.clients
WHERE cref = :client_ref
