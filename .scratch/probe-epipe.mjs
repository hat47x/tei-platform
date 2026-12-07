// Characterize the failure with explicit capture.
import { spawn } from "node:child_process";

const child = spawn(
  "pwsh",
  ["-NoProfile", "-Command",
   "node tools/dsh-session-evidence/inventory-sessions.mjs --cwd D:\\GIT\\hat47x | Select-Object -First 5"],
  { cwd: "D:/GIT/hat47x/tei-platform" },
);

let out = "", err = "";
child.stdout.on("data", (d) => { out += d; });
child.stderr.on("data", (d) => { err += d; });
child.on("close", (code, signal) => {
  console.log("close: code=%s signal=%s", code, signal);
  console.log("=== stdout ===");
  console.log(out);
  console.log("=== stderr ===");
  console.log(err);
});
