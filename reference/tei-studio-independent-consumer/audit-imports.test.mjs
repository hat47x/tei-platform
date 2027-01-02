import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { auditImportGraph, forbiddenDependency } from './audit-imports.mjs';
import { buildSync } from 'esbuild';
import { availability } from './check-components.mjs';

const repoRoot = resolve(fileURLToPath(new URL('.', import.meta.url)), '../../');

test('sample imports contain no TEI-specific modules', () => {
  const result = auditImportGraph(['reference/tei-studio-independent-consumer/main.mjs'], repoRoot);
  assert.deepEqual(result.errors, []);
  assert.equal(result.inspected.length, 2);
});

test('scanner detects transitive TEI dependency, missing import, and computed dynamic import', () => {
  const root = mkdtempSync(join(tmpdir(), 'tei-independent-audit-'));
  try {
    mkdirSync(join(root, 'demo'));
    writeFileSync(join(root, 'demo', 'entry.mjs'), "import './shared.mjs';\n");
    writeFileSync(join(root, 'demo', 'shared.mjs'), "import '@tei/internal/operations';\n");
    const rejected = auditImportGraph(['demo/entry.mjs'], root);
    assert.ok(rejected.errors.some(value => value.includes('TEI-specific dependency')));
    writeFileSync(join(root, 'demo', 'shared.mjs'), "import './missing.mjs';\nimport(variable);\n");
    const unresolved = auditImportGraph(['demo/entry.mjs'], root);
    assert.ok(unresolved.errors.some(value => value.includes('unresolved relative import')));
    assert.ok(unresolved.errors.some(value => value.includes('computed dynamic import')));
  } finally { rmSync(root, { recursive: true, force: true }); }
});

test('a shared part importing the Workbench is rejected', () => {
  const root = mkdtempSync(join(tmpdir(), 'tei-independent-audit-'));
  try {
    for (const dir of ['graph', 'tei-studio-workbench']) mkdirSync(join(root, dir));
    writeFileSync(join(root, 'graph', 'graph.ts'), "import '../tei-studio-workbench/source-save.ts';\n");
    writeFileSync(join(root, 'tei-studio-workbench', 'source-save.ts'), 'export {};\n');
    const { errors } = auditImportGraph(['graph/graph.ts'], root);
    // One for the name written, one for the file it reaches.
    assert.equal(errors.length, 2);
    for (const error of errors) assert.match(error, /TEI-specific dependency/);
  } finally { rmSync(root, { recursive: true, force: true }); }
});

test('layout, minifying and comments do not hide an import, and a comment is not one', () => {
  const root = mkdtempSync(join(tmpdir(), 'tei-independent-audit-'));
  try {
    for (const dir of ['graph', 'tei-studio-workbench', 'shared']) mkdirSync(join(root, dir));
    writeFileSync(join(root, 'tei-studio-workbench', 'a.ts'), 'export const x = 1;\nexport type A = string;\n');
    writeFileSync(join(root, 'shared', 'ok.ts'), 'export const x = 1;\n');
    const audit = source => {
      writeFileSync(join(root, 'graph', 'graph.ts'), source);
      return auditImportGraph(['graph/graph.ts'], root);
    };
    const to = "'../tei-studio-workbench/a.ts'";
    for (const source of [
      `import{x}from${to};x();`, `export{x}from${to};`, `import${to};`, `import {\n x,\n} from ${to};`,
      `import type {\n A,\n} from ${to};`, `export type { A } from ${to};`, `const m = import/*gap*/(${to});`,
      `let a: import(${to}).A;`, `import/*gap*/type { A } from ${to};`, `export/*gap*/type { A } from ${to};`,
      `type A = import/*gap*/(${to}).A; export type { A };`, `const m = require(${to});`,
    ]) assert.ok(audit(source).errors.some(e => e.includes('TEI-specific dependency')), source);
    // Not resolvable here, so refused rather than passed: a computed name, broken syntax, an alias.
    for (const source of ['const m = import(name);', `const m = import('../shared/ok.ts' + '/x');`, 'import {',
      "import { x } from '@local/workbench';"])
      assert.notDeepEqual(audit(source).errors, [], source);
    const ok = audit(`// import ${to}\nconst text = "import ${to}";\nimport {\n x,\n} from '../shared/ok.ts';\nimport 'node:fs';\nx();\n`);
    assert.deepEqual(ok.errors, []);
    assert.equal(ok.inspected.length, 2);
  } finally { rmSync(root, { recursive: true, force: true }); }
});

