"""Require a clean pytest report and every named infrastructure scenario."""

import sys
import xml.etree.ElementTree as ET

REQUIRED = {
    "TestPostgresContainer.test_postgres_starts",
    "TestPostgresContainer.test_postgres_accepts_connections",
    "TestPostgresContainer.test_postgres_creates_database",
    "TestRedisContainer.test_redis_starts",
    "TestRedisContainer.test_redis_accepts_connections",
    "TestRedisContainer.test_redis_stores_data",
    "TestQdrantContainer.test_qdrant_starts",
    "TestContainerIntegration.test_docker_compose_config",
    "TestContainerIntegration.test_dockerfile_syntax",
}


def check(path):
    report = ET.parse(path)
    for suite in report.iter("testsuite"):
        if any(int(suite.get(status, "0")) for status in ("skipped", "errors", "failures")):
            raise SystemExit("Required pytest suite did not pass")
        if "tests" in suite.attrib and int(suite.attrib["tests"]) != len(suite.findall(".//testcase")):
            raise SystemExit("Incomplete pytest report")
    cases = report.findall(".//testcase")
    observed = set()
    for case in cases:
        name = f"{case.attrib['classname']}.{case.attrib['name']}"
        if any(case.find(status) is not None for status in ("skipped", "failure", "error")):
            raise SystemExit(f"Required pytest case did not pass: {name}")
        prefix = "tests.integration.test_infra_containers."
        if name.startswith(prefix):
            observed.add(name[len(prefix):])
    missing = REQUIRED - observed
    if missing:
        raise SystemExit(f"Missing infrastructure tests: {', '.join(sorted(missing))}")
    print(f"Verified {len(cases)} pytest results including all required infrastructure checks")


if __name__ == "__main__":
    check(sys.argv[1])
