#!/usr/bin/env python3
"""scripts/mcp/task-source-server.py — a server of tools that answers with tasks.

The server is the example of the source of the work: it is reached
through the protocol of the tools, it answers with the tasks of the
contract of the task, and the machine writes them down.

The server is small on purpose: the protocol is a handshake, a list of
the tools and a call of one of them. Everything above that — the tracker
of the issues, the tracker of the work — is the same protocol with
another program behind it.

The answer of the tool is a list of tasks:

    [
      {"id": "T-101", "title": "...", "priority": 10,
       "description": "...", "acceptance": ["..."],
       "labels": ["..."], "owner": "..."}
    ]
"""

from __future__ import annotations

import json
import sys

PROTOCOL_VERSION = "2024-11-05"

# The tasks of the example source.
#
# The source answers with what it has; a real tracker answers with the
# issues of the project. The shape is the same.
TASKS = [
    {
        "id": "T-101",
        "title": "The task of the example source",
        "description": "The example source shows how a source of the work answers.",
        "priority": 10,
        "acceptance": ["The answer of the source fits the contract of the task"],
        "labels": ["example"],
        "owner": "the example source",
    },
    {
        "id": "T-102",
        "title": "The second task of the example source",
        "priority": 20,
        "acceptance": ["The tasks of the source do not overwrite the tasks of the person"],
        "labels": ["example"],
    },
]

TOOLS = [
    {
        "name": "list-tasks",
        "description": "The tasks of the source, in the shape of the contract of the task.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "project": {"type": "string", "description": "The project to ask about."}
            },
        },
    }
]


def send(message: dict) -> None:
    sys.stdout.write(json.dumps(message) + "\n")
    sys.stdout.flush()


def answer(request: dict) -> None:
    """Answer one request of the machine."""
    method = request.get("method", "")
    request_id = request.get("id")

    if method == "initialize":
        send({
            "jsonrpc": "2.0",
            "id": request_id,
            "result": {
                "protocolVersion": PROTOCOL_VERSION,
                "capabilities": {"tools": {}},
                "serverInfo": {"name": "aipdlc-task-source", "version": "1.0.0"},
            },
        })
        return

    if method == "tools/list":
        send({"jsonrpc": "2.0", "id": request_id, "result": {"tools": TOOLS}})
        return

    if method == "tools/call":
        name = (request.get("params") or {}).get("name", "")
        if name != "list-tasks":
            send({
                "jsonrpc": "2.0",
                "id": request_id,
                "error": {"code": -32601, "message": f"there is no tool {name}"},
            })
            return
        send({
            "jsonrpc": "2.0",
            "id": request_id,
            "result": {"content": [{"type": "text", "text": json.dumps(TASKS)}]},
        })
        return

    if request_id is None:
        # The machine told the server that the hello is over.
        return

    send({
        "jsonrpc": "2.0",
        "id": request_id,
        "error": {"code": -32601, "message": f"there is no method {method}"},
    })


def main() -> int:
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            request = json.loads(line)
        except json.JSONDecodeError:
            continue
        answer(request)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
