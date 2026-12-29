-- Provision once, before the first cut. No bootstrap from a restored row.
BEGIN;
CREATE FOREIGN TABLE public.fence_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER fence_write OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FOREIGN TABLE public.fence_source (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER fence_read OPTIONS (schema_name 'public', table_name 'protected_cut');
CREATE FUNCTION public.forward_cut() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.fence_sink VALUES
   (NEW.issuer,NEW.previous,NEW.incarnation,NEW.cut_number,NEW.origin);
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.forward_cut() FROM PUBLIC;
-- Alphabetical trigger order checks the remote predecessor before consuming a file.
CREATE TRIGGER forward_cut AFTER INSERT OR UPDATE ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.forward_cut();
REVOKE SELECT ON public.retained_writer_cut FROM writer_reader;
REVOKE EXECUTE ON FUNCTION public.read_retained() FROM writer_reader;
CREATE FUNCTION public.read_verified() RETURNS TABLE(issuer text,incarnation uuid)
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.issuer,c.incarnation FROM public.writer_checkpoint c
 JOIN public.retained_writer_cut r USING (issuer,incarnation)
 JOIN public.fence_source f ON f.issuer=c.issuer AND f.origin=c.origin
 AND f.cut_number=c.cut_number AND f.incarnation=c.incarnation
 AND f.previous IS NOT DISTINCT FROM c.previous
 WHERE EXISTS (SELECT FROM pg_catalog.pg_trigger
  WHERE tgrelid='public.writer_checkpoint'::regclass AND tgname='forward_cut'
    AND tgfoid='public.forward_cut()'::regprocedure AND tgenabled IN ('O','A'))
$$;
REVOKE ALL ON FUNCTION public.read_verified() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.read_verified() TO writer_reader;
CREATE VIEW public.protected_writer_cut AS SELECT * FROM public.read_verified();
GRANT SELECT ON public.protected_writer_cut TO writer_reader;
COMMIT;
