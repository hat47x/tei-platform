-- Synthetic recovery controller. The running backend retains its accepted
-- generation in local variables across transactions, inside the witness VM.
CREATE PROCEDURE run_controller() LANGUAGE plpgsql AS $$
DECLARE
 high bigint := 0;
 approved uuid;
 n bigint;
 candidate uuid;
BEGIN
 LOOP
   SELECT cut_number,incarnation INTO n,candidate FROM writer_checkpoint;
   IF n>high THEN
     high:=n;
     approved:=candidate;
   END IF;
   IF n=high AND approved=candidate THEN
     PERFORM set_config('application_name','approved:'||high||':'||approved,false);
   ELSE
     PERFORM set_config('application_name','closed',false);
   END IF;
   COMMIT;
   PERFORM pg_sleep(0.1);
 END LOOP;
END $$;
REVOKE ALL ON PROCEDURE run_controller() FROM PUBLIC;
-- Make the fixture's admitted boot depend on the controller's live decision.
ALTER TABLE writer_boot RENAME TO boot_record;
CREATE VIEW controller_state AS
 SELECT pid,backend_start,application_name FROM pg_stat_activity
 WHERE client_addr IS NULL AND usename='postgres' AND datname='witness'
 AND query='CALL run_controller()' AND state='active';
CREATE FUNCTION controller_ready() RETURNS boolean LANGUAGE SQL SECURITY DEFINER
 SET search_path=pg_catalog AS $$
 SELECT EXISTS (SELECT FROM public.controller_state a CROSS JOIN public.writer_checkpoint c
 WHERE a.application_name='approved:'||c.cut_number||':'||c.incarnation)
$$;
REVOKE ALL ON FUNCTION controller_ready() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION controller_ready() TO writer_reader;
CREATE VIEW writer_boot AS SELECT b.* FROM boot_record b WHERE controller_ready();
GRANT SELECT ON writer_boot TO writer_reader;
