import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { composeUI } from './compose-ui.mjs';
import {
  connectWorkbenchSource, gitBlobSHA, inspectGeneratedAssets,
  inspectWorkbenchImports, inspectPinnedDependencies, pinnedWorkbenchRevision, WORKBENCH_PINS,
  WORKBENCH_HEAD, WORKBENCH_MAIN_BLOB,
  WORKBENCH_CURRENT_HEAD, WORKBENCH_CURRENT_MAIN_BLOB,
  WORKBENCH_MAIN_CONSUMER_HEAD, WORKBENCH_MAIN_CONSUMER_BLOB,
  WORKBENCH_PR1_HEAD, WORKBENCH_PR1_BLOB,
  WORKBENCH_NATIVE_HEAD, WORKBENCH_NATIVE_MAIN_BLOB,
  WORKBENCH_GENERATED_READER_HEAD, WORKBENCH_GENERATED_READER_MAIN_BLOB,
  WORKBENCH_REQUIRED_FIELDS_READER_HEAD, WORKBENCH_PIN_INSPECTION_TESTS_HEAD,
  WORKBENCH_REQUIRED_PREVIEW_HEAD, WORKBENCH_REQUIRED_PREVIEW_MAIN_BLOB,
  WORKBENCH_REQUIRED_EVIDENCE_HEAD, WORKBENCH_REQUIRED_EVIDENCE_MAIN_BLOB,
  WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_HEAD,
  WORKBENCH_FOREGROUND_OPEN_HEAD, WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB,
  WORKBENCH_OCCURRENCE_HEAD, WORKBENCH_SNAPSHOT_CLIENT_HEAD, WORKBENCH_SETTINGS_DELEGATION_HEAD,
  WORKBENCH_REQUIRED_SAVE_HEAD, WORKBENCH_REQUIRED_SAVE_MAIN_BLOB,
  WORKBENCH_REQUIRED_SAVE_SETTINGS_HEAD, WORKBENCH_GRAPH_PROJECTION_HEAD,
  WORKBENCH_VIEW_RECIPES_HEAD, WORKBENCH_VIEW_RECIPES_CLOSURE, WORKBENCH_GRAPH_PROJECTION_CLOSURE,
  WORKBENCH_SETTINGS_DESIGN_VIEW_HEAD, WORKBENCH_RECIPES_V7_FIELDS_HEAD, WORKBENCH_RECIPES_V7_FIELDS_CLOSURE,
  WORKBENCH_RECIPES_WORKSPACE_SCOPE_HEAD, WORKBENCH_RECIPES_WORKSPACE_SCOPE_CLOSURE,
  WORKBENCH_RECIPES_COMPOSITION_APPLICATION_HEAD, WORKBENCH_RECIPES_COMPOSITION_APPLICATION_CLOSURE,
  WORKBENCH_UNKNOWN_ANSWER_HEAD, WORKBENCH_UNRECORDED_NOTICE_HEAD,
  WORKBENCH_SETTINGS_SCOPE_HEAD,
  WORKBENCH_SETTINGS_TABLE_SECTION_HEAD, WORKBENCH_SETTINGS_TABLE_SECTION_CLOSURE,
  WORKBENCH_RECIPES_SECTION_HEAD, WORKBENCH_RECIPES_SECTION_CLOSURE,
} from './connect-workbench.mjs';

const graph = 'import { mountReadonlyGraph } from "../tei-studio-graph/graph.ts";\n';
const command = 'import { mountCommandPanel } from "../tei-studio-command/command.ts";\n';
const workbench = 'import { createReadOnlyTextEditor } from "../tei-studio-editor/editor.ts";\n' +
  graph + command +
  'const client = createReadOnlyClient(Call.ByName);\n' +
  'client.listWorkspaces();\nclient.catalogWorkspace(id, "");\n' +
  'client.validateWorkspace(id);\nclient.inspectSubject(id, kind, subject);\n' +
  'const graphPort = mountReadonlyGraph(root, input, options);\n' +
  'const panel = mountCommandPanel(root, props);\n';

// Files the unknown-answer revision changed: older pins keep the bytes they named.
const UNKNOWN_ANSWER_FILES = ['main.ts', 'source-save.ts', 'source-save.test.mjs'];
function historicalSource(path, root) {
  const name = path.split('/').pop();
  return readFile(path.startsWith('reference/tei-studio-workbench/') && UNKNOWN_ANSWER_FILES.includes(name)
    ? new URL(`./testdata/unknown-answer-before/${name}.snapshot`, import.meta.url)
    : new URL(path, root), 'utf8');
}

