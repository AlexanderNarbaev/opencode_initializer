-- Install once with psql as the administrator of a dedicated database.
-- For an existing W9 registry, pass -v from_w9=true. Preserve its history.
\set ON_ERROR_STOP on
BEGIN;
\if :{?from_w9}
\else
  \set from_w9 false
\endif
\if :from_w9
  REVOKE SELECT ON aipdlc.history FROM aipdlc_reader;
  DROP FUNCTION aipdlc.publish(bigint,jsonb);
\else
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
\endif

-- Historical W9 rows have no attested identity. Never infer it from today's login.
ALTER TABLE aipdlc.history ADD COLUMN principal jsonb;
CREATE TABLE aipdlc.principals (
  login name PRIMARY KEY,
  login_oid oid NOT NULL UNIQUE,
  issuer text NOT NULL CHECK(octet_length(issuer) BETWEEN 1 AND 512 AND issuer !~ '[[:space:][:cntrl:]]'),
  subject text NOT NULL CHECK(octet_length(subject) BETWEEN 1 AND 512 AND subject !~ '[[:space:][:cntrl:]]'),
  UNIQUE (issuer,subject)
);

-- Only the administrator provisions bindings. A recreated login has a new OID.
-- SET ROLE does not change session_user.
CREATE FUNCTION aipdlc.principal() RETURNS jsonb
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
  actor jsonb;
BEGIN
  SELECT jsonb_build_object('role',p.login,'issuer',p.issuer,'subject',p.subject,
                            'writer',pg_has_role(session_user,'aipdlc_writer','USAGE'))
    INTO actor FROM aipdlc.principals p JOIN pg_catalog.pg_roles r ON r.oid=p.login_oid AND r.rolname=p.login
    WHERE p.login=session_user AND r.rolcanlogin AND pg_has_role(session_user,'aipdlc_reader','USAGE');
  IF actor IS NULL THEN
    RAISE EXCEPTION 'Unbound login' USING ERRCODE='42501';
  END IF;
  RETURN actor;
END;
$$;

-- The read functions check the login even when history is empty.
CREATE FUNCTION aipdlc.recent() RETURNS SETOF jsonb
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
  PERFORM aipdlc.principal();
  RETURN QUERY SELECT jsonb_build_object('revision',revision,'author',author,'at',committed_at,'principal',principal)
    FROM aipdlc.history ORDER BY revision DESC LIMIT 100;
END;
$$;
CREATE FUNCTION aipdlc.latest() RETURNS jsonb
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
  PERFORM aipdlc.principal();
  RETURN (SELECT jsonb_build_object('revision',revision,'files',snapshot)
    FROM aipdlc.history ORDER BY revision DESC LIMIT 1);
END;
$$;

CREATE FUNCTION aipdlc.publish_snapshot(parent bigint, payload jsonb) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
DECLARE
  actor jsonb;
BEGIN
  LOCK TABLE aipdlc.history IN SHARE ROW EXCLUSIVE MODE;
  actor := aipdlc.principal();
  IF NOT (actor->>'writer')::boolean THEN
    RAISE EXCEPTION 'Writer role required' USING ERRCODE='42501';
  END IF;
  IF parent IS DISTINCT FROM (SELECT coalesce(max(revision),0) FROM aipdlc.history) THEN
    RAISE EXCEPTION 'Revision conflict';
  END IF;
  INSERT INTO aipdlc.history(revision,snapshot,principal) VALUES(parent+1,payload,actor);
  RETURN parent+1;
END;
$$;

REVOKE ALL ON FUNCTION aipdlc.principal(), aipdlc.recent(), aipdlc.latest(),
  aipdlc.publish_snapshot(bigint,jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION aipdlc.principal(), aipdlc.recent(), aipdlc.latest() TO aipdlc_reader;
GRANT EXECUTE ON FUNCTION aipdlc.publish_snapshot(bigint,jsonb) TO aipdlc_writer;
COMMIT;
