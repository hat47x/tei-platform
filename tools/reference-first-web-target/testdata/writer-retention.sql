-- On the proof service only. One protected path per issuer and cut.
BEGIN;
DROP TABLE writer_boot;
REVOKE SELECT ON writer_checkpoint FROM writer_reader;
CREATE FUNCTION public.cut_scope(text) RETURNS text LANGUAGE sql IMMUTABLE STRICT
 SET search_path=pg_catalog AS $$ SELECT encode(sha256(convert_to($1,'UTF8')),'hex') $$;
CREATE FUNCTION public.cut_digest(public.writer_checkpoint) RETURNS text LANGUAGE sql STRICT
 SET search_path=pg_catalog AS $$
 SELECT encode(sha256(convert_to(jsonb_build_array($1.issuer,$1.origin,$1.cut_number,$1.previous,$1.incarnation)::text,'UTF8')),'hex')
$$;
CREATE FUNCTION public.retained(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE prefix text := '/retention/'||public.cut_scope(c.issuer)||'-';
BEGIN
 RETURN c.cut_number>0
 AND pg_read_file(prefix||c.cut_number,0,65,true)=public.cut_digest(c)
 AND (pg_stat_file(prefix||(c.cut_number+1),true)).size IS NULL;
END
$$;
REVOKE ALL ON FUNCTION public.retained(public.writer_checkpoint) FROM PUBLIC;
CREATE FUNCTION public.retain_cut() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='UPDATE' AND public.retained(OLD) IS NOT TRUE THEN
   RAISE EXCEPTION 'retained cut mismatch';
 END IF;
 -- Only hex literals and a typed bigint enter the SELECT. The command
 -- is fixed; COPY sends the values on standard input.
 EXECUTE format('COPY (SELECT %L::text,%L::bigint,%L::text) TO PROGRAM ''/usr/local/bin/tei-retain''',
     public.cut_scope(NEW.issuer), NEW.cut_number, public.cut_digest(NEW));
 IF public.retained(NEW) IS NOT TRUE THEN RAISE EXCEPTION 'retention unavailable'; END IF;
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.retain_cut() FROM PUBLIC;
CREATE TRIGGER retain_receipt AFTER INSERT OR UPDATE ON public.writer_checkpoint
 FOR EACH ROW EXECUTE FUNCTION public.retain_cut();
CREATE FUNCTION public.read_retained() RETURNS TABLE(issuer text,incarnation uuid)
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT c.issuer,c.incarnation FROM public.writer_checkpoint c WHERE public.retained(c)
 AND (SELECT count(*) FROM pg_catalog.pg_trigger
 WHERE tgrelid='public.writer_checkpoint'::regclass AND tgenabled IN ('O','A')
 AND (tgname,tgfoid) IN (('checkpoint_predecessor','public.advance_checkpoint()'::regprocedure),
                          ('retain_receipt','public.retain_cut()'::regprocedure)))=2
$$;
REVOKE ALL ON FUNCTION public.read_retained() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.read_retained() TO writer_reader;
CREATE VIEW public.retained_writer_cut AS SELECT * FROM public.read_retained();
GRANT SELECT ON public.retained_writer_cut TO writer_reader;
COMMIT;
