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
CREATE OR REPLACE FUNCTION public.matches_live_cut(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS (SELECT FROM public.channel_frontier f WHERE
   f.scope=public.cut_scope(c.issuer) AND f.generation=c.cut_number AND f.digest=public.cut_digest(c))
$$;
COMMIT;
