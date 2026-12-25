// Test-only Node harness for the generated screen's HTTP-answer boundary.
// It runs the production answer parser first, then the production classifier.
import { readFileSync } from "node:fs";
import vm from "node:vm";

const scriptPath = process.argv[2];
const cases = JSON.parse(readFileSync(0, "utf8"));

const context = vm.createContext({});
vm.runInContext(readFileSync(scriptPath, "utf8"), context, { filename: scriptPath });

const out = cases.map((item) => {
  const answer = context.screenOperationAnswerFromText(item.body, item.httpOK);
  return context.screenOperationClassify(answer, item.rereadFailed === true);
});
process.stdout.write(JSON.stringify(out));
