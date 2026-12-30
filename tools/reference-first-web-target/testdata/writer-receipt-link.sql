-- The notary PGDATA and the receipt VM may both rewind. The anchor
-- is provisioned once, independently of both restore domains.
BEGIN;
REVOKE SELECT ON public.writer_checkpoint FROM writer_reader;
CREATE FOREIGN TABLE public.receipt_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER receipt_write OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FOREIGN TABLE public.receipt_frontier (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER receipt_read OPTIONS (schema_name 'public', table_name 'live_application_cut');
CREATE FOREIGN TABLE public.anchor_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER anchor_write OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FOREIGN TABLE public.anchor_frontier (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER anchor_read OPTIONS (schema_name 'public', table_name 'writer_checkpoint');

CREATE FUNCTION public.record_receipt() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.anchor_sink VALUES
   (NEW.issuer,NEW.previous,NEW.incarnation,NEW.cut_number,NEW.origin);
 INSERT INTO public.receipt_sink VALUES
   (NEW.issuer,NEW.previous,NEW.incarnation,NEW.cut_number,NEW.origin);
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.record_receipt() FROM PUBLIC;
CREATE TRIGGER record_receipt AFTER INSERT OR UPDATE ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.record_receipt();

-- No fallback to local agreement, no import from a restored checkpoint.
CREATE VIEW public.live_application_cut AS
 SELECT c.* FROM public.writer_checkpoint c
 JOIN public.receipt_frontier r USING (issuer,origin,cut_number,incarnation)
 JOIN public.anchor_frontier a USING (issuer,origin,cut_number,incarnation)
 WHERE r.previous IS NOT DISTINCT FROM c.previous
   AND a.previous IS NOT DISTINCT FROM c.previous;
GRANT SELECT ON public.live_application_cut TO writer_reader;
COMMIT;
