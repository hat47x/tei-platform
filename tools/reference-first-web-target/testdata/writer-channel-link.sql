-- Application guard. Both FDW connections terminate at the restored VM.
-- The independent receipt check in retained_application_cut remains mandatory.
BEGIN;
CREATE FOREIGN TABLE public.channel_sink(scope text, generation bigint, digest text)
 SERVER channel_write OPTIONS (schema_name 'public', table_name 'channel_sink');
CREATE FOREIGN TABLE public.channel_frontier(scope text, generation bigint, digest text)
 SERVER channel_read OPTIONS (schema_name 'public', table_name 'channel_frontier');
CREATE FUNCTION public.send_channel() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.channel_sink VALUES(public.cut_scope(NEW.issuer),NEW.cut_number,public.cut_digest(NEW));
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.send_channel() FROM PUBLIC;
CREATE TRIGGER record_channel AFTER INSERT OR UPDATE ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.send_channel();
CREATE FUNCTION public.matches_channel_cut(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS (SELECT FROM public.channel_frontier f WHERE
   f.scope=public.cut_scope(c.issuer) AND f.generation=c.cut_number AND f.digest=public.cut_digest(c))
$$;
REVOKE ALL ON FUNCTION public.matches_channel_cut(public.writer_checkpoint) FROM PUBLIC;

-- The guest and the files can agree on an obsolete cut. Keep the original
-- check against the running issuer even when a guest channel is installed.
CREATE OR REPLACE FUNCTION public.read_live_application_cut() RETURNS SETOF public.writer_checkpoint
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.* FROM public.retained_application_cut c
 WHERE public.matches_channel_cut(ROW(c.*)::public.writer_checkpoint)
   AND public.matches_live_cut(ROW(c.*)::public.writer_checkpoint)
$$;
COMMIT;
