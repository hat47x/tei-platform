-- Local observation is diagnostic only. Publish only the retained cut.
BEGIN;
ALTER VIEW public.protected_cut RENAME TO retained_application_cut;
CREATE VIEW public.application_cut AS
 SELECT * FROM public.writer_checkpoint
 WHERE NOT pg_is_in_recovery() AND EXISTS (
   SELECT FROM pg_catalog.pg_trigger
   WHERE tgrelid='public.writer_checkpoint'::regclass AND tgname='checkpoint_predecessor'
     AND tgfoid='public.advance_checkpoint()'::regprocedure AND tgenabled IN ('O','A'));
REVOKE ALL ON public.application_cut FROM PUBLIC;
REVOKE SELECT ON public.retained_application_cut FROM writer_reader;
REVOKE EXECUTE ON FUNCTION public.read_protected_cut() FROM writer_reader;
CREATE FUNCTION public.matches_live_cut(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 -- Fixed command receives only two hashes and a typed generation via stdin.
 EXECUTE format('COPY (SELECT %L::text,%L::bigint,%L::text) TO PROGRAM ''/usr/local/bin/tei-retain --check''',
     public.cut_scope(c.issuer), c.cut_number, public.cut_digest(c));
 RETURN true;
EXCEPTION WHEN external_routine_exception THEN
 RETURN false;
END
$$;
REVOKE ALL ON FUNCTION public.matches_live_cut(public.writer_checkpoint) FROM PUBLIC;
CREATE FUNCTION public.read_live_application_cut() RETURNS SETOF public.writer_checkpoint
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.* FROM public.retained_application_cut c
 WHERE public.matches_live_cut(ROW(c.*)::public.writer_checkpoint)
$$;
REVOKE ALL ON FUNCTION public.read_live_application_cut() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.read_live_application_cut() TO writer_reader;
CREATE VIEW public.live_application_cut AS SELECT * FROM public.read_live_application_cut();
GRANT SELECT ON public.live_application_cut TO writer_reader;
COMMIT;
