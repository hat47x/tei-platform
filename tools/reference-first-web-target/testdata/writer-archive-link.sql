-- Require the running witness and the ordered file history in addition to all three guests.
BEGIN;
CREATE FUNCTION public.matches_archive_cut(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 -- Fixed command receives only two hashes and a typed generation via stdin.
 EXECUTE format('COPY (SELECT %L::text,%L::bigint,%L::text) TO PROGRAM ''/usr/local/bin/tei-retain --verify''',
     public.cut_scope(c.issuer), c.cut_number, public.cut_digest(c));
 RETURN true;
EXCEPTION WHEN external_routine_exception THEN
 RETURN false;
END
$$;
REVOKE ALL ON FUNCTION public.matches_archive_cut(public.writer_checkpoint) FROM PUBLIC;
CREATE OR REPLACE FUNCTION public.read_live_application_cut() RETURNS SETOF public.writer_checkpoint
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.* FROM public.retained_application_cut c
 WHERE public.matches_archive_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_channel_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_issuer_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_live_cut(ROW(c.*)::public.writer_checkpoint)
$$;
COMMIT;
