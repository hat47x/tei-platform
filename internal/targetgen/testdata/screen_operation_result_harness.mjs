// Test-only Node harness for the generated screen's pure result classification.
// It loads the script embedded in screenHTML and returns the classified views.
import { readFileSync } from "node:fs";
import vm from "node:vm";

const scriptPath = process.argv[2];
const input = readFileSync(0, "utf8");
const cases = JSON.parse(input);

// Only the pure functions are exercised. No DOM or network is provided.
const context = vm.createContext({});
vm.runInContext(readFileSync(scriptPath, "utf8"), context, { filename: scriptPath });

const out = cases.map((item) => context.screenOperationClassify(item.answer, item.rereadFailed));
process.stdout.write(JSON.stringify(out));