test('historical Workbench pins and exact PR1 candidate reject unknown revisions', () => {
  const historicalPins = WORKBENCH_PINS.slice(0, 12);
  assert.equal(WORKBENCH_PINS.length, 28);
  assert.deepEqual(historicalPins.map(pin => pin.graphBlob),
    [undefined, undefined, ...Array(10).fill('436c7d07c56802dbbc6d1dfeb1251470fca75cf6')]);
  const candidate = WORKBENCH_PINS[12];
  const snapshot = WORKBENCH_PINS[13];
  const current = WORKBENCH_PINS[14];
  const requiredSave = WORKBENCH_PINS[15];
  const combined = WORKBENCH_PINS[16];
  const graphProjection = WORKBENCH_PINS[17];
  const viewRecipes = WORKBENCH_PINS[18];
  const designView = WORKBENCH_PINS[19];
  const recipesSection = WORKBENCH_PINS[20];
  // The settings-table section and the recipes v7-fields pin are qualified in
  // the later block by their heads.
  assert.equal(viewRecipes.head, WORKBENCH_VIEW_RECIPES_HEAD);
  // The ViewRecipes pin re-pins only the client source; every other blob is the
  // one the GraphProjection pin held.
  assert.equal(viewRecipes.mainBlob, graphProjection.mainBlob);
  assert.equal(viewRecipes.graphBlob, graphProjection.graphBlob);
  assert.equal(viewRecipes.closureBlobs['cmd/tei-studio/assets/client.mjs'],
    WORKBENCH_VIEW_RECIPES_CLOSURE['cmd/tei-studio/assets/client.mjs']);
  // The settings design view is the newest candidate: the same main/command/
  // responses/graph as the ViewRecipes pin, only the client source re-pinned
  // to register the SettingsDesignView call.
  assert.equal(designView.head, WORKBENCH_SETTINGS_DESIGN_VIEW_HEAD);
  assert.equal(designView.mainBlob, viewRecipes.mainBlob);
  assert.notEqual(designView.closureBlobs['cmd/tei-studio/assets/client.mjs'], viewRecipes.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  assert.equal(combined.head, WORKBENCH_REQUIRED_SAVE_SETTINGS_HEAD);
  assert.equal(combined.mainBlob, requiredSave.mainBlob);
  // The combined pin keeps the settings-delegation client bytes: it is the
  // delegation closure plus the two save files, not a new client.
  assert.equal(combined.closureBlobs['cmd/tei-studio/assets/client.mjs'], current.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  assert.equal(requiredSave.head, WORKBENCH_REQUIRED_SAVE_HEAD);
  assert.equal(requiredSave.mainBlob, WORKBENCH_REQUIRED_SAVE_MAIN_BLOB);
  assert.equal(current.head, WORKBENCH_SETTINGS_DELEGATION_HEAD);
  assert.equal(current.mainBlob, candidate.mainBlob);
  assert.equal(current.graphBlob, candidate.graphBlob);
  // The delegation pin differs from the occurrence pin in the client source
  // only: it registers the settingsProjection call.
  assert.notEqual(current.closureBlobs['cmd/tei-studio/assets/client.mjs'], candidate.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  assert.equal(snapshot.head, WORKBENCH_SNAPSHOT_CLIENT_HEAD);
  assert.equal(snapshot.mainBlob, candidate.mainBlob);
  assert.equal(snapshot.graphBlob, candidate.graphBlob);
  assert.notEqual(snapshot.closureBlobs['cmd/tei-studio/assets/client.mjs'], candidate.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  assert.equal(candidate.head, WORKBENCH_OCCURRENCE_HEAD);
  assert.equal(candidate.mainBlob, WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB);
  assert.equal(candidate.graphBlob, 'af8b16e88fd9a065446a2c7663098a15bb0da760');
  assert.deepEqual(candidate.closureBlobs, historicalPins.at(-1).closureBlobs);
  assert.equal(candidate.commandHead, historicalPins.at(-1).commandHead);
  assert.equal(candidate.commandBlob, historicalPins.at(-1).commandBlob);
  assert.equal(candidate.responsesBlob, historicalPins.at(-1).responsesBlob);
  assert.deepEqual(historicalPins.map(pin => pin.head), [
    '9a290dc61f585dfbf292e9032e5c5bbbad04351a',
    'c55ad2285268533f5f1c90fbc9fe766bae57f009',
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_PR1_HEAD,
    WORKBENCH_NATIVE_HEAD,
    WORKBENCH_GENERATED_READER_HEAD,
    WORKBENCH_REQUIRED_FIELDS_READER_HEAD,
    WORKBENCH_PIN_INSPECTION_TESTS_HEAD,
    WORKBENCH_REQUIRED_PREVIEW_HEAD,
    WORKBENCH_REQUIRED_EVIDENCE_HEAD,
    WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_HEAD,
    WORKBENCH_FOREGROUND_OPEN_HEAD,
  ]);
  assert.deepEqual(historicalPins.map(pin => pin.mainBlob), [
    '2a65a9f70245068bf2455248d98d280b382b01e4',
    'cc2644e5a9167dbc3a0b5368ff270276a2ba1b67',
    WORKBENCH_MAIN_CONSUMER_BLOB,
    WORKBENCH_PR1_BLOB,
    WORKBENCH_NATIVE_MAIN_BLOB,
    WORKBENCH_GENERATED_READER_MAIN_BLOB,
    WORKBENCH_GENERATED_READER_MAIN_BLOB,
    WORKBENCH_GENERATED_READER_MAIN_BLOB,
    WORKBENCH_REQUIRED_PREVIEW_MAIN_BLOB,
    WORKBENCH_REQUIRED_EVIDENCE_MAIN_BLOB,
    WORKBENCH_REQUIRED_EVIDENCE_MAIN_BLOB,
    WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB,
  ]);
  assert.deepEqual(historicalPins.map(pin => pin.commandHead), [
    '26f47772ed49f5c4a9e1c50026c335783bc5e153',
    '01f5022240fd86c6ac38c1107310e299a1615b48',
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
    WORKBENCH_MAIN_CONSUMER_HEAD,
  ]);
  assert.deepEqual(historicalPins.map(pin => pin.commandBlob), [
    '4e0d5484f82944d5b7d3b0b8431f3a9a1eaa7081',
    '6c6ee81288c9857ca2f1c282639ba49f059f5535',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
  ]);
  assert.equal(WORKBENCH_PINS[1].responsesBlob,
    '9fa305e227bee96b66002362121db3878e92327d');
  assert.equal(WORKBENCH_HEAD, WORKBENCH_PINS[0].head);
  assert.equal(WORKBENCH_MAIN_BLOB, WORKBENCH_PINS[0].mainBlob);
  assert.equal(WORKBENCH_CURRENT_HEAD, WORKBENCH_PINS[1].head);
  assert.equal(WORKBENCH_CURRENT_MAIN_BLOB, WORKBENCH_PINS[1].mainBlob);
  assert.equal(WORKBENCH_MAIN_CONSUMER_BLOB, WORKBENCH_PINS[2].mainBlob);
  assert.equal(WORKBENCH_PR1_BLOB, WORKBENCH_PINS[3].mainBlob);
  assert.equal(WORKBENCH_NATIVE_MAIN_BLOB, WORKBENCH_PINS[4].mainBlob);
  assert.equal(WORKBENCH_GENERATED_READER_MAIN_BLOB, WORKBENCH_PINS[5].mainBlob);
  assert.notEqual(WORKBENCH_PINS[4].mainBlob, WORKBENCH_PINS[5].mainBlob);
  assert.ok(Object.isFrozen(WORKBENCH_PINS));
  assert.ok(WORKBENCH_PINS.every(Object.isFrozen));
  assert.notEqual(WORKBENCH_PINS[0].mainBlob, WORKBENCH_PINS[1].mainBlob);
  assert.throws(() => connectWorkbenchSource(workbench), /workbench_revision_mismatch/);
  assert.throws(() => pinnedWorkbenchRevision(workbench), /workbench_revision_mismatch/);
  assert.throws(() => connectWorkbenchSource(workbench, {pin: false}),
    /workbench_pin_override_forbidden/);
  assert.throws(() => connectWorkbenchSource(workbench, {pin: true}),
    /workbench_pin_override_forbidden/);
});

test('new generated Inspector closure is qualified separately from historical native closure', async () => {
  const historical = WORKBENCH_PINS.find(value => value.head === WORKBENCH_NATIVE_HEAD);
  // The current source closure is qualified by the newest pin for this main.ts.
  const foreground = WORKBENCH_PINS.find(value => value.head === WORKBENCH_FOREGROUND_OPEN_HEAD);
  const occurrence = WORKBENCH_PINS.find(value => value.head === WORKBENCH_OCCURRENCE_HEAD);
  const pin = WORKBENCH_PINS.find(value => value.head === WORKBENCH_SNAPSHOT_CLIENT_HEAD);
  const current = WORKBENCH_PINS.find(value => value.head === WORKBENCH_SETTINGS_DELEGATION_HEAD);
  assert.ok(historical);
  assert.ok(pin);
  assert.equal(historical.mainBlob, WORKBENCH_NATIVE_MAIN_BLOB);
  assert.equal(pin.mainBlob, WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB);
  assert.notEqual(pin.mainBlob, WORKBENCH_REQUIRED_EVIDENCE_MAIN_BLOB);
  assert.notEqual(pin.mainBlob, WORKBENCH_GENERATED_READER_MAIN_BLOB);
  assert.notEqual(pin.mainBlob, WORKBENCH_PR1_BLOB);
  const root = new URL('../../', import.meta.url);
  const currentSource = await historicalSource('reference/tei-studio-workbench/main.ts', root);
  const commandSource = await readFile(new URL('reference/tei-studio-command/command.ts', root), 'utf8');
  const responsesSource = await readFile(new URL('reference/tei-studio-workbench/responses.ts', root), 'utf8');
  const graphSource = await readFile(new URL('reference/tei-studio-graph/graph.ts', root), 'utf8');
  // Exact old Graph fixture from the native snapshot, not the current checkout.
  const historicalGraphSource = await readFile(
    new URL('./testdata/inspector-candidate-native/graph.ts.snapshot', import.meta.url), 'utf8');
  assert.equal(gitBlobSHA(historicalGraphSource), '436c7d07c56802dbbc6d1dfeb1251470fca75cf6');
  assert.equal(gitBlobSHA(graphSource), 'af8b16e88fd9a065446a2c7663098a15bb0da760');
  // #4583: the current closure includes both save and settings delegation.
  const requiredSave = WORKBENCH_PINS.find(value => value.head === WORKBENCH_REQUIRED_SAVE_HEAD);
  const combined = WORKBENCH_PINS.find(value => value.head === WORKBENCH_REQUIRED_SAVE_SETTINGS_HEAD);
  const currentClosure = Object.fromEntries(await Promise.all(
    Object.keys(combined.closureBlobs).map(async path =>
      [path, await historicalSource(path, root)])));
  // #7410: the current closure registers the GraphProjection client call, so
  // it is qualified by the newest pin (same main/command/responses/graph, only
  // the client source re-pinned). The settings pin keeps its older client
  // bytes and no longer qualifies the current checkout alone.
  const graphProjection = WORKBENCH_PINS.find(value => value.head === WORKBENCH_GRAPH_PROJECTION_HEAD);
  assert.ok(graphProjection);
  assert.equal(graphProjection.mainBlob, combined.mainBlob);
  assert.notEqual(
    graphProjection.closureBlobs['cmd/tei-studio/assets/client.mjs'],
    combined.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  // #7800: the ViewRecipes pin qualifies the previous checkout. It re-pins only
  // the client source that names viewRecipes; every other blob is the one the
  // GraphProjection pin held. It predates the current client, so it is
  // qualified against its own pinned blob for that one file.
  const viewRecipes = WORKBENCH_PINS.find(value => value.head === WORKBENCH_VIEW_RECIPES_HEAD);
  assert.ok(viewRecipes);
  assert.equal(viewRecipes.mainBlob, graphProjection.mainBlob);
  assert.notEqual(
    viewRecipes.closureBlobs['cmd/tei-studio/assets/client.mjs'],
    graphProjection.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  // The recipes-section pin (#7909) re-pins index.html and presentation.ts, so
  // every pin that predates it is qualified with its own bytes for those two
  // files (plus the client, which older pins already qualify from fixtures).
  // The pre-section bytes are one revision: every pin from required-save
  // through the design view holds them.
  const sectionBefore = name => readFile(
    new URL(`./testdata/recipes-section-before/${name}.snapshot`, import.meta.url), 'utf8');
  const sectionFiles = ['reference/tei-studio-workbench/index.html',
    'reference/tei-studio-workbench/presentation.ts'];
  // The recipes v7-fields pin (the newest) re-pins presentation.ts and carries
  // the section's main.ts as its mainBlob; every pin from the recipes section
  // through the settings table holds the pre-v7-fields bytes for both files.
  const v7Before = name => readFile(
    new URL(`./testdata/recipes-v7-fields-before/${name}.snapshot`, import.meta.url), 'utf8');
  // The whole-Workspace scope pin re-pins the client source, so the pins that
  // hold the previous client bytes are qualified with that revision from a
  // fixture (the checkout now names the whole-Workspace call).
  const scopeBefore = name => readFile(
    new URL(`./testdata/recipes-workspace-scope-before/${name}.snapshot`, import.meta.url), 'utf8');
  const clientBeforeScope = readFile(
    new URL('./testdata/client-before-workspace-scope.mjs.snapshot', import.meta.url), 'utf8');
  const v7Files = ['reference/tei-studio-workbench/main.ts',
    'reference/tei-studio-workbench/presentation.ts'];
  const projectionClosure = Object.fromEntries(await Promise.all(
    Object.keys(graphProjection.closureBlobs).map(async path =>
      [path, path === 'cmd/tei-studio/assets/client.mjs'
        ? await readFile(new URL('./testdata/graph-projection-before/client.mjs.snapshot', import.meta.url), 'utf8')
        : sectionFiles.includes(path)
          ? await sectionBefore(path.split('/').pop())
          : path === 'reference/tei-studio-workbench/package.json'
            ? await readFile(new URL('./testdata/historical-package-before-designview.json.snapshot', import.meta.url), 'utf8')
            : await historicalSource(path, root)])));
  assert.equal(inspectPinnedDependencies(graphProjection, commandSource, responsesSource, graphSource, projectionClosure), true);
  const viewRecipesClosure = Object.fromEntries(await Promise.all(
    Object.keys(viewRecipes.closureBlobs).map(async path =>
      [path, path === 'cmd/tei-studio/assets/client.mjs'
        ? await readFile(new URL('./testdata/historical-client-before-viewrecipes.mjs.snapshot', import.meta.url), 'utf8')
        : sectionFiles.includes(path)
          ? await sectionBefore(path.split('/').pop())
          : path === 'reference/tei-studio-workbench/package.json'
            ? await readFile(new URL('./testdata/historical-package-before-designview.json.snapshot', import.meta.url), 'utf8')
            : await historicalSource(path, root)])));
  // The settings design view is the newest candidate before the recipes
  // section: the same main/command/responses/graph as the ViewRecipes pin,
  // only the client source re-pinned to register the SettingsDesignView call.
  // ViewRecipes keeps its own client bytes and stays qualified by its own.
  const designView = WORKBENCH_PINS.find(value => value.head === WORKBENCH_SETTINGS_DESIGN_VIEW_HEAD);
  assert.ok(designView);
  assert.equal(designView.mainBlob, viewRecipes.mainBlob);
  assert.notEqual(
    designView.closureBlobs['cmd/tei-studio/assets/client.mjs'],
    viewRecipes.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  const designViewClosure = Object.fromEntries(await Promise.all(
    Object.keys(designView.closureBlobs).map(async path =>
      [path, sectionFiles.includes(path)
        ? await sectionBefore(path.split('/').pop())
        : path === 'reference/tei-studio-workbench/package.json'
          ? await readFile(new URL('./testdata/historical-package-before-designview.json.snapshot', import.meta.url), 'utf8')
          : path === 'cmd/tei-studio/assets/client.mjs'
            ? await clientBeforeScope
            : await historicalSource(path, root)])));
  // The design view's source is the pre-section main.ts: the checkout now
  // holds the section's main.ts, which only the recipes-section pin matches.
  const designViewSource = await sectionBefore('main.ts');
  assert.equal(pinnedWorkbenchRevision(designViewSource, graphSource), designView);
  assert.throws(() => pinnedWorkbenchRevision(designViewSource, historicalGraphSource), /graph_revision_mismatch/);
  assert.equal(inspectPinnedDependencies(designView, commandSource, responsesSource, graphSource, designViewClosure), true);
  // The recipes section is the newest candidate: the section's main.ts, and
  // index.html/presentation.ts re-pinned; the client keeps the design-view
  // bytes. The checkout qualifies it as-is.
  const recipesSection = WORKBENCH_PINS.find(value => value.head === WORKBENCH_RECIPES_SECTION_HEAD);
  assert.ok(recipesSection);
  // The settings table section is the newest candidate: the recipes section's
  // main.ts with the settings wiring added, and index.html with the settings
  // table section beside the recipes section. The checkout qualifies it
  // as-is, and the recipes-section pin stays qualified by the pre-section
  // bytes it holds.
  const settingsTableSection = WORKBENCH_PINS.find(value => value.head === WORKBENCH_SETTINGS_TABLE_SECTION_HEAD);
  assert.ok(settingsTableSection);
  assert.notEqual(settingsTableSection.mainBlob, recipesSection.mainBlob);
  assert.notEqual(
    settingsTableSection.closureBlobs['reference/tei-studio-workbench/index.html'],
    recipesSection.closureBlobs['reference/tei-studio-workbench/index.html']);
  assert.equal(
    settingsTableSection.closureBlobs['cmd/tei-studio/assets/client.mjs'],
    recipesSection.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  assert.notEqual(recipesSection.mainBlob, designView.mainBlob);
  assert.notEqual(
    recipesSection.closureBlobs['reference/tei-studio-workbench/index.html'],
    designView.closureBlobs['reference/tei-studio-workbench/index.html']);
  assert.equal(
    recipesSection.closureBlobs['cmd/tei-studio/assets/client.mjs'],
    designView.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  const recipesSectionClosure = Object.fromEntries(await Promise.all(
    Object.keys(recipesSection.closureBlobs).map(async path =>
      [path, path === 'reference/tei-studio-workbench/index.html'
        ? await readFile(new URL('./testdata/settings-table-section-before/index.html.snapshot', import.meta.url), 'utf8')
        : path === 'reference/tei-studio-workbench/package.json'
          ? await readFile(new URL('./testdata/historical-package-before-designview.json.snapshot', import.meta.url), 'utf8')
          : path === 'reference/tei-studio-workbench/presentation.ts'
            ? await v7Before('presentation.ts')
            : path === 'cmd/tei-studio/assets/client.mjs'
              ? await clientBeforeScope
              : await historicalSource(path, root)])));
  // The recipes v7-fields pin is the newest: the section's main.ts with the
  // replacements/conflicts/gaps/nextStep rendering, and presentation.ts reading
  // those fields. The checkout qualifies it as-is; the settings-table pin
  // stays qualified by its own pre-change bytes.
  const settingsTableClosure = Object.fromEntries(await Promise.all(
    Object.keys(settingsTableSection.closureBlobs).map(async path =>
      [path, path === 'cmd/tei-studio/assets/client.mjs'
        ? await clientBeforeScope
        : v7Files.includes(path)
          ? await v7Before(path.split('/').pop())
          : await historicalSource(path, root)])));
  const settingsTableSource = await v7Before('main.ts');
  assert.equal(pinnedWorkbenchRevision(settingsTableSource, graphSource), settingsTableSection);
  assert.throws(() => pinnedWorkbenchRevision(settingsTableSource, historicalGraphSource), /graph_revision_mismatch/);
  assert.equal(inspectPinnedDependencies(settingsTableSection, commandSource, responsesSource, graphSource, settingsTableClosure), true);
  // The recipes v7-fields pin carried the rendering of the surface rule's
  // replacements/conflicts/gaps/nextStep. The whole-Workspace scope pin moved
  // main.ts, presentation.ts and the client source, so this pin is qualified
  // with its own bytes from fixtures.
  const recipesV7Fields = WORKBENCH_PINS.find(value => value.head === WORKBENCH_RECIPES_V7_FIELDS_HEAD);
  assert.ok(recipesV7Fields);
  const recipesV7FieldsClosure = Object.fromEntries(await Promise.all(
    Object.keys(recipesV7Fields.closureBlobs).map(async path =>
      [path, path === 'cmd/tei-studio/assets/client.mjs'
        ? await clientBeforeScope
        : path === 'reference/tei-studio-workbench/presentation.ts'
          ? await scopeBefore('presentation.ts')
          : await historicalSource(path, root)])));
  const recipesV7FieldsSource = await scopeBefore('main.ts');
  assert.equal(pinnedWorkbenchRevision(recipesV7FieldsSource, graphSource), recipesV7Fields);
  assert.throws(() => pinnedWorkbenchRevision(recipesV7FieldsSource, historicalGraphSource), /graph_revision_mismatch/);
  assert.equal(inspectPinnedDependencies(recipesV7Fields, commandSource, responsesSource, graphSource, recipesV7FieldsClosure), true);
  // The whole-Workspace scope pin is the newest: the section offers both scopes,
  // presentation.ts carries the scope counts and a proposal's applications, and
  // the client names the whole-Workspace call. The checkout qualifies it as-is.
  const workspaceScope = WORKBENCH_PINS.find(value => value.head === WORKBENCH_RECIPES_WORKSPACE_SCOPE_HEAD);
  assert.ok(workspaceScope);
  assert.notEqual(workspaceScope.mainBlob, recipesV7Fields.mainBlob);
  assert.notEqual(
    workspaceScope.closureBlobs['reference/tei-studio-workbench/presentation.ts'],
    recipesV7Fields.closureBlobs['reference/tei-studio-workbench/presentation.ts']);
  assert.notEqual(
    workspaceScope.closureBlobs['cmd/tei-studio/assets/client.mjs'],
    recipesV7Fields.closureBlobs['cmd/tei-studio/assets/client.mjs']);
  assert.equal(
    workspaceScope.closureBlobs['reference/tei-studio-workbench/index.html'],
    recipesV7Fields.closureBlobs['reference/tei-studio-workbench/index.html']);
  const workspaceScopeClosure = Object.fromEntries(await Promise.all(
    Object.keys(workspaceScope.closureBlobs).map(async path =>
      [path, await historicalSource(path, root)])));
  // The historical workspace-scope pin names the presentation.ts bytes of its
  // own revision. The checkout's bytes differ now that F7 keeps the Application
  // and diagnoses duplicates; qualify the historical pin with its snapshot.
  workspaceScopeClosure['reference/tei-studio-workbench/presentation.ts'] = await readFile(
    new URL('./testdata/recipes-workspace-scope-presentation.ts.snapshot', import.meta.url), 'utf8');
  const compositionApplication = WORKBENCH_PINS.find(
    value => value.head === WORKBENCH_RECIPES_COMPOSITION_APPLICATION_HEAD);
  assert.ok(compositionApplication);
  assert.equal(pinnedWorkbenchRevision(currentSource), compositionApplication);
  assert.equal(pinnedWorkbenchRevision(currentSource, graphSource), compositionApplication);
  const compositionApplicationClosure = Object.fromEntries(await Promise.all(
    Object.keys(compositionApplication.closureBlobs).map(async path =>
      [path, await historicalSource(path, root)])));
  assert.equal(inspectPinnedDependencies(
    compositionApplication, commandSource, responsesSource, graphSource, compositionApplicationClosure), true);
  const unknownAnswer = WORKBENCH_PINS.find(value => value.head === WORKBENCH_UNKNOWN_ANSWER_HEAD);
  assert.ok(unknownAnswer);
  assert.equal(pinnedWorkbenchRevision(await readFile(
    new URL('./testdata/unrecorded-notice-before/main.ts.snapshot', import.meta.url), 'utf8'), graphSource), unknownAnswer);
  // #8911 changed main.ts after this revision, so its own bytes are a snapshot.
  const unrecordedNotice = WORKBENCH_PINS.find(value => value.head === WORKBENCH_UNRECORDED_NOTICE_HEAD);
  assert.ok(unrecordedNotice);
  assert.equal(pinnedWorkbenchRevision(
    await readFile(new URL('./testdata/settings-scope-before/main.ts.snapshot', import.meta.url), 'utf8'), graphSource), unrecordedNotice);
  assert.equal(inspectPinnedDependencies(unrecordedNotice, commandSource, responsesSource, graphSource,
    Object.fromEntries(await Promise.all(Object.keys(unrecordedNotice.closureBlobs).map(async path =>
      [path, await readFile(new URL(path, root), 'utf8')])))), true);
  // The newest pin is the one the checkout itself qualifies.
  const settingsScope = WORKBENCH_PINS.find(value => value.head === WORKBENCH_SETTINGS_SCOPE_HEAD);
  assert.ok(settingsScope);
  assert.notEqual(settingsScope.mainBlob, compositionApplication.mainBlob);
  const checkoutSource = await readFile(new URL('reference/tei-studio-workbench/main.ts', root), 'utf8');
  assert.equal(pinnedWorkbenchRevision(checkoutSource), settingsScope);
  assert.equal(pinnedWorkbenchRevision(checkoutSource, graphSource), settingsScope);
  const settingsScopeClosure = Object.fromEntries(await Promise.all(
    Object.keys(settingsScope.closureBlobs).map(async path =>
      [path, await readFile(new URL(path, root), 'utf8')])));
  assert.equal(inspectPinnedDependencies(
    settingsScope, commandSource, responsesSource, graphSource, settingsScopeClosure), true);
  const settingsReaderPath = 'reference/tei-studio-workbench/settings-design-view.ts';
  const { [settingsReaderPath]: omittedReader, ...missingReader } = settingsScopeClosure;
  assert.throws(() => inspectPinnedDependencies(
    settingsScope, commandSource, responsesSource, graphSource, missingReader),
    /workbench_closure_missing_or_extra/);
  assert.throws(() => inspectPinnedDependencies(
    settingsScope, commandSource, responsesSource, graphSource,
    {...settingsScopeClosure, [settingsReaderPath]: omittedReader + '\n// unqualified change\n'}),
    /workbench_closure_revision_mismatch:reference\/tei-studio-workbench\/settings-design-view.ts/);
  assert.throws(() => pinnedWorkbenchRevision(currentSource, historicalGraphSource), /graph_revision_mismatch/);
  assert.equal(inspectPinnedDependencies(workspaceScope, commandSource, responsesSource, graphSource, workspaceScopeClosure), true);
  // The ViewRecipes pin is qualified by the checkout bytes it names: the
  // design-view pin re-pinned only the client, so the ViewRecipes closure's
  // other files are the checkout's, and its client is the previous revision's
  // fixture.
  const clientPath = 'cmd/tei-studio/assets/client.mjs';
  const viewRecipesClient = await readFile(
    new URL('./testdata/historical-client-before-viewrecipes.mjs.snapshot', import.meta.url), 'utf8');
  assert.equal(gitBlobSHA(viewRecipesClient), viewRecipes.closureBlobs[clientPath]);
  assert.equal(inspectPinnedDependencies(viewRecipes, commandSource, responsesSource, graphSource,
    {...viewRecipesClosure, [clientPath]: viewRecipesClient}), true);
  const historicalClient = Buffer.from(await readFile(
    new URL('./testdata/required-save-before/client.mjs.snapshot.b64', import.meta.url), 'utf8'),
  'base64').toString('utf8');
  // The required-save pin predates both client revisions and the recipes
  // section: qualify it with its own historical client bytes and the
  // pre-section index.html/presentation.ts bytes, never with the newer
  // checkout bytes.
  assert.equal(inspectPinnedDependencies(requiredSave, commandSource, responsesSource, graphSource,
    {...currentClosure,
      [clientPath]: historicalClient,
      'reference/tei-studio-workbench/index.html': await sectionBefore('index.html'),
      'reference/tei-studio-workbench/presentation.ts': await sectionBefore('presentation.ts'),
      'reference/tei-studio-workbench/package.json': await readFile(new URL('./testdata/historical-package-before-designview.json.snapshot', import.meta.url), 'utf8')}), true);
  assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource,
    Object.fromEntries(Object.keys(pin.closureBlobs).map(path => [path, currentClosure[path]]))),
  /workbench_closure_revision_mismatch/);
  // Every earlier candidate below is checked against the exact bytes of the
  // snapshot-client revision, kept as fixtures; no historical pin is rewritten.
  const before = name => readFile(new URL(`./testdata/required-save-before/${name}.snapshot`, import.meta.url), 'utf8');
  const source = await before('main.ts');
  const closureSources = Object.fromEntries(Object.keys(pin.closureBlobs).map(path => [path, currentClosure[path]]));
  for (const name of ['index.html', 'package.json', 'source-locations.test.mjs'])
    closureSources[`reference/tei-studio-workbench/${name}`] = await before(name);
  // The snapshot-client era holds the pre-section presentation.ts; the checkout
  // now holds the section's.
  closureSources['reference/tei-studio-workbench/presentation.ts'] = await sectionBefore('presentation.ts');
  closureSources[clientPath] = historicalClient;
  assert.equal(pinnedWorkbenchRevision(source), current);
  assert.equal(pinnedWorkbenchRevision(source, graphSource), current);
  assert.equal(pinnedWorkbenchRevision(source, historicalGraphSource), foreground);
  assert.throws(() => pinnedWorkbenchRevision(source, graphSource + '\n'), /graph_revision_mismatch/);
  const oldClientPath = 'cmd/tei-studio/assets/client.mjs';
  const packagePath = 'reference/tei-studio-workbench/package.json';
  const oldClient = await readFile(new URL('./testdata/snapshot-client-before.mjs.snapshot', import.meta.url), 'utf8');
  const occurrenceClosure = Object.fromEntries(Object.keys(occurrence.closureBlobs).map(path => [path, closureSources[path]]));
  occurrenceClosure[oldClientPath] = oldClient;
  occurrenceClosure[packagePath] = occurrenceClosure[packagePath].replace(' snapshot-client.test.mjs', '');
  assert.equal(inspectPinnedDependencies(occurrence, commandSource, responsesSource, graphSource, occurrenceClosure), true);
  assert.equal(inspectPinnedDependencies(foreground, commandSource, responsesSource,
    historicalGraphSource, occurrenceClosure), true);
  assert.throws(() => inspectPinnedDependencies(occurrence, commandSource, responsesSource, graphSource,
    {...occurrenceClosure, [oldClientPath]: closureSources[oldClientPath]}), /workbench_closure_revision_mismatch:cmd/);
  assert.throws(() => inspectPinnedDependencies(foreground, commandSource, responsesSource,
    graphSource, closureSources), /graph_revision_mismatch/);
  assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource,
    historicalGraphSource, closureSources), /graph_revision_mismatch/);
  assert.equal(pin.closureBlobs['reference/tei-studio-workbench/index.html'],
    'a5bd1d2aac58e5c607aaa805a975ddcf0891813f');
  assert.notEqual(pin.closureBlobs['reference/tei-studio-workbench/index.html'],
    WORKBENCH_PINS.find(value =>
      value.head === WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_HEAD)
      .closureBlobs['reference/tei-studio-workbench/index.html']);
  assert.throws(() => pinnedWorkbenchRevision(source + '\n// unqualified change\n'),
    /workbench_revision_mismatch/);
  // The old native pin must still reject the newly modified presentation.
  const oldClosure = Object.fromEntries(Object.keys(historical.closureBlobs).map(path => [path, closureSources[path]]));
  // Isolate the changed presentation source: the earlier test command is
  // restored in this local fixture only, never by rewriting a historical pin.
  oldClosure[oldClientPath] = oldClient;
  oldClosure[packagePath] = occurrenceClosure[packagePath];
  oldClosure[packagePath] = oldClosure[packagePath].replace(
    ' inspector-selection.test.mjs pin-inspection.test.mjs"',
    ' inspector-selection.test.mjs"');
  assert.equal(gitBlobSHA(oldClosure[packagePath]), historical.closureBlobs[packagePath]);
  assert.throws(() => inspectPinnedDependencies(historical, commandSource, responsesSource, historicalGraphSource, oldClosure),
    /workbench_closure_revision_mismatch:reference\/tei-studio-workbench\/presentation.ts/);
  // The required-fields pin must reject the new test script source revision.
  const requiredFieldsPin = WORKBENCH_PINS.find(value =>
    value.head === WORKBENCH_REQUIRED_FIELDS_READER_HEAD);
  const requiredFieldsClosure = Object.fromEntries(
    Object.keys(requiredFieldsPin.closureBlobs).map(path => [path, occurrenceClosure[path]]));
  assert.throws(() => inspectPinnedDependencies(
    requiredFieldsPin, commandSource, responsesSource, historicalGraphSource, requiredFieldsClosure),
    /workbench_closure_revision_mismatch:reference\/tei-studio-workbench\/package.json/);
  // The historical evidence pin still rejects the relocated Source test,
  // and the current HTML also differs. The alphabetical exact-closure check
  // encounters index.html first; never weaken that fail-closed behavior.
  const oldEvidencePin = WORKBENCH_PINS.find(value => value.head === WORKBENCH_REQUIRED_EVIDENCE_HEAD);
  const oldEvidenceClosure = Object.fromEntries(
    Object.keys(oldEvidencePin.closureBlobs).map(path => [path, occurrenceClosure[path]]));
  assert.notEqual(
    oldEvidencePin.closureBlobs['reference/tei-studio-workbench/source-locations.test.mjs'],
    pin.closureBlobs['reference/tei-studio-workbench/source-locations.test.mjs']);
  assert.throws(() => inspectPinnedDependencies(
    oldEvidencePin, commandSource, responsesSource, historicalGraphSource, oldEvidenceClosure),
    /workbench_closure_revision_mismatch:reference\/tei-studio-workbench\/index\.html/);
  // The settings-delegation pin keeps the client bytes as of that commit
  // (extracted fixture); the checkout now carries the newer #7410 client.
  const settingsClient = await readFile(
    new URL('./testdata/settings-delegation-client.mjs.snapshot', import.meta.url), 'utf8');
  assert.equal(gitBlobSHA(settingsClient), current.closureBlobs[clientPath]);
  const settingsClosure = {...closureSources, [clientPath]: settingsClient};
  assert.equal(inspectPinnedDependencies(current, commandSource, responsesSource, graphSource, settingsClosure), true);
  assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource, settingsClosure),
    /workbench_closure_revision_mismatch:cmd\//);
  // The prior qualified closure cannot silently accept the new editable-draft surface.
  const prior = WORKBENCH_PINS.find(value => value.head === WORKBENCH_PIN_INSPECTION_TESTS_HEAD);
  assert.notEqual(prior.mainBlob, pin.mainBlob);
  // The earlier generated-Reader pin keeps its exact closure: the part
  // regenerated from the changed contract is not qualified by it.
  const earlier = WORKBENCH_PINS.find(value => value.head === WORKBENCH_GENERATED_READER_HEAD);
  assert.equal(earlier.mainBlob, WORKBENCH_GENERATED_READER_MAIN_BLOB);
  assert.notEqual(earlier.mainBlob, pin.mainBlob);
  const earlierClosure = Object.fromEntries(
    Object.keys(earlier.closureBlobs).map(path => [path, occurrenceClosure[path]]));
  assert.throws(() => inspectPinnedDependencies(earlier, commandSource, responsesSource, historicalGraphSource, earlierClosure),
    /workbench_closure_revision_mismatch:reference\/tei-studio-workbench\/inspection-reader.generated.ts/);
  assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource),
    /workbench_closure_missing_or_extra/);
  const missing = {...closureSources};
  delete missing['reference/tei-studio-workbench/inspector-selection.ts'];
  assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource, missing),
    /workbench_closure_missing_or_extra/);
  const extra = {...closureSources, 'unqualified.ts': 'export {}'};
  assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource, extra),
    /workbench_closure_missing_or_extra/);
  for (const path of Object.keys(pin.closureBlobs)) {
    const changed = {...closureSources, [path]: closureSources[path] + '\\n// changed\\n'};
    assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource, changed),
      /workbench_closure_revision_mismatch/, path);
  }
  assert.throws(() => inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource + '\n', closureSources),
    /graph_revision_mismatch/);
  const connected = connectWorkbenchSource(source);
  assert.equal((connected.match(/ui.generated.mjs/g) ?? []).length, 1);
  assert.ok(connected.includes('mountCommandPanel('));
  assert.ok(connected.includes('mountReadonlyGraph('));
});

