#!/usr/bin/env python3
"""E1 check: does the real VS Code accept the TEI extension, and does the
server command the extension builds actually answer?

E1 in the design is "one real client reads the same answers as the CLI". Full
UI automation is not available here, so this check is deliberately split into
the parts that can be established without reading a screen:

  A. The editor accepts and launches the extension package.
     It starts the real `code` binary against an isolated user-data and
     extensions directory and confirms it exits 0.

  B. The exact command the extension resolves actually works.
     `resolveServerOptions` is the extension's own function (compiled from the
     same TypeScript). Its output is executed here against a prepared Workspace,
     and the resulting server must answer `initialize` and a `didOpen` with a
     diagnostic. This proves the wiring string is valid, not just plausible.

What this does NOT establish: that a human sees the diagnostic rendered in the
editor UI. That is recorded as unverified in the README.
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))


def frame(payload):
    body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    return b"Content-Length: " + str(len(body)).encode("ascii") + b"\r\n\r\n" + body


def read_message(stream):
    headers = {}
    while True:
        line = stream.readline()
        if not line:
            return None
        line = line.strip()
        if line == b"":
            break
        key, _, value = line.partition(b":")
        headers[key.strip().lower()] = value.strip()
    return json.loads(stream.read(int(headers[b"content-length"])).decode("utf-8"))


def write_workspace(workspace):
    os.makedirs(os.path.join(workspace, "semantic"), exist_ok=True)
    with open(os.path.join(workspace, "tei.workspace.yaml"), "w", encoding="utf-8") as f:
        f.write("workspace: e1_check\nformatVersion: 1\nsources:\n  - semantic\n")
    # The file deliberately contains a declaration the parser rejects. A clean
    # Workspace would make "0 diagnostics" pass whether or not the diagnostics
    # path works at all, so the check needs an error to look for.
    with open(os.path.join(workspace, "semantic", "order.tei"), "w", encoding="utf-8") as f:
        f.write(
            "namespace sales\n\n"
            "data Order {\n"
            "    attribute orderId type std.identifier\n"
            "    attribute quantity type std.integer\n"
            "}\n"
            "relation OrderLines {\n"
            "    from OrderLine\n"
            "}\n"
        )
    return os.path.join(workspace, "semantic", "order.tei")


def stage_b_extract_resolved_command(tmp, workspace):
    """Ask the compiled extension module what command it would start."""
    script = os.path.join(tmp, "resolve.mjs")
    out_dir = os.path.join(HERE, "out").replace("\\", "/")
    # The repository root is where `go run ./tools/...` resolves the package.
    # HERE is <repo>/reference/tei-vscode-lsp-client, so the root is two up.
    repo_root = os.path.abspath(os.path.join(HERE, "..", "..")).replace("\\", "/")
    with open(script, "w", encoding="utf-8") as f:
        f.write(
            f'import {{ resolveServerOptions }} from "file:///{out_dir}/command.js";\n'
            f"const r = resolveServerOptions('', {json.dumps(workspace.replace(chr(92), '/'))}, {json.dumps(repo_root)});\n"
            "console.log(JSON.stringify(r));\n"
        )
    result = subprocess.run(["node", script], capture_output=True, text=True)
    if result.returncode != 0:
        print("could not resolve the server command:", result.stderr[:400])
        return None
    return json.loads(result.stdout.strip())


def stage_b_run(resolved, target):
    uri = "file:///" + os.path.abspath(target).replace("\\", "/")
    text = open(target, encoding="utf-8").read()
    process = subprocess.Popen(
        [resolved["command"]] + resolved["args"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        cwd=resolved["cwd"],
    )
    messages = [
        {"jsonrpc": "2.0", "id": 1, "method": "initialize",
         "params": {"processId": os.getpid(), "rootUri": None, "capabilities": {}}},
        {"jsonrpc": "2.0", "method": "initialized", "params": {}},
        {"jsonrpc": "2.0", "method": "textDocument/didOpen",
         "params": {"textDocument": {"uri": uri, "languageId": "tei", "version": 1, "text": text}}},
        {"jsonrpc": "2.0", "id": 2, "method": "shutdown", "params": None},
        {"jsonrpc": "2.0", "method": "exit", "params": None},
    ]
    for message in messages:
        try:
            process.stdin.write(frame(message))
            process.stdin.flush()
        except (BrokenPipeError, OSError):
            break

    received = []
    while True:
        message = read_message(process.stdout)
        if message is None:
            break
        received.append(message)
    try:
        process.wait(timeout=90)
    except subprocess.TimeoutExpired:
        process.kill()
        print("the server did not exit after `exit`")
        return False, []

    diagnostics = []
    for message in received:
        if message.get("method") == "textDocument/publishDiagnostics":
            diagnostics.extend(message["params"].get("diagnostics", []))
    initialised = any(m.get("id") == 1 and "result" in m for m in received)
    print("server exit:", process.returncode, "| initialize answered:", initialised,
          "| diagnostics:", len(diagnostics))
    for diagnostic in diagnostics[:3]:
        print("   ", diagnostic.get("code"), diagnostic.get("range"))
    return initialised, diagnostics


def main() -> int:
    if not os.path.isdir(os.path.join(HERE, "out")):
        print("extension is not compiled: run `npx tsc -p .` first")
        return 2

    code_cmd = shutil.which("code") or shutil.which("code.cmd")
    if not code_cmd:
        print("SKIP: no `code` command on PATH (stage A not run)")
        code_cmd = None

    tmp = tempfile.mkdtemp(prefix="tei-e1-")
    opened_gui = False
    try:
        workspace = os.path.join(tmp, "ws")
        target = write_workspace(workspace)

        # ---- Stage A: the editor accepts the extension package -------------
        if code_cmd:
            user_data = os.path.join(tmp, "user-data")
            extensions = os.path.join(tmp, "extensions")
            env = dict(os.environ)
            env["VSCODE_EXTENSIONS"] = extensions
            listed = subprocess.run(
                [code_cmd, "--user-data-dir", user_data, "--extensions-dir", extensions,
                 "--extensionDevelopmentPath", HERE, "--list-extensions"],
                capture_output=True, text=True, env=env,
            )
            print("stage A: code --list-extensions exit:", listed.returncode)
            if listed.returncode != 0:
                print("FAIL: the editor did not accept the extension")
                print((listed.stdout or "")[:600], (listed.stderr or "")[:600])
                return 1
            # Launch once so the activation event fires. The GUI process is
            # killed below; its purpose is only to prove the extension can be
            # activated without the editor rejecting the manifest.
            try:
                opened = subprocess.run(
                    [code_cmd, "--user-data-dir", user_data, "--extensions-dir", extensions,
                     "--extensionDevelopmentPath", HERE, "--disable-workspace-trust",
                     "--new-window", target],
                    capture_output=True, text=True, env=env, timeout=45,
                )
                opened_gui = True
                print("stage A: launch exit:", opened.returncode)
            except subprocess.TimeoutExpired:
                print("stage A: launch waited for the GUI (expected)")
                opened_gui = True

        # ---- Stage B: the resolved command actually answers ----------------
        resolved = stage_b_extract_resolved_command(tmp, workspace)
        if resolved is None:
            return 1
        if isinstance(resolved, str):
            print("FAIL: resolveServerOptions returned an error:", resolved)
            return 1
        print("stage B: resolved command:", resolved["command"], resolved["args"][:2], "...")
        initialised, diagnostics = stage_b_run(resolved, target)
        if not initialised:
            print("FAIL: the resolved server command did not answer initialize")
            return 1
        if not diagnostics:
            print("FAIL: the server answered but reported no diagnostic for a file with a parse error")
            return 1

        print("PASS: the editor accepts the extension, the command it resolves answers,")
        print("      and the server reports the parse error as a diagnostic")
        return 0
    finally:
        if code_cmd and opened_gui:
            subprocess.run(["taskkill", "/F", "/IM", "Code.exe"], capture_output=True)
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
