-- Install once as a database administrator in a dedicated database.
BEGIN;
CREATE SCHEMA aipdlc;
REVOKE ALL ON SCHEMA aipdlc FROM PUBLIC;
CREATE ROLE aipdlc_reader NOLOGIN;
CREATE ROLE aipdlc_writer NOLOGIN IN ROLE aipdlc_reader;
CREATE TABLE aipdlc.history (
  revision bigint PRIMARY KEY CHECK(revision > 0),
  author name NOT NULL DEFAULT session_user,
  committed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  snapshot jsonb NOT NULL CHECK(jsonb_typeof(snapshot) = 'object')
);
GRANT USAGE ON SCHEMA aipdlc TO aipdlc_reader;
GRANT SELECT ON aipdlc.history TO aipdlc_reader;
CREATE FUNCTION aipdlc.publish(parent bigint, payload jsonb) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
  LOCK TABLE aipdlc.history IN SHARE ROW EXCLUSIVE MODE;
  IF parent IS DISTINCT FROM (SELECT coalesce(max(revision),0) FROM aipdlc.history) THEN
    RAISE EXCEPTION 'Revision conflict';
  END IF;
  INSERT INTO aipdlc.history(revision,snapshot) VALUES(parent+1,payload);
  RETURN parent+1;
END;
$$;
REVOKE ALL ON FUNCTION aipdlc.publish(bigint,jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION aipdlc.publish(bigint,jsonb) TO aipdlc_writer;
COMMIT;