test('Command revision and current response-scope are mandatory source pins', () => {
  assert.throws(() => inspectPinnedDependencies({...WORKBENCH_PINS[0]}, 'fake'),
    /workbench_revision_mismatch/);
  assert.throws(() => inspectPinnedDependencies(WORKBENCH_PINS[0], 'fake'),
    /command_revision_mismatch/);
  assert.throws(() => inspectPinnedDependencies(WORKBENCH_PINS[1], 'fake'),
    /command_revision_mismatch/);
});

test('untrusted duplicate, missing or already-generated imports fail shape validation', () => {
  assert.equal(inspectWorkbenchImports(workbench), true);
  assert.throws(() => inspectWorkbenchImports(workbench.replace(graph, '')),
    /workbench_import_missing_or_duplicate/);
  assert.throws(() => inspectWorkbenchImports(workbench.replace(command, command + command)),
    /workbench_import_missing_or_duplicate/);
  const generated = 'import { mountReadonlyGraph, mountCommandPanel } from ' +
    '"../../tools/reference-studio-static-composition/generated/ui.generated.mjs";\n';
  assert.throws(() => inspectWorkbenchImports(workbench.replace(graph, generated).replace(command, '')),
    /workbench_already_connected/);
});

test('generated module, declaration and trace digests must agree', async () => {
  const raw = await readFile(new URL('./fixture.json', import.meta.url));
  const {source, declarations, provenance} = composeUI(raw);
  assert.equal(inspectGeneratedAssets(source, declarations, provenance), true);
  assert.throws(() => inspectGeneratedAssets(source + '\n', declarations, provenance),
    /generated_asset_digest_mismatch/);
  assert.throws(() => inspectGeneratedAssets(source, declarations.slice(1), provenance),
    /generated_asset_digest_mismatch/);
  const wrong = {...provenance, uiContributions: [{slot: 'graph'}]};
  assert.throws(() => inspectGeneratedAssets(source, declarations, wrong),
    /invalid_generated_contributions/);
  const tampered = source.replace('export const mountReadonlyGraph', 'export const missing');
  assert.throws(() => inspectGeneratedAssets(tampered, declarations,
    {...provenance, generatedSha256: createHash('sha256').update(tampered).digest('hex')}),
    /generated_mount_export_missing/);
});

