-- The issuer guest may agree with both the channel and a restored volume.
-- Its verdict must never replace the check against the live volume writer.
BEGIN;
CREATE FOREIGN TABLE public.issuer_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER issuer_write OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FOREIGN TABLE public.issuer_frontier (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER issuer_read OPTIONS (schema_name 'public', table_name 'live_application_cut');

CREATE FUNCTION public.forward_issuer() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.issuer_sink VALUES
   (NEW.issuer,NEW.previous,NEW.incarnation,NEW.cut_number,NEW.origin);
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.forward_issuer() FROM PUBLIC;
CREATE TRIGGER record_issuer AFTER INSERT OR UPDATE ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.forward_issuer();

CREATE FUNCTION public.matches_issuer_cut(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS (SELECT FROM public.issuer_frontier i WHERE
   i.issuer=c.issuer AND i.origin=c.origin AND i.incarnation=c.incarnation
   AND i.cut_number=c.cut_number AND i.previous IS NOT DISTINCT FROM c.previous)
$$;
REVOKE ALL ON FUNCTION public.matches_issuer_cut(public.writer_checkpoint) FROM PUBLIC;

CREATE OR REPLACE FUNCTION public.read_live_application_cut() RETURNS SETOF public.writer_checkpoint
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.* FROM public.retained_application_cut c
 WHERE public.matches_channel_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_issuer_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_live_cut(ROW(c.*)::public.writer_checkpoint)
$$;
COMMIT;
