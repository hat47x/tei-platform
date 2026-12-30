-- The history VM can agree with every restored store. The independent
-- PostgreSQL checkpoint may itself be restored when its reader is bound to
-- live_application_cut and its evidence is kept outside PGDATA.
BEGIN;
CREATE FOREIGN TABLE public.history_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER history_write OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FOREIGN TABLE public.history_frontier (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER history_read OPTIONS (schema_name 'public', table_name 'live_application_cut');
CREATE FUNCTION public.matches_history_cut(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS (SELECT FROM public.history_frontier i WHERE
   i.issuer=c.issuer AND i.origin=c.origin AND i.incarnation=c.incarnation
   AND i.cut_number=c.cut_number AND i.previous IS NOT DISTINCT FROM c.previous)
$$;
REVOKE ALL ON FUNCTION public.matches_history_cut(public.writer_checkpoint) FROM PUBLIC;
CREATE FOREIGN TABLE public.notary_sink (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER notary_write OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FOREIGN TABLE public.notary_frontier (
 issuer text, previous uuid, incarnation uuid, cut_number bigint, origin text
) SERVER notary_read OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE FUNCTION public.matches_notary_cut(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS (SELECT FROM public.notary_frontier i WHERE
   i.issuer=c.issuer AND i.origin=c.origin AND i.incarnation=c.incarnation
   AND i.cut_number=c.cut_number AND i.previous IS NOT DISTINCT FROM c.previous)
$$;
REVOKE ALL ON FUNCTION public.matches_notary_cut(public.writer_checkpoint) FROM PUBLIC;
CREATE FUNCTION public.forward_history() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.notary_sink VALUES
   (NEW.issuer,NEW.previous,NEW.incarnation,NEW.cut_number,NEW.origin);
 INSERT INTO public.history_sink VALUES
   (NEW.issuer,NEW.previous,NEW.incarnation,NEW.cut_number,NEW.origin);
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.forward_history() FROM PUBLIC;
CREATE TRIGGER record_history AFTER INSERT OR UPDATE ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.forward_history();

CREATE OR REPLACE FUNCTION public.read_live_application_cut() RETURNS SETOF public.writer_checkpoint
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.* FROM public.retained_application_cut c
 WHERE public.matches_notary_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_history_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_channel_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_issuer_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_live_cut(ROW(c.*)::public.writer_checkpoint)
$$;
COMMIT;