// The checkout may contain a different Workbench revision. Use only this
// explicitly pinned fixture instead of inferring a snapshot from the caller.
test('fixed #1849 Workbench fixture and its dependencies match exact blobs', async () => {
  const snapshot = new URL('./testdata/poc-b-workbench-snapshot/', import.meta.url);
  const source = await readFile(
    new URL('reference/tei-studio-workbench/main.ts', snapshot), 'utf8');
  const matched = pinnedWorkbenchRevision(source);
  assert.equal(matched.head, WORKBENCH_CURRENT_HEAD);
  assert.equal(gitBlobSHA(source), matched.mainBlob);
  const commandSource = await readFile(
    new URL('reference/tei-studio-command/command.ts', snapshot), 'utf8');
  const responsesSource = matched.responsesBlob
    ? await readFile(new URL('reference/tei-studio-workbench/responses.ts', snapshot), 'utf8')
    : undefined;
  assert.equal(inspectPinnedDependencies(matched, commandSource, responsesSource), true);
  assert.throws(() => inspectPinnedDependencies(matched, commandSource + '\\n', responsesSource),
    /command_revision_mismatch/);
  if (matched.responsesBlob) {
    assert.throws(() => inspectPinnedDependencies(matched, commandSource, 'stale response adapter'),
      /responses_revision_mismatch/);
  }
  const output = connectWorkbenchSource(source);
  const generated = 'import { mountReadonlyGraph, mountCommandPanel } from ' +
    '"../../tools/reference-studio-static-composition/generated/ui.generated.mjs";\n';
  assert.equal(output, source.replace(graph, generated).replace(command, ''));
  assert.equal((output.match(/ui.generated.mjs/g) ?? []).length, 1);
  for (const symbol of ['createReadOnlyClient', 'listWorkspaces', 'catalogWorkspace',
    'validateWorkspace', 'inspectSubject', 'workspaceEpoch', 'inspectionEpoch',
    'mountReadonlyGraph(', 'mountCommandPanel(']) {
    assert.ok(output.includes(symbol), symbol);
  }
  if (matched.head === WORKBENCH_CURRENT_HEAD) {
    for (const guard of ['createResponseScope', 'responses.reset()', 'responses.dispose()',
      'panel.beginContext()', 'setDiagnosticsForContext']) {
      assert.ok(output.includes(guard), guard);
    }
  }
  assert.throws(() => connectWorkbenchSource(output),
    /workbench_revision_mismatch/);
});
