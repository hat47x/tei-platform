-- The fence cluster can be restored. Its independent mount is read-only.
BEGIN;
REVOKE SELECT ON public.retained_writer_cut FROM writer_reader;
REVOKE EXECUTE ON FUNCTION public.read_retained() FROM writer_reader;
CREATE FUNCTION public.read_protected_cut() RETURNS SETOF public.writer_checkpoint
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.* FROM public.writer_checkpoint c
 JOIN public.retained_writer_cut r USING (issuer,incarnation)
 WHERE NOT pg_is_in_recovery()
$$;
REVOKE ALL ON FUNCTION public.read_protected_cut() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.read_protected_cut() TO writer_reader;
CREATE VIEW public.protected_cut AS SELECT * FROM public.read_protected_cut();
GRANT SELECT ON public.protected_cut TO writer_reader;
COMMIT;
