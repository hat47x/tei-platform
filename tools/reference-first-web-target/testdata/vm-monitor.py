"""Private QMP channel for this test's disposable VM."""
import json
import os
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
    # Snapshot I/O for thirteen guests can outlast the ordinary monitor
    # timeout. A lost response is terminal. Never issue the command twice.
    if os.getenv("TEI_WATERMARK_VM") == "1":
        sock.settimeout(240)
    try:
        reply = execute("human-monitor-command", **{"command-line": action + " " + tag})
    except socket.timeout:
        sys.exit(124)
    if reply:
        raise RuntimeError("snapshot command failed")
    sock.settimeout(90)
    if not execute("query-status")["running"]:
        raise RuntimeError("guest not running")
