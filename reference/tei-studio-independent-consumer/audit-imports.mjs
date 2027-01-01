// Narrow, fail-closed import-graph audit for this independent JavaScript consumer.
// Not a full parser or an authority/sandbox check; repeat on actual shared modules.
import { readFileSync, realpathSync, existsSync } from 'node:fs';
import { extname, dirname, resolve, relative, isAbsolute } from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildSync } from 'esbuild';

const forbidden = [
  /(^|[/@])tei(?:-platform)?(?:\/|$)/i,
  /(?:^|\/)internal\/(?:operations|desktophost|servicehost)(?:\/|$)/i,
  /(?:^|\/)(?:workspace|acceptance|semantic-subject)(?:\/|$)/i,
  // The Workbench owns what a Source or a Rule means; a shared part must not (#6687).
  /(?:^|\/)tei-studio-workbench(?:\/|$)/i,
];
const importPattern = /\b(?:import|export)\s+(?:[^'"`\n]*?\s+from\s*)?['"]([^'"\n]+)['"]|\bimport\s*\(\s*['"]([^'"\n]+)['"]\s*\)/g;
const extensions = ['', '.mjs', '.js', '.ts', '.mts', '/index.mjs', '/index.js'];
const loaders = { '.ts': 'ts', '.mts': 'ts', '.json': 'json', '.css': 'css' };
// Type-only statements are erased before esbuild lists them; the dependency on a meaning stays.
const typeKeyword = /\b(import)(\s+)type(?=\s*[{*]|\s+[\w$]+\s*(?:,|from\b))|\b(export)(\s+)type(?=\s*(?:\{[^}]*\}|\*(?:\s+as\s+[\w$]+)?)\s*from\b)/g;

// esbuild parses the module, so layout, minifying, comments and joined strings do
// not hide an import. The pattern stays for `import('x').T` in a type position.
function specifiersOf(source, path) {
  const result = buildSync({
    stdin: { contents: source.replace(typeKeyword, '$1$2$3$4'), loader: loaders[extname(path)] ?? 'js', sourcefile: path },
    bundle: true, write: false, metafile: true, external: ['*'], format: 'esm', minify: true, logLevel: 'silent',
    tsconfigRaw: { compilerOptions: { verbatimModuleSyntax: true } },
  });
  const listed = Object.values(result.metafile.inputs).flatMap(input => input.imports.map(item => item.path));
  for (const match of source.matchAll(importPattern)) listed.push(match[1] ?? match[2]);
  const output = result.outputFiles[0].text;
  return { specifiers: new Set(listed), computed: /\bimport\((?!")/.test(output) };
}

export function auditImportGraph(entryFiles, root) {
  const rootPath = realpathSync(root);
  const visited = new Set();
  const errors = [];
  const visit = path => {
    let physical;
    try { physical = realpathSync(path); }
    catch { errors.push(`unresolved import: ${path}`); return; }
    if (relative(rootPath, physical).startsWith('..') || isAbsolute(relative(rootPath, physical))) {
      errors.push(`module outside repository: ${physical}`);
      return;
    }
    if (visited.has(physical)) return;
    visited.add(physical);
    const source = readFileSync(physical, 'utf8');
    let found;
    try { found = specifiersOf(source, physical); }
    catch (error) {
      errors.push(`unreadable module: ${physical}: ${error.errors?.[0]?.text ?? error.message}`);
      return;
    }
    if (found.computed) errors.push(`computed dynamic import: ${physical}`);
    // The name written and the file it reaches are both held to the same list.
    const inRepository = relative(rootPath, physical).replaceAll('\\', '/');
    if (forbidden.some(re => re.test(inRepository))) errors.push(`TEI-specific dependency: ${inRepository}`);
    for (const specifier of found.specifiers) {
      if (forbidden.some(re => re.test(specifier))) {
        errors.push(`TEI-specific dependency: ${physical} imports ${specifier}`);
      }
      if (!specifier.startsWith('.')) continue;
      const base = resolve(dirname(physical), specifier);
      const dest = extensions.map(ext => base + ext).find(candidate => existsSync(candidate));
      if (!dest) errors.push(`unresolved relative import: ${physical} imports ${specifier}`);
      else visit(dest);
    }
  };
  for (const file of entryFiles) visit(resolve(rootPath, file));
  return { inspected: [...visited].map(p => relative(rootPath, p)).sort(), errors };
}

if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const root = resolve(fileURLToPath(new URL('.', import.meta.url)), '../../');
  const files = process.argv.slice(2);
  if (!files.length) throw new Error('Provide at least one entry module');
  const result = auditImportGraph(files.map(file => `reference/tei-studio-independent-consumer/${file}`), root);
  for (const file of result.inspected) console.log(`INSPECTED ${file}`);
  for (const error of result.errors) console.error(`FAIL ${error}`);
  if (result.errors.length) process.exitCode = 1;
  else console.log('PASS static import graph: no TEI-specific dependency found in inspected files (not a transitive bundler proof)');
}
