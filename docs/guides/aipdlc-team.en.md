# Team registry in PostgreSQL

The standalone CLI reads local JSONL files. In team mode PostgreSQL stores versioned snapshots of project records. Each user works in a private copy at the same Git revision. Git carries the code, project policy and checklist. The database carries the records listed in `sharedTables` in `core/cmd/aipdlc/team.go`. Kubernetes is optional.

## Provision once

Use an empty dedicated PostgreSQL database with a separate role administrator. Review `deploy/aipdlc/team.sql`. The script creates cluster-wide roles. Configure the approved libpq service, TLS and credentials outside the checkout. Avoid passwords on command lines. The setup script is only for the administrator.

```bash
PGSERVICE=pilot_admin psql -X -v ON_ERROR_STOP=1 -f deploy/aipdlc/team.sql
```

Grant `aipdlc_reader` to existing read-only logins and `aipdlc_writer` to approved publishers. Each writer can publish the entire registry. Use separate logins and exclude sensitive records before the first publication. The database records the authenticated writer. An approval name in a local record remains a declaration.

## Exchange snapshots

Use a separate shell with the authorized team connection. Set `AIPDLC_ROOT` to the working copy. The first writer with a populated registry publishes against revision zero.

```bash
export PGSERVICE=pilot_writer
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

Run this check from the repository root with the compiled CLI. It requires local Docker and a cached `postgres:16-alpine` image. The test uses synthetic tasks in disposable containers with networking disabled.

```bash
bash tests/ci/team.sh core/bin/aipdlc
```

Only one concurrent publication succeeds. Other writers retain their local changes. The test exports history with `pg_dump --data-only`, removes the original container and restores the records into a fresh database with the same schema and roles. It compares every revision, author, timestamp and snapshot. After recovery, a reader cannot write and a writer publishes the next revision. Before rollout, verify backups, access controls and recovery time in your own environment.
