"""Private QMP channel for this test's disposable VM."""
import json
import socket
import sys

directory, action, *tags = sys.argv[1:]
if tags not in ([],["before"],["latest"]):
    raise ValueError("unexpected image")
tag = tags[0] if tags else "before"
if action not in ("savevm", "loadvm", "quit"):
    raise ValueError("unexpected action")
with socket.socket(socket.AF_UNIX) as sock:
    sock.settimeout(90)
    sock.connect(directory + "/qmp")
    stream = sock.makefile("rb")
    if "QMP" not in json.loads(stream.readline()):
        raise RuntimeError("missing QMP greeting")

    def execute(name, **args):
        sock.sendall(json.dumps(dict(execute=name, arguments=args)).encode() + b"\n")
        while True:
            answer = json.loads(stream.readline())
            if "event" not in answer:
                return answer["return"]

    execute("qmp_capabilities")
    if action == "quit":
        execute("quit")
        sys.exit(0)
    if execute("human-monitor-command", **{"command-line": action + " " + tag}):
        raise RuntimeError("snapshot command failed")
    if not execute("query-status")["running"]:
        raise RuntimeError("guest not running")
