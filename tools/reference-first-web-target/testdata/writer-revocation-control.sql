-- Test-only control for writer_revocation_liveness_test.go: it shows that the
-- required properties can be met together. Not a proposed product schema.
-- Load after writer-incarnation.sql and writer-publish.sql.
BEGIN;
CREATE SERVER outside_read FOREIGN DATA WRAPPER postgres_fdw
 OPTIONS (host '127.0.0.1', port '5432', dbname 'tei_rev_outside', connect_timeout '3', keep_connections 'false');
CREATE USER MAPPING FOR CURRENT_USER SERVER outside_read OPTIONS (user 'writer_reader', password 'x');
CREATE FOREIGN TABLE public.external_row (issuer text, incarnation uuid, cut_number bigint)
 SERVER outside_read OPTIONS (schema_name 'public', table_name 'writer_checkpoint');
CREATE TABLE public.writer_cut_outbox (
 cut_number bigint PRIMARY KEY, issuer text NOT NULL, previous uuid, incarnation uuid NOT NULL, origin text NOT NULL
);
-- The sequence now names the last delivered cut, so an aborted revocation
-- leaves no gap and an undelivered one keeps admission closed.
-- rotate-begin
CREATE OR REPLACE FUNCTION public.rotate_writer_incarnation() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE cut bigint;
BEGIN
 LOCK TABLE public.writer_incarnation IN SHARE ROW EXCLUSIVE MODE;
 cut := coalesce((SELECT cut_number FROM public.writer_incarnation),0)+1;
 IF TG_RELID='public.writer_seal'::regclass THEN
   INSERT INTO public.writer_incarnation AS a VALUES
    (NEW.issuer, current_setting('cluster_name')||':'||left(pg_walfile_name(pg_current_wal_insert_lsn()),8),
     NEW.generation, NEW.seal, gen_random_uuid(), cut)
   ON CONFLICT (issuer) DO UPDATE SET generation=excluded.generation,
     seal=excluded.seal, incarnation=excluded.incarnation, cut_number=excluded.cut_number
   WHERE a.generation<excluded.generation AND a.origin=excluded.origin;
   IF NOT FOUND THEN RAISE EXCEPTION 'writer generation regression'; END IF;
 ELSE
   UPDATE public.writer_incarnation SET incarnation=gen_random_uuid(), cut_number=cut;
 END IF;
 RETURN NULL;
END
$$;
-- rotate-end
CREATE OR REPLACE FUNCTION public.publish_cut() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO public.writer_cut_outbox VALUES
  (NEW.cut_number,NEW.issuer,OLD.incarnation,NEW.incarnation,NEW.origin);
 RETURN NULL;
END
$$;
CREATE FUNCTION public.deliver_cuts() RETURNS void
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE p record; last bigint;
BEGIN
 PERFORM pg_advisory_xact_lock(9415);
 -- The witness may have accepted a cut whose acknowledgement was lost.
 SELECT o.cut_number INTO last FROM public.writer_cut_outbox o JOIN public.external_row e USING (issuer,incarnation);
 DELETE FROM public.writer_cut_outbox WHERE cut_number<=last;
 FOR p IN SELECT * FROM public.writer_cut_outbox ORDER BY cut_number LOOP
   INSERT INTO public.external_sink VALUES (p.issuer,p.previous,p.incarnation,p.cut_number,p.origin);
   DELETE FROM public.writer_cut_outbox WHERE cut_number=p.cut_number;
   last := p.cut_number;
 END LOOP;
 IF last IS NOT NULL THEN PERFORM setval('public.writer_cut_number',last); END IF;
END
$$;
CREATE FUNCTION public.writer_cut_status() RETURNS text
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE seen uuid;
BEGIN
 BEGIN
   SELECT incarnation INTO seen FROM public.external_row;
 EXCEPTION WHEN sqlclient_unable_to_establish_sqlconnection THEN RETURN 'unreachable';
 END;
 IF EXISTS (SELECT FROM public.writer_cut_outbox WHERE previous IS NOT DISTINCT FROM seen OR incarnation=seen)
 THEN RETURN 'undelivered'; END IF;
 IF EXISTS (SELECT FROM public.writer_incarnation WHERE incarnation=seen) THEN RETURN 'current'; END IF;
 RETURN 'stale';
END
$$;
COMMIT;
