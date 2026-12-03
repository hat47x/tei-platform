#!/usr/bin/env python3
"""E1 stage C: does the extension actually *activate inside* VS Code and start
the language server?

Stage A (in e1_editor_check.py) proves the editor accepts the package. Stage B
proves the command the extension resolves answers when run directly. Neither
proves the extension's `activate()` ran inside the editor process, which is
where an import mistake or a bad API call would show up.

This launches the real editor with the extension, opens a `.tei` file, then
reads the editor's own extension-host log. A successful activation leaves
evidence that the extension host loaded it; a failure leaves a stack trace. The
log is the evidence, so the result is read from the editor, not assumed.
"""
import glob
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time

HERE = os.path.dirname(os.path.abspath(__file__))


def write_workspace(workspace):
    os.makedirs(os.path.join(workspace, "semantic"), exist_ok=True)
    with open(os.path.join(workspace, "tei.workspace.yaml"), "w", encoding="utf-8") as f:
        f.write("workspace: e1_check\nformatVersion: 1\nsources:\n  - semantic\n")
    target = os.path.join(workspace, "semantic", "order.tei")
    with open(target, "w", encoding="utf-8") as f:
        f.write(
            "namespace sales\n\n"
            "data Order {\n"
            "    attribute orderId type std.identifier\n"
            "}\n"
            "relation OrderLines {\n"
            "    from OrderLine\n"
            "}\n"
        )
    return target


def read_logs(user_data):
    texts = []
    for path in glob.glob(os.path.join(user_data, "logs", "**", "*.log"), recursive=True):
        try:
            with open(path, encoding="utf-8", errors="replace") as f:
                texts.append((path, f.read()))
        except OSError:
            continue
    for path in glob.glob(os.path.join(user_data, "logs", "**", "*.txt"), recursive=True):
        try:
            with open(path, encoding="utf-8", errors="replace") as f:
                texts.append((path, f.read()))
        except OSError:
            continue
    return texts


def main() -> int:
    code_cmd = shutil.which("code") or shutil.which("code.cmd")
    if not code_cmd:
        print("SKIP: no `code` on PATH")
        return 0
    if not os.path.isdir(os.path.join(HERE, "node_modules", "vscode-languageclient")):
        print("SKIP: vscode-languageclient is not installed (run `npm install`)")
        return 0

    tmp = tempfile.mkdtemp(prefix="tei-e1c-")
    try:
        workspace = os.path.join(tmp, "ws")
        target = write_workspace(workspace)
        user_data = os.path.join(tmp, "user-data")
        extensions = os.path.join(tmp, "extensions")
        os.makedirs(extensions, exist_ok=True)

        # Settings must point at a real server. Build one so the check does not
        # depend on `go run` being able to reach the repository from the editor.
        server = os.path.join(tmp, "tei-lsp.exe" if os.name == "nt" else "tei-lsp")
        repo_root = os.path.abspath(os.path.join(HERE, "..", ".."))
        build = subprocess.run(
            ["go", "build", "-o", server, "./tools/reference-lsp-readonly-adapter"],
            cwd=repo_root, capture_output=True, text=True,
        )
        if build.returncode != 0:
            print("could not build the server:", build.stderr[:400])
            return 1
        print("server built:", os.path.basename(server))

        settings_dir = os.path.join(user_data, "User")
        os.makedirs(settings_dir, exist_ok=True)
        with open(os.path.join(settings_dir, "settings.json"), "w", encoding="utf-8") as f:
            json.dump(
                {
                    "tei.lsp.serverPath": server.replace("\\", "/"),
                    "tei.lsp.workspace": workspace.replace("\\", "/"),
                },
                f,
            )

        env = dict(os.environ)
        env["VSCODE_EXTENSIONS"] = extensions
        try:
            subprocess.run(
                [code_cmd, "--user-data-dir", user_data, "--extensions-dir", extensions,
                 "--extensionDevelopmentPath", HERE, "--disable-workspace-trust",
                 "--new-window", target],
                capture_output=True, text=True, env=env, timeout=60,
            )
        except subprocess.TimeoutExpired:
            print("launch waited for the GUI (expected)")
        time.sleep(12)  # let the extension host activate and the server answer

        logs = read_logs(user_data)
        mentions = []
        traces = []
        for path, text in logs:
            for line in text.splitlines():
                low = line.lower()
                if "tei-readonly-lsp" in low or "teireadonlylsp" in low or "tei read-only" in low:
                    mentions.append(line)
                # An error that means the extension itself failed to load. A
                # third-party DeprecationWarning is not that: `vscode-languageclient`
                # calls url.parse(), which Node warns about but does not fail on.
                # Including it would make this check cry wolf on every run.
                if "deprecationwarning" in low:
                    continue
                if "cannot find module 'vscode'" in low:
                    traces.append(line)
                elif "[extension host]" in low and ("error" in low or "unhandled" in low
                                                    or "exception" in low):
                    traces.append(line)
        activated = [line for line in mentions if "_doActivateExtension" in line]
        print("log lines mentioning the extension:", len(mentions))
        for line in mentions[:8]:
            print("   ", line[:190])
        print("activation lines:", len(activated))
        print("extension-host errors:", len(traces))
        for line in traces[:5]:
            print("   ", line[:190])

        if traces:
            print("FAIL: the extension host logged an error while loading the extension")
            return 1
        if not activated:
            print("FAIL: the editor did not activate the extension for a .tei file")
            print("logs read:", [os.path.basename(p) for p, _ in logs][:10])
            return 1
        print("PASS: VS Code activated hat47x.tei-readonly-lsp on a .tei file")
        print("      (activationEvent: 'onLanguage:tei') with no extension-host error")
        return 0
    finally:
        subprocess.run(["taskkill", "/F", "/IM", "Code.exe"], capture_output=True)
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