test('declared bare name does not hide a local TypeScript alias', () => {
  const root = mkdtempSync(join(tmpdir(), 'tei-independent-audit-'));
  const outside = mkdtempSync(join(tmpdir(), 'tei-independent-external-'));
  try {
    for (const dir of ['graph', 'tei-studio-workbench', 'shared', 'node_modules/@codemirror/view'])
      mkdirSync(join(root, dir), { recursive: true });
    writeFileSync(join(root, 'tei-studio-workbench', 'a.ts'), 'export const x = 1; export type A = string;');
    writeFileSync(join(root, 'shared', 'bridge.ts'), "export { x } from '@codemirror/view';");
    writeFileSync(join(root, 'node_modules/@codemirror/view/package.json'), JSON.stringify({ name: '@codemirror/view', type: 'module', exports: { '.': { types: './index.d.ts', default: './index.js' } } }));
    writeFileSync(join(root, 'node_modules/@codemirror/view/index.js'), 'export const x = 1;');
    writeFileSync(join(root, 'node_modules/@codemirror/view/index.d.ts'), 'export declare const x: number; export type A = string;');
    const config = join(root, 'tsconfig.json');
    const entry = join(root, 'graph/graph.ts');
    const alias = { compilerOptions: { baseUrl: '.', paths: { '@codemirror/view': ['./tei-studio-workbench/a.ts'] } } };
    writeFileSync(config, JSON.stringify(alias));
    for (const [source, runtime] of [
      ["import { x } from '@codemirror/view'; console.log(x);", true],
      ["import type { A } from '@codemirror/view'; export type B = A;", false],
      ["import { x } from '../shared/bridge.ts'; console.log(x);", true],
    ]) {
      writeFileSync(entry, source);
      const result = auditImportGraph(['graph/graph.ts'], root);
      assert.ok(result.errors.some(e => e.includes('TEI-specific dependency')), source);
      assert.ok(result.inspected.some(forbiddenDependency), source);
      // Type-only dependencies are deliberately absent from the actual runtime bundle.
      const bundle = buildSync({ absWorkingDir: root, entryPoints: [entry], bundle: true, format: 'esm', write: false, metafile: true });
      assert.equal(Object.keys(bundle.metafile.inputs).some(forbiddenDependency), runtime, source);
    }
    // The nearest tsconfig may inherit paths from a parent. The same
    // declared package spelling still resolves to local forbidden Source.
    writeFileSync(join(root, 'graph/tsconfig.json'), JSON.stringify({ extends: '../tsconfig.json' }));
    writeFileSync(entry, "import type { A } from '@codemirror/view'; export type B = A;");
    assert.ok(auditImportGraph(['graph/graph.ts'], root).errors.some(e => e.includes('TEI-specific dependency')));
    // Conversely a nearer config decides its own paths; do not inherit a
    // repository-root alias when the nearer configuration has not extended it.
    writeFileSync(join(root, 'graph/tsconfig.json'), JSON.stringify({ compilerOptions: { baseUrl: '.' } }));
    assert.deepEqual(auditImportGraph(['graph/graph.ts'], root).errors, []);
    rmSync(join(root, 'graph/tsconfig.json'));
    writeFileSync(config, JSON.stringify({ compilerOptions: { baseUrl: '.' } }));
    writeFileSync(entry, "import { x } from '@codemirror/view'; console.log(x);");
    assert.deepEqual(auditImportGraph(['graph/graph.ts'], root).errors, []);
    const bundle = buildSync({ absWorkingDir: root, entryPoints: [entry], bundle: true, format: 'esm', write: false, metafile: true });
    assert.equal(Object.keys(bundle.metafile.inputs).some(forbiddenDependency), false);
    assert.ok(Object.keys(bundle.metafile.inputs).some(path => path.includes('node_modules/@codemirror/view')));
    writeFileSync(entry, "import type { A } from '@codemirror/view'; export type B = A;");
    assert.deepEqual(auditImportGraph(['graph/graph.ts'], root).errors, []);
    const typeBundle = buildSync({ absWorkingDir: root, entryPoints: [entry], bundle: true, format: 'esm', write: false, metafile: true });
    assert.equal(Object.keys(typeBundle.metafile.inputs).some(forbiddenDependency), false);
    // Resolving the spelling to a non-package file beyond the repository
    // does not grant an external-package exception.
    writeFileSync(join(outside, 'a.ts'), 'export type A = string;');
    writeFileSync(config, JSON.stringify({ compilerOptions: { baseUrl: '.', paths: { '@codemirror/view': [join(outside, 'a.ts')] } } }));
    assert.ok(auditImportGraph(['graph/graph.ts'], root).errors.some(e => e.includes('module outside repository')));
  } finally {
    rmSync(root, { recursive: true, force: true });
    rmSync(outside, { recursive: true, force: true });
  }
});

test('missing shared components do not count as integrated', () => {
  const status = availability([]);
  assert.equal(status.found.length, 0);
  assert.equal(status.missing.length, 3);
  assert.equal(status.reusable, false);
});

test('Windows drive-letter file URLs convert to native paths (not URL pathnames)', () => {
  const location = new URL('file:///C:/snapshot/reference/tei-studio-independent-consumer/');
  assert.equal(
    fileURLToPath(location, { windows: true }),
    'C:\\snapshot\\reference\\tei-studio-independent-consumer\\',
  );
  assert.notEqual(fileURLToPath(location, { windows: true }), location.pathname);
});

test('component availability CLI explicitly reports BLOCKED with exit code 2', () => {
  const script = fileURLToPath(new URL('./check-components.mjs', import.meta.url));
  const result = spawnSync(process.execPath, [script], { encoding: 'utf8' });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 2, result.stderr || result.stdout);
  assert.match(result.stdout, /BLOCKED editor: path not specified/);
  assert.match(result.stdout, /BLOCKED graph: path not specified/);
});

test('import audit CLI resolves its checkout root and exits successfully', () => {
  const script = fileURLToPath(new URL('./audit-imports.mjs', import.meta.url));
  const result = spawnSync(process.execPath, [script, 'main.mjs', 'notes.mjs'], { encoding: 'utf8' });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.match(result.stdout, /PASS static import graph/);
});
