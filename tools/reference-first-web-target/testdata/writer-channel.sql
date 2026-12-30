-- Fence guest. The input table stores nothing. Only the append process
-- retains the guard's scoped digest, generation and immutable files.
BEGIN;
CREATE TABLE public.channel_sink(scope text, generation bigint, digest text);
CREATE FUNCTION public.record_channel() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 EXECUTE format('COPY (SELECT %L::text,%L::bigint,%L::text) TO PROGRAM ''/usr/local/bin/tei-retain --record''',
                NEW.scope,NEW.generation,NEW.digest);
 RETURN NULL;
END
$$;
REVOKE ALL ON FUNCTION public.record_channel() FROM PUBLIC;
CREATE TRIGGER submit_channel BEFORE INSERT ON public.channel_sink
 FOR EACH ROW EXECUTE FUNCTION public.record_channel();
GRANT INSERT ON public.channel_sink TO channel_append;

CREATE FUNCTION public.channel_matches(c public.writer_checkpoint) RETURNS boolean
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE prefix text := '/guard/'||public.cut_scope(c.issuer)||'-';
BEGIN
 IF pg_read_file(prefix||c.cut_number,0,65,true) IS DISTINCT FROM public.cut_digest(c)
    OR (pg_stat_file(prefix||(c.cut_number+1),true)).size IS NOT NULL THEN RETURN false; END IF;
 EXECUTE format('COPY (SELECT %L::text,%L::bigint,%L::text) TO PROGRAM ''/usr/local/bin/tei-retain --check''',
                public.cut_scope(c.issuer),c.cut_number,public.cut_digest(c));
 RETURN true;
EXCEPTION WHEN external_routine_exception THEN RETURN false;
END
$$;
REVOKE ALL ON FUNCTION public.channel_matches(public.writer_checkpoint) FROM PUBLIC;
CREATE FUNCTION public.read_channel() RETURNS TABLE(scope text,generation bigint,digest text)
 LANGUAGE sql SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT public.cut_scope(issuer) AS scope, cut_number AS generation, public.cut_digest(c) AS digest
 FROM public.writer_checkpoint c WHERE public.channel_matches(c);
$$;
REVOKE ALL ON FUNCTION public.read_channel() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.read_channel() TO channel_reader;
CREATE VIEW public.channel_frontier AS SELECT * FROM public.read_channel();
GRANT SELECT ON public.channel_frontier TO channel_reader;
COMMIT;
