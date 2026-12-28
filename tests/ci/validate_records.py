"""Validate nested data and field types in the actual project history."""
import json
from pathlib import Path

import jsonschema

ROOT = Path(__file__).resolve().parents[2]
REGISTRIES = {"evidence": "evidence", "pullrequest": "pull-requests", "lesson": "entries"}


def main():
    errors = []
    for path in sorted((ROOT / "contracts").glob("*.schema.json")):
        schema = json.loads(path.read_text(encoding="utf-8"))
        cls = jsonschema.validators.validator_for(schema)
        cls.check_schema(schema)
        validator = cls(schema, format_checker=jsonschema.FormatChecker())
        kind = path.name.split(".")[0]
        name = REGISTRIES.get(kind, kind + "s")
        source = ROOT / "knowledge" / (name + ".jsonl")
        if not source.exists():
            continue
        for i, line in enumerate(source.read_text(encoding="utf-8").splitlines(), 1):
            if not line.strip():
                continue
            for error in validator.iter_errors(json.loads(line)):
                # Report the location without echoing potentially sensitive data.
                errors.append(f"{source.name}:{i} {error.json_path} {error.validator}")
    if errors:
        raise SystemExit("\n".join(errors))
    print("Registry records conform to their JSON schemas")


if __name__ == "__main__":
    main()
