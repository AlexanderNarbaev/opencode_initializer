#!/usr/bin/env python3
"""scripts/make-release-provenance.py — the provenance of the artifact.

The file answers the question "where did this file come from": from
which commit, by which workflow, by whom. The format is the one that
the check of the supply chain of the project reads — the file is
attached to the release under the name of the artifact with the suffix
".intoto.jsonl".

Usage:
    python3 scripts/make-release-provenance.py ARTIFACT OUT COMMIT REPO [REF]
"""
import hashlib
import json
import sys

artifact = sys.argv[1]
out = sys.argv[2]
commit = sys.argv[3]
repo = sys.argv[4]
workflow_ref = sys.argv[5] if len(sys.argv) > 5 else ""

with open(artifact, "rb") as handle:
    digest = hashlib.sha256(handle.read()).hexdigest()

subject = [{
    "name": artifact,
    "digest": {"sha256": digest},
}]

predicate = {
    "buildDefinition": {
        "buildType": "https://github.com/opencode-initializer/release/v1",
        "externalParameters": {
            "workflow": {
                "ref": workflow_ref,
                "repository": repo,
                "path": ".github/workflows/release.yml",
            },
            "vars": [],
        },
        "internalParameters": {
            "runner": {"environment": "github-hosted"},
        },
        "resolvedDependencies": [
            {"uri": f"git+{repo}@{commit}", "digest": {"gitCommit": commit}},
        ],
    },
    "runDetails": {
        "builder": {"id": f"https://github.com/actions/runner/github-hosted"},
        "metadata": {"invocationId": commit},
    },
}

statement = {
    "_type": "https://in-toto.io/Statement/v1",
    "subject": subject,
    "predicateType": "https://slsa.dev/provenance/v1",
    "predicate": predicate,
}

with open(out, "w", encoding="utf-8") as handle:
    handle.write(json.dumps(statement, indent=2) + "\n")

print(f"provenance: {out}")
