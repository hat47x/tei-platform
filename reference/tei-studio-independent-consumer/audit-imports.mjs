// Narrow, fail-closed import-graph audit for this independent JavaScript consumer.
// Not a full parser or an authority/sandbox check; repeat on actual shared modules.
import { readFileSync, realpathSync, existsSync } from 'node:fs';
import { extname, dirname, resolve, relative, isAbsolute } from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

const forbidden = [
  /(^|[/@])tei(?:-platform)?(?:\/|$)/i,
  /(?:^|\/)internal\/(?:operations|desktophost|servicehost)(?:\/|$)/i,
  /(?:^|\/)(?:workspace|acceptance|semantic-subject)(?:\/|$)/i,
  // The Workbench owns what a Source or a Rule means; a shared part must not (#6687).
  /(?:^|\/)tei-studio-workbench(?:\/|$)/i,
];
// The static graph and actual bundle provenance use one forbidden-path predicate.
export function forbiddenDependency(path) {
  return forbidden.some(re => re.test(path.replaceAll('\\', '/')));
}
const extensions = ['', '.mjs', '.js', '.ts', '.mts', '/index.mjs', '/index.js'];
const kinds = { '.ts': ts.ScriptKind.TS, '.mts': ts.ScriptKind.TS, '.tsx': ts.ScriptKind.TSX };
// A bare name is a dependency the consumer declares, or a Node builtin. Anything
// else may be an alias that a bundler maps to a file this audit never sees.
const manifest = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf8'));
const declared = Object.keys({ ...manifest.dependencies, ...manifest.devDependencies });
const isDeclared = name => name.startsWith('node:') || declared.some(dep => name === dep || name.startsWith(`${dep}/`));

// The TypeScript parser reads every form of import, type-only ones included, and
// does not take a comment or a string for one.
function specifiersOf(source, path) {
  const file = ts.createSourceFile(path, source, ts.ScriptTarget.Latest, true, kinds[extname(path)] ?? ts.ScriptKind.JS);
  if (file.parseDiagnostics.length) throw new Error(ts.flattenDiagnosticMessageText(file.parseDiagnostics[0].messageText, ' '));
  const specifiers = new Set(file.referencedFiles.map(reference => `./${reference.fileName}`));
  let computed = false;
  const take = node => {
    if (node && ts.isStringLiteralLike(node)) specifiers.add(node.text);
    else computed = true;
  };
  const walk = node => {
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier) take(node.moduleSpecifier);
    else if (ts.isExternalModuleReference(node)) take(node.expression);
    else if (ts.isImportTypeNode(node)) take(node.argument.literal);
    else if (ts.isCallExpression(node) && (node.expression.kind === ts.SyntaxKind.ImportKeyword ||
        (ts.isIdentifier(node.expression) && node.expression.text === 'require'))) take(node.arguments[0]);
    ts.forEachChild(node, walk);
  };
  walk(file);
  return { specifiers, computed };
}

export function auditImportGraph(entryFiles, root) {
  const rootPath = realpathSync(root);
  const visited = new Set();
  const configs = new Map();
  const errors = [];
  const configFor = path => {
    const file = ts.findConfigFile(dirname(path), candidate => {
      const inside = relative(rootPath, candidate);
      return !inside.startsWith('..') && !isAbsolute(inside) && existsSync(candidate);
    });
    if (!file) return {};
    if (!configs.has(file)) {
      const diagnostics = [];
      const parsed = ts.getParsedCommandLineOfConfigFile(file, {}, {
        ...ts.sys, onUnRecoverableConfigFileDiagnostic: diagnostic => diagnostics.push(diagnostic),
      });
      if (!parsed || diagnostics.length || parsed.errors.some(error => error.code !== 18003)) {
        errors.push(`unreadable module resolution config: ${file}`);
        configs.set(file, null);
      } else configs.set(file, parsed.options);
    }
    return configs.get(file);
  };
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
    try { found = /\.(json|css)$/.test(physical) ? { specifiers: [], computed: false } : specifiersOf(source, physical); }
    catch (error) {
      errors.push(`unreadable module: ${physical}: ${error.message}`);
      return;
    }
    if (found.computed) errors.push(`computed dynamic import: ${physical}`);
    // The name written and the file it reaches are both held to the same list.
    const inRepository = relative(rootPath, physical).replaceAll('\\', '/');
    if (forbiddenDependency(inRepository)) errors.push(`TEI-specific dependency: ${inRepository}`);
    for (const specifier of found.specifiers) {
      if (forbiddenDependency(specifier)) {
        errors.push(`TEI-specific dependency: ${physical} imports ${specifier}`);
      }
      if (!specifier.startsWith('.')) {
        if (!isDeclared(specifier)) {
          errors.push(`undeclared dependency: ${physical} imports ${specifier}`);
          continue;
        }
        if (specifier.startsWith('node:')) continue;
        // Even a declared package name can resolve to local Source through
        // tsconfig paths/baseUrl. Resolve it using the same TypeScript library
        // that enumerates type-only imports, and audit any local target.
        const options = configFor(physical);
        if (!options) continue; // configuration error already recorded
        if (options.paths || options.baseUrl) {
          const resolved = ts.resolveModuleName(specifier, physical, {
            moduleResolution: ts.ModuleResolutionKind.Bundler, ...options,
          }, ts.sys).resolvedModule;
          if (resolved) {
            let target;
            try { target = realpathSync(resolved.resolvedFileName); }
            catch { errors.push(`unresolved configured import: ${physical} imports ${specifier}`); continue; }
            // A package under node_modules is the declared external boundary.
            // A symlink to repository Source is not.
            if (!target.replaceAll('\\', '/').split('/').includes('node_modules')) visit(target);
            else if (forbiddenDependency(relative(rootPath, target))) errors.push(`TEI-specific dependency: ${physical} resolves ${specifier} to ${target}`);
          } else if (options.paths && Object.keys(options.paths).some(pattern => {
            // The resolver could not establish an applicable alias target.
            const star = pattern.indexOf('*');
            return star < 0 ? pattern === specifier : specifier.startsWith(pattern.slice(0, star)) && specifier.endsWith(pattern.slice(star + 1));
          })) {
            errors.push(`unresolved configured alias: ${physical} imports ${specifier}`);
          }
        }
        continue;
      }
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
