# Team registry in PostgreSQL

The standalone CLI reads local JSONL files. In team mode PostgreSQL stores versioned snapshots of project records. Each user works in a private copy at the same Git revision. Git carries the code, project policy and checklist. The database carries the records listed in `sharedTables` in `core/cmd/aipdlc/team.go`. Kubernetes is optional.

## Provision once

Use an empty dedicated PostgreSQL database with a separate role administrator. Review `deploy/aipdlc/team.sql`. The script creates cluster-wide roles. Configure the approved libpq service, TLS and credentials outside the checkout. Avoid passwords on command lines. The setup script is only for the administrator.

```bash
PGSERVICE=pilot_admin psql -X -v ON_ERROR_STOP=1 -f deploy/aipdlc/team.sql
```

For an existing W9 database, stop writers, take a backup and run the same command with `-v from_w9=true` before `-f`. Upgrade all clients. Legacy rows retain their authors with `principal: null`. Direct reader access to the table and the old publication function are removed.

## Bind a login

The administrator verifies the individual login against the corporate directory. Use a stable issuer and opaque subject. Replace the examples with values approved by the site. Grant `aipdlc_reader` for read access or `aipdlc_writer` for publication of the entire registry. Check that the insert returns the intended login.

```sql
BEGIN;
GRANT aipdlc_writer TO pilot_user;
INSERT INTO aipdlc.principals(login,login_oid,issuer,subject)
  SELECT rolname,oid,'example-directory','employee-1042'
  FROM pg_catalog.pg_roles WHERE rolname='pilot_user' AND rolcanlogin
  RETURNING login;
COMMIT;
```

The database checks the authenticated login and role OID on every exchange. Shared service logins cannot distinguish users. A new role with a reused name needs a new binding. To revoke access, delete the login's row from `aipdlc.principals`, revoke role membership and terminate any active sessions according to site policy. Recreate bindings from verified directory records after restoring to a new cluster. Keep identifiers and history within the site.

Each publication stores the writer's identity at that time. An approval name inside a snapshot remains a declaration. Exclude sensitive records before publishing. This procedure relies on administrator verification and PostgreSQL authentication. It does not contact an identity provider.

## Exchange snapshots

Use a separate shell with the authorized team connection. Set `AIPDLC_ROOT` to the working copy. The first writer with a populated registry publishes against revision zero.

```bash
export PGSERVICE=pilot_writer
./aipdlc team identity
./aipdlc team history
./aipdlc team push --revision 0
```

On another machine, start from the same code and contracts with an empty `knowledge/`. Pull and note the revision returned. Use that exact parent when publishing changes.

```bash
./aipdlc team pull
./aipdlc status --json
./aipdlc plan
```

A conflict means another writer published first. Keep your copy and pull into a clean one. Reconcile the changes before publishing. Never retry a stale snapshot with a newer revision number. Pull refuses to overwrite divergent local data unless the user supplies the exact local snapshot digest after backup. A committed local journal replays on the next core read. A damaged journal stops work. Preserve both files and journal for recovery.

## Recovery rehearsal

Run this check from the repository root with the compiled CLI. It requires Python 3, local Docker and a cached `postgres:16-alpine` image. The test uses synthetic tasks in disposable containers with networking disabled.

```bash
bash tests/ci/team.sh core/bin/aipdlc
```

Only one concurrent publication succeeds. Other writers retain their local changes. The test exports history with `pg_dump --data-only`, removes the original container and restores the records into a fresh database with the same schema and roles. It compares every revision, author, timestamp and snapshot. After recovery, a reader cannot write and a writer publishes the next revision. Before rollout, verify backups, access controls and recovery time in your own environment.

The load trial launches concurrent CLI writers and readers before and after a forced container stop. It checks PostgreSQL lock waiters before the stop, every local edit, all committed snapshots and role denials after restart. Each synthetic login uses a separate SCRAM password.

`TEAM_METRICS` reports nearest-rank p50, p95 and maximum CLI durations in milliseconds, including Docker and authentication. Conflicts are counted separately. `kill_to_read_ms` includes the offline check and restart through the first successful history read. The trial measures a single local database. Identity federation, replica failover, sustained production traffic and site recovery targets need separate validation. After an ambiguous network failure, inspect history and compare the latest snapshot with your copy before retrying.
