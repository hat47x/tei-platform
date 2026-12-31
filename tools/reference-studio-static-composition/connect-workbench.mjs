// Snapshot-only adapter for #1849's exact single workbench entry.
// Does not edit the #Work branch or create a second UI registry/Host client.
import { createHash } from 'node:crypto';
import { readFile, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// Exact source allowlist. Historical snapshots remain pinned unchanged;
// the PR1 candidate is an additional, explicitly qualified snapshot.
// Command/Graph dependencies must match the selected snapshot exactly.
export const WORKBENCH_HEAD = '9a290dc61f585dfbf292e9032e5c5bbbad04351a';
export const WORKBENCH_MAIN_BLOB = '2a65a9f70245068bf2455248d98d280b382b01e4';
export const WORKBENCH_CURRENT_HEAD = 'c55ad2285268533f5f1c90fbc9fe766bae57f009';
export const WORKBENCH_CURRENT_MAIN_BLOB = 'cc2644e5a9167dbc3a0b5368ff270276a2ba1b67';
// Current-main consumer pin for the generated Workbench browser gate.
export const WORKBENCH_MAIN_CONSUMER_HEAD = 'a97046d513eabdada86542e95553eaf450173c3e';
export const WORKBENCH_MAIN_CONSUMER_BLOB = '11815ab583dbcf6bb28baab83d7854389c1043be';
// #1124 PR1 candidate: retain historical evidence and reject unknown revisions.
export const WORKBENCH_PR1_HEAD = 'dc7b44750279d8f9e4c4e4b797c054b865021c1a';
export const WORKBENCH_PR1_BLOB = '9582c85db4c27c1f89d8594f5b212984d755c9c0';
// Exact native Workbench revision verified by the ordinary WebView2 consumer
// (#5025, run 43706898173). Generated PoC B is independently requalified;
// the source closure is not inferred from whichever main branch is checked out.
export const WORKBENCH_NATIVE_HEAD = '646dc64f746377c73c28d5112dc5c0793af4018c';
export const WORKBENCH_NATIVE_MAIN_BLOB = 'bdcceb73e6113c15162637b3ef5909252459a9fe';
const WORKBENCH_NATIVE_CLOSURE = Object.freeze({
  'reference/tei-studio-editor/editor.ts': '146c4fb631a55913a3f0e0aeb82043096f5b118e',
  'reference/tei-studio-editor/codemirror.ts': '61dddbc2df6708830e86d344782dec7207463bec',
  'reference/tei-studio-editor/codemirror-coordinates.ts': '686a54a685e0078975623e2ed130b2c33f33bc89',
  'cmd/tei-studio/assets/client.mjs': '2153f2ad67387032487763d68dec23aa016776fe',
  'reference/tei-studio-workbench/presentation.ts': '034e983aa9ba85009cfacbd47d67239b12807c46',
  'reference/tei-studio-workbench/inspector-selection.ts': 'e6b2d53d6bcf69c04bb4976ea33a483407f856d8',
  'reference/tei-studio-workbench/pin-reader.ts': 'bf8e1af9cd583fe115d6089ab6fe6b6c119c8c2b',
  'reference/tei-studio-workbench/pin-state.ts': 'cec97c75f92b406435eac0ac60cc679ec5f36aa3',
  'reference/tei-studio-workbench/keyboard.ts': 'fdf5cc9d619fcf3a187a19342af6edba925ddb61',
  'reference/tei-studio-workbench/package.json': '55c30d71161b0318f33313389a6455348916a771',
  'reference/tei-studio-workbench/package-lock.json': '0dc26032126a8a3ab5ed874d3d47d9cd550aa475',
});
// New source revision: generated Inspector is imported by the production entry.
// This is a candidate closure until the exact-head Windows Consumer qualifies it;
// historical native and earlier pins remain byte-for-byte unchanged.
export const WORKBENCH_GENERATED_READER_HEAD = '648cfa983639b6e716b9d47dbf4d154c8f38e5fb';
export const WORKBENCH_GENERATED_READER_MAIN_BLOB = 'b9927b2d4b2b18b13cd905fc0bdcc03f656d0df6';
const WORKBENCH_GENERATED_READER_CLOSURE = Object.freeze({
  ...WORKBENCH_NATIVE_CLOSURE,
  'reference/tei-studio-workbench/presentation.ts': 'a31dc45024725a529a6956d896ffd67ebdd2dd84',
  'reference/tei-studio-workbench/inspection-reader.generated.ts': '5ae1d69a41cc71300d322ee95909640c70d2cb9e',
  'reference/tei-studio-workbench/inspection-limit-labels.ts': '0584b591ba6a48d72e355d2cf67b92abc5b040fe',
});
// Same main.ts, new generated Reader: the contract alone added a required
// response field (#4583). The earlier pin keeps its exact closure and now
// rejects this revision; this pin qualifies only the new generated part.
export const WORKBENCH_REQUIRED_FIELDS_READER_HEAD = '1d442ce88c4b51240c53d92331064e8c8a039d1f';
const WORKBENCH_REQUIRED_FIELDS_READER_CLOSURE = Object.freeze({
  ...WORKBENCH_GENERATED_READER_CLOSURE,
  'reference/tei-studio-workbench/inspection-reader.generated.ts': '2ea1ab908931101db1c439302235d57a9f18654e',
});
// Enabling Pin Inspector regression tests changes package.json (the test
// command), which is part of the pinned build/source closure. Preserve every
// historical pin and qualify this new source revision explicitly. The head
// identifies the exact pre-requalification commit whose bytes are pinned.
export const WORKBENCH_PIN_INSPECTION_TESTS_HEAD = '093342e158795514c52e293cfc9abaef99108206';
const WORKBENCH_PIN_INSPECTION_TESTS_CLOSURE = Object.freeze({
  ...WORKBENCH_REQUIRED_FIELDS_READER_CLOSURE,
  'reference/tei-studio-workbench/package.json': 'd48621814bdc690e6da2cfb8a6a26a68dc90653a',
});
// Qualified, explicit new Workbench revision: preserve historical pins and
// bind the new Source-backed draft preview to its exact source, UI assets
// and test entry. This is a source closure identity, not a Writer Grant.
export const WORKBENCH_REQUIRED_PREVIEW_HEAD = '58251bcf61938b585287450ce7949b8ea855b480';
export const WORKBENCH_REQUIRED_PREVIEW_MAIN_BLOB = '557bb1f46755a0233324406b23db942af36e9e26';
const WORKBENCH_REQUIRED_PREVIEW_CLOSURE = Object.freeze({
  ...WORKBENCH_PIN_INSPECTION_TESTS_CLOSURE,
  'reference/tei-studio-workbench/source-locations.ts': '431c11efb09c1a2aa37c5a086501cf611fcc0426',
  'reference/tei-studio-workbench/source-locations.test.mjs': '5c776d20b557cf345c5ec17eddf302acdaa4c907',
  'reference/tei-studio-workbench/index.html': 'a9baa5018f83161439c99eacf4f41e2b5004d71a',
  'reference/tei-studio-workbench/style.css': 'b990387707078f8b76e24cab0719c107c176a50d',
});
// Source-evidence display uses a separately pinned Workbench revision; keep
// all earlier browser source and test closures immutable.
export const WORKBENCH_REQUIRED_EVIDENCE_HEAD = '4714f206951c9cad06593d20b312add18fdab232';
export const WORKBENCH_REQUIRED_EVIDENCE_MAIN_BLOB = 'e62ad5ad7e68392f23024ebfdf9c99eb2b05c506';
const WORKBENCH_REQUIRED_EVIDENCE_CLOSURE = Object.freeze({
  ...WORKBENCH_REQUIRED_PREVIEW_CLOSURE,
  'reference/tei-studio-workbench/source-locations.test.mjs': '031c1bad1b0f8a45eec3166541adabf5a630f836',
});

// Additive Source relocation test pin; the prior evidence-display candidate
// remains immutable. This is not a Source Writer or an accepted Edit Grant.
export const WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_HEAD = 'e7509fcce8be6c63506056ddbd6d5eb7c415bd90';
const WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_CLOSURE = Object.freeze({
  ...WORKBENCH_REQUIRED_EVIDENCE_CLOSURE,
  'reference/tei-studio-workbench/source-locations.test.mjs': '116de8ea7a02f80d2ba9fa6733ecaf98723d4be3',
});


// New candidate: foreground opening of an inspected pinned Subject is
// explicit user navigation. Preserve prior qualified Source+closure pins.
// This candidate identifies the exact current-main source snapshot, not a
// Writer Grant, runtime deployment, or Windows WebView2 qualification.
export const WORKBENCH_FOREGROUND_OPEN_HEAD = 'd20f75636d3bc7dc947f1b2d73b4f96399162678';
export const WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB = 'b5cfcd0c6cd714c226cfe58515460890452a6af8';
const WORKBENCH_FOREGROUND_OPEN_CLOSURE = Object.freeze({
  ...WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_CLOSURE,
  'reference/tei-studio-workbench/index.html': 'a5bd1d2aac58e5c607aaa805a975ddcf0891813f',
});

// #6091: new Graph input at an exact source revision; keep all historical
// pins unchanged. Consumer evidence is checked separately.
export const WORKBENCH_OCCURRENCE_HEAD = 'e684fb3b27ef118a50b25789c73c1974c63036ba';

// #4583: conditional read client and its regression test are a new candidate.
export const WORKBENCH_SNAPSHOT_CLIENT_HEAD = '302a7f510699391b9ae2a04883ccd3cf4d3a6851';

// The settings table, value ownership and message delegation were added to the Studio
// read-only projection. client.mjs changed with them, so this revision needs its own
// pin; the earlier snapshot-client pin still records exactly what it qualified.
export const WORKBENCH_SETTINGS_DELEGATION_HEAD = 'b885afecd7b6e063135e4d639d91b11a25d7deb4';
const WORKBENCH_SNAPSHOT_CLIENT_CLOSURE = Object.freeze({
  ...WORKBENCH_FOREGROUND_OPEN_CLOSURE,
  'cmd/tei-studio/assets/client.mjs': '688a7bb2214298355c63608d5565e33d6f727f56',
  'reference/tei-studio-workbench/package.json': '8bb0a0e49bcfa470b696156f71720e12e1c10625',
  'reference/tei-studio-workbench/snapshot-client.test.mjs': 'ee652eba3f0ece4911e0d531525a3e945cb61635',
});

// #4583: Review / Accept / Lookup of one required cell through Shared
// Acceptance. A new candidate; every earlier pin stays immutable. The
// closure identifies source bytes, not a Writer Grant (that is the Host's).
export const WORKBENCH_REQUIRED_SAVE_HEAD = 'd2783db086178ed764501ff8a2c1d56cb2a452ae';
export const WORKBENCH_REQUIRED_SAVE_MAIN_BLOB = 'dc0e65554936f41c5e2833412a8016243a1b6099';
const WORKBENCH_REQUIRED_SAVE_CLOSURE = Object.freeze({
  ...WORKBENCH_SNAPSHOT_CLIENT_CLOSURE,
  'reference/tei-studio-workbench/package.json': '4759ffd270ac5de732c808f9a186f24943cacc3b',
  'reference/tei-studio-workbench/source-locations.test.mjs': '1335cb41fbe518a951199477bc925e04a608a65d',
  'reference/tei-studio-workbench/index.html': 'ba40acc125b99e456542ffd465f49f252b878ee4',
  'reference/tei-studio-workbench/source-save.ts': '7e51265132e57b99bc1ad39cb6c0cd86b2bf8b4b',
  'reference/tei-studio-workbench/source-save.test.mjs': '88cb97bb4bb04a7a08998a93485c52930df52ff7',
});

// The same closure as the snapshot-client candidate, with the client source this
// revision actually wrote. Nothing else moved, so nothing else is re-pinned.
const WORKBENCH_SETTINGS_DELEGATION_CLOSURE = Object.freeze({
  ...WORKBENCH_SNAPSHOT_CLIENT_CLOSURE,
  'cmd/tei-studio/assets/client.mjs': 'a5fe8c6d9e2510ba769ed1e5127aa0712637d886',
});

// Combined required-cell save and settings-delegation sources.
export const WORKBENCH_REQUIRED_SAVE_SETTINGS_HEAD = '9c36492796eff9e35631a9d45439399c1648a727';
const WORKBENCH_REQUIRED_SAVE_SETTINGS_CLOSURE = Object.freeze({
  ...WORKBENCH_REQUIRED_SAVE_CLOSURE,
  'cmd/tei-studio/assets/client.mjs': 'a5fe8c6d9e2510ba769ed1e5127aa0712637d886',
});

// #7410: the same closure with the client source that registers the
// GraphProjection read projection. Nothing else moved — main.ts, command.ts,
// responses.ts and graph.ts keep the blobs the settings pin holds — so only
// the client source is re-pinned, per the documented new-pin flow.
export const WORKBENCH_GRAPH_PROJECTION_HEAD = '8ce5db2e9582f6cd32ce84c665ca7501a5cb929a';
// The exact-head commit that qualified the ViewRecipes client revision.
export const WORKBENCH_VIEW_RECIPES_HEAD = '16f10cbefafbf8800d5525907220f75b8369c917';
export const WORKBENCH_GRAPH_PROJECTION_CLOSURE = Object.freeze({
  ...WORKBENCH_REQUIRED_SAVE_SETTINGS_CLOSURE,
  'cmd/tei-studio/assets/client.mjs': 'd6efdaa62c202c679faed6da6281b5d3d7f8570b',
});

// #7800: the same closure with the client source that registers the
// ViewRecipes read projection. Nothing else moved — main.ts, command.ts,
// responses.ts and graph.ts keep the blobs the GraphProjection pin holds — so
// only the client source is re-pinned, per the documented new-pin flow.
export const WORKBENCH_VIEW_RECIPES_CLOSURE = Object.freeze({
  ...WORKBENCH_GRAPH_PROJECTION_CLOSURE,
  'cmd/tei-studio/assets/client.mjs': 'd487f9e444f509e0d79cede6bcb0c7082018a9ad',
});
// The settings design view: the client source that registers the
// SettingsDesignView read projection beside SettingsProjection, the index.html
// section that hosts the settings table, the package manifest that runs the
// view's tests, and the main.ts that wires the screen to the client. command,
// responses and graph are untouched — so the moved sources are re-pinned, per
// the documented new-pin flow. Measured on feat/studio-settings-owner-mark
// (the commit that adds the SettingsDesignView bridge method and screen).
export const WORKBENCH_SETTINGS_DESIGN_VIEW_HEAD = 'fb4eff14a1fcd2a15f5ac25e3ecbaf1d86e2d78a';
export const WORKBENCH_SETTINGS_DESIGN_VIEW_MAIN_BLOB = '9189052ef9c387f9681554cc16298f2134087612';
const WORKBENCH_SETTINGS_DESIGN_VIEW_CLOSURE = Object.freeze({
  ...WORKBENCH_VIEW_RECIPES_CLOSURE,
  'cmd/tei-studio/assets/client.mjs': '7c977affe448a24658db2c1486e43f76109ef91c',
});

// #7909: the Workbench section that displays the standard-recipe status
// (`ViewRecipes`). The section changes index.html and main.ts, and reads the
// report through presentation.ts, so index.html and presentation.ts are
// re-pinned and mainBlob carries the section's main.ts — the revision lookup
// matches the source blob. The client source keeps the bytes the design-view
// pin holds.
const WORKBENCH_RECIPES_SECTION_MAIN_BLOB = '5b6913fbbae782d8b9560d3c7f7fb5850bfc82a5';
export const WORKBENCH_RECIPES_SECTION_HEAD = '252b41ebf3c7a36956f0264973ee4e02daeca703';
export const WORKBENCH_RECIPES_SECTION_CLOSURE = Object.freeze({
  ...WORKBENCH_SETTINGS_DESIGN_VIEW_CLOSURE,
  'reference/tei-studio-workbench/index.html': 'a06ecbe9c10a1263b4cc03e54642a9207fece7c0',
  'reference/tei-studio-workbench/presentation.ts': '9f8288fa6ced04147ba49da0ff5da5f5c4ae84c5',
});

// The settings table's section on top of the recipes section: the section's
// main.ts with the settings wiring added (the loadSettingsDesignView listener
// and its Client method), and the index.html with the settings table section
// beside the recipes section. The client, presentation and package keep the
// bytes the recipes-section pin holds. The newest pin: the current checkout
// qualifies it as-is.
export const WORKBENCH_SETTINGS_TABLE_SECTION_MAIN_BLOB = '9189052ef9c387f9681554cc16298f2134087612';
export const WORKBENCH_SETTINGS_TABLE_SECTION_HEAD = '8b9e520e204b5191fea5463332344efadae58f23';
export const WORKBENCH_SETTINGS_TABLE_SECTION_CLOSURE = Object.freeze({
  ...WORKBENCH_RECIPES_SECTION_CLOSURE,
  'reference/tei-studio-workbench/index.html': 'b2eeb7e07462278b08fe3089817aeb03d407e24b',
  'reference/tei-studio-workbench/package.json': 'e6b4a2bd7b94d85da32aa0f1c3d24107389525ba',
});

// The recipes section carrying the surface rule v2/v7 fields on top of the
// settings table section: the section's main.ts renders the replacements,
// conflicts, gaps and nextStep the rule reports, and presentation.ts reads
// them (copying the rule's readings, never resolving a conflict). index.html
// and the client keep the bytes the settings-table pin holds. The newest pin:
// the current checkout qualifies it as-is.
export const WORKBENCH_RECIPES_V7_FIELDS_MAIN_BLOB = 'dec9a8c746ff4ceaae599eb1002550ef89bcd371';
export const WORKBENCH_RECIPES_V7_FIELDS_HEAD = '72b6e6efe0a8c6681f558d5e2ecd63a5895a5ae6';
export const WORKBENCH_RECIPES_V7_FIELDS_CLOSURE = Object.freeze({
  ...WORKBENCH_SETTINGS_TABLE_SECTION_CLOSURE,
  'reference/tei-studio-workbench/presentation.ts': '1d801e300f56d3d7da3881bb23a1f6dc27abaf62',
});

// The standard-recipe section reading the CLI's two scopes (one application and
// the whole Workspace): the section's main.ts offers both, presentation.ts
// carries the report's scope counts and a proposal's applications, and the
// client source names the whole-Workspace call. index.html keeps the bytes the
// settings-table pin holds. The newest pin: the current checkout qualifies it.
export const WORKBENCH_RECIPES_WORKSPACE_SCOPE_MAIN_BLOB = '8ad7181fa481d49da17ec49d16edbf3dc5109a74';
export const WORKBENCH_RECIPES_WORKSPACE_SCOPE_HEAD = '3dacce0f3fbc9ac8774aeba3130853994efd10b5';
export const WORKBENCH_RECIPES_WORKSPACE_SCOPE_CLOSURE = Object.freeze({
  ...WORKBENCH_RECIPES_V7_FIELDS_CLOSURE,
  'reference/tei-studio-workbench/presentation.ts': '3b56a5ca2f443f2f28f22b94da10c6fa3c33267b',
  'cmd/tei-studio/assets/client.mjs': 'a71ef73ab523162ffb8f2d3ebed812bb7bfdddff',
});

// #1127 F7: the recipes composition section now keeps each composition's
// Application and diagnoses a repeated (Application, Data). That changes the
// Workbench source, so it is a new exact source revision: historical pins stay
// byte-for-byte unchanged, and only presentation.ts differs from the
// workspace-scope revision.
export const WORKBENCH_RECIPES_COMPOSITION_APPLICATION_HEAD = '260ea37fd2ebdf57ebdd3a95ed3c4af890210a2f';
export const WORKBENCH_RECIPES_COMPOSITION_APPLICATION_MAIN_BLOB = '80922ef2d4e0b5c3b71cb87c12a49973b94ca315';
export const WORKBENCH_RECIPES_COMPOSITION_APPLICATION_CLOSURE = Object.freeze({
  ...WORKBENCH_RECIPES_WORKSPACE_SCOPE_CLOSURE,
  'reference/tei-studio-workbench/presentation.ts': 'd798173a5457d0f2e1e03356ed7d556b0b562e31',
});

// #8350: an Accept or Lookup answer that settles nothing is now unknown, not
// "not saved". Historical pins stay byte-for-byte unchanged.
export const WORKBENCH_UNKNOWN_ANSWER_HEAD = '06abf3c1a9368acb64f98bd728a8a4975a1d940d';
export const WORKBENCH_UNKNOWN_ANSWER_MAIN_BLOB = 'e756337ec11c0fe78325fbb8e1e80c8a1e09e3a6';
export const WORKBENCH_UNKNOWN_ANSWER_CLOSURE = Object.freeze({
  ...WORKBENCH_RECIPES_COMPOSITION_APPLICATION_CLOSURE,
  'reference/tei-studio-workbench/source-save.ts': 'e5203607000c6718916168735ca6a74f49188788',
  'reference/tei-studio-workbench/source-save.test.mjs': '4fb309753426220614efc54c794418882920d532',
});

// #8350: the screen now says when an accepted change has no Decision record,
// and what to do about an unknown outcome. Only main.ts differs.
export const WORKBENCH_UNRECORDED_NOTICE_HEAD = 'b12472cdbda410d0df94fa21d86d56077d2b5901';
export const WORKBENCH_UNRECORDED_NOTICE_MAIN_BLOB = 'd24af07e56f5e759a8befea0feb46856023ebdd0';

// #5859: a late save answer no longer drops what the user chose meanwhile.
// Only main.ts differs.
export const WORKBENCH_KEPT_SELECTION_HEAD = 'c697a9de273bd7e3dd58ceec17a795d2ddcc2529';
export const WORKBENCH_KEPT_SELECTION_MAIN_BLOB = '2ea4f3032402a1693c6c008daa7ff7498ff98f40';

// #5859: a late duplicate lookup no longer clears a newer unknown save. Only
// main.ts differs.
export const WORKBENCH_STALE_LOOKUP_HEAD = '1b0cb09c2825f2fce2042c982a4263f72e3d2469';
export const WORKBENCH_STALE_LOOKUP_MAIN_BLOB = 'd2e70cebca2e2ff1cd7e43f05ece2b24cda99c91';

// #4583: the screen refuses a Review or a saved result about another cell than
// the one asked for. main.ts and the save client differ.
export const WORKBENCH_REPLY_CORRELATION_HEAD = 'ee6e2ca2d6536ec6c0bf9aa25f0bd6778df06962';
export const WORKBENCH_REPLY_CORRELATION_MAIN_BLOB = '4c6a79a1048df9622acf44d161128023d6e87078';
export const WORKBENCH_REPLY_CORRELATION_CLOSURE = Object.freeze({
  ...WORKBENCH_UNKNOWN_ANSWER_CLOSURE,
  'reference/tei-studio-workbench/source-save.ts': '29bbab83fe57dd60c924559ae4fc049c1f061ddc',
  'reference/tei-studio-workbench/source-save.test.mjs': '619efe5db220a4282bd798aa5f755fc1861d5e18',
});

export const WORKBENCH_PINS = Object.freeze([
  Object.freeze({head: WORKBENCH_HEAD, mainBlob: WORKBENCH_MAIN_BLOB,
    commandHead: '26f47772ed49f5c4a9e1c50026c335783bc5e153',
    commandBlob: '4e0d5484f82944d5b7d3b0b8431f3a9a1eaa7081'}),
  Object.freeze({head: WORKBENCH_CURRENT_HEAD, mainBlob: WORKBENCH_CURRENT_MAIN_BLOB,
    commandHead: '01f5022240fd86c6ac38c1107310e299a1615b48',
    commandBlob: '6c6ee81288c9857ca2f1c282639ba49f059f5535',
    responsesBlob: '9fa305e227bee96b66002362121db3878e92327d'}),
  Object.freeze({head: WORKBENCH_MAIN_CONSUMER_HEAD, mainBlob: WORKBENCH_MAIN_CONSUMER_BLOB,
    commandHead: 'a97046d513eabdada86542e95553eaf450173c3e',
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6'}),
  Object.freeze({head: WORKBENCH_PR1_HEAD, mainBlob: WORKBENCH_PR1_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6'}),
  Object.freeze({head: WORKBENCH_NATIVE_HEAD, mainBlob: WORKBENCH_NATIVE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_NATIVE_CLOSURE}),
  Object.freeze({head: WORKBENCH_GENERATED_READER_HEAD,
    mainBlob: WORKBENCH_GENERATED_READER_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_GENERATED_READER_CLOSURE}),
  Object.freeze({head: WORKBENCH_REQUIRED_FIELDS_READER_HEAD,
    mainBlob: WORKBENCH_GENERATED_READER_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_REQUIRED_FIELDS_READER_CLOSURE}),
  Object.freeze({head: WORKBENCH_PIN_INSPECTION_TESTS_HEAD,
    mainBlob: WORKBENCH_GENERATED_READER_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_PIN_INSPECTION_TESTS_CLOSURE}),
  Object.freeze({head: WORKBENCH_REQUIRED_PREVIEW_HEAD,
    mainBlob: WORKBENCH_REQUIRED_PREVIEW_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_REQUIRED_PREVIEW_CLOSURE}),
  Object.freeze({head: WORKBENCH_REQUIRED_EVIDENCE_HEAD,
    mainBlob: WORKBENCH_REQUIRED_EVIDENCE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_REQUIRED_EVIDENCE_CLOSURE}),
  Object.freeze({head: WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_HEAD,
    mainBlob: WORKBENCH_REQUIRED_EVIDENCE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_REQUIRED_EVIDENCE_SOURCE_RELOCATION_CLOSURE}),
  Object.freeze({head: WORKBENCH_FOREGROUND_OPEN_HEAD,
    mainBlob: WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: '436c7d07c56802dbbc6d1dfeb1251470fca75cf6',
    closureBlobs: WORKBENCH_FOREGROUND_OPEN_CLOSURE}),
  Object.freeze({head: WORKBENCH_OCCURRENCE_HEAD,
    mainBlob: WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_FOREGROUND_OPEN_CLOSURE}),
  Object.freeze({head: WORKBENCH_SNAPSHOT_CLIENT_HEAD,
    mainBlob: WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_SNAPSHOT_CLIENT_CLOSURE}),
  Object.freeze({head: WORKBENCH_SETTINGS_DELEGATION_HEAD,
    mainBlob: WORKBENCH_FOREGROUND_OPEN_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_SETTINGS_DELEGATION_CLOSURE}),
  Object.freeze({head: WORKBENCH_REQUIRED_SAVE_HEAD,
    mainBlob: WORKBENCH_REQUIRED_SAVE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_REQUIRED_SAVE_CLOSURE}),
  Object.freeze({head: WORKBENCH_REQUIRED_SAVE_SETTINGS_HEAD,
    mainBlob: WORKBENCH_REQUIRED_SAVE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_REQUIRED_SAVE_SETTINGS_CLOSURE}),
  Object.freeze({head: WORKBENCH_GRAPH_PROJECTION_HEAD,
    mainBlob: WORKBENCH_REQUIRED_SAVE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_GRAPH_PROJECTION_CLOSURE}),
  // ViewRecipes read projection: the same Workbench sources with the client
  // that names viewRecipes. One derivation, one coverage rank, no grant.
  Object.freeze({head: WORKBENCH_VIEW_RECIPES_HEAD,
    mainBlob: WORKBENCH_REQUIRED_SAVE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_VIEW_RECIPES_CLOSURE}),
  Object.freeze({head: WORKBENCH_SETTINGS_DESIGN_VIEW_HEAD,
    mainBlob: 'dc0e65554936f41c5e2833412a8016243a1b6099',
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_SETTINGS_DESIGN_VIEW_CLOSURE}),
  // The recipes-section pin is the newest candidate: the Workbench section
  // that displays the standard-recipe status. It re-pins index.html and
  // presentation.ts, and its mainBlob is the section's main.ts; the client
  // source keeps the bytes the design-view pin holds.
  Object.freeze({head: WORKBENCH_RECIPES_SECTION_HEAD,
    mainBlob: WORKBENCH_RECIPES_SECTION_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_RECIPES_SECTION_CLOSURE}),
  // The settings table's section on top of the recipes section: the section's
  // main.ts with the settings wiring added, and the index.html with the
  // settings table section beside the recipes section. The client,
  // presentation and package keep the bytes the recipes-section pin holds.
  // The newest pin: the current checkout qualifies it as-is.
  Object.freeze({head: WORKBENCH_SETTINGS_TABLE_SECTION_HEAD,
    mainBlob: WORKBENCH_SETTINGS_TABLE_SECTION_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_SETTINGS_TABLE_SECTION_CLOSURE}),
  // The recipes v7-fields pin is the newest candidate: the recipes section's
  // main.ts with the replacements/conflicts/gaps/nextStep rendering added, and
  // presentation.ts reading those fields (copying the rule's readings, never
  // resolving a conflict). index.html, the client and package keep the bytes
  // the settings-table pin holds. The checkout qualifies it as-is.
  Object.freeze({head: WORKBENCH_RECIPES_V7_FIELDS_HEAD,
    mainBlob: WORKBENCH_RECIPES_V7_FIELDS_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_RECIPES_V7_FIELDS_CLOSURE}),
  // The whole-Workspace scope pin is the newest candidate: the section offers
  // both scopes, presentation.ts carries the scope counts and the proposal's
  // applications, and the client names the whole-Workspace call. The checkout
  // qualifies it as-is.
  Object.freeze({head: WORKBENCH_RECIPES_WORKSPACE_SCOPE_HEAD,
    mainBlob: WORKBENCH_RECIPES_WORKSPACE_SCOPE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_RECIPES_WORKSPACE_SCOPE_CLOSURE}),
  Object.freeze({head: WORKBENCH_RECIPES_COMPOSITION_APPLICATION_HEAD,
    mainBlob: WORKBENCH_RECIPES_COMPOSITION_APPLICATION_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_RECIPES_COMPOSITION_APPLICATION_CLOSURE}),
  Object.freeze({head: WORKBENCH_UNKNOWN_ANSWER_HEAD,
    mainBlob: WORKBENCH_UNKNOWN_ANSWER_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_UNKNOWN_ANSWER_CLOSURE}),
  Object.freeze({head: WORKBENCH_UNRECORDED_NOTICE_HEAD,
    mainBlob: WORKBENCH_UNRECORDED_NOTICE_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_UNKNOWN_ANSWER_CLOSURE}),
  Object.freeze({head: WORKBENCH_KEPT_SELECTION_HEAD,
    mainBlob: WORKBENCH_KEPT_SELECTION_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_UNKNOWN_ANSWER_CLOSURE}),
  Object.freeze({head: WORKBENCH_STALE_LOOKUP_HEAD,
    mainBlob: WORKBENCH_STALE_LOOKUP_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_UNKNOWN_ANSWER_CLOSURE}),
  Object.freeze({head: WORKBENCH_REPLY_CORRELATION_HEAD,
    mainBlob: WORKBENCH_REPLY_CORRELATION_MAIN_BLOB,
    commandHead: WORKBENCH_MAIN_CONSUMER_HEAD,
    commandBlob: 'bb56f3dba6387f7d9bf9604de9b519fb68feb50d',
    responsesBlob: 'e1fa0d6b8e07af1158416d6c6d2469a408f64495',
    graphBlob: 'af8b16e88fd9a065446a2c7663098a15bb0da760',
    closureBlobs: WORKBENCH_REPLY_CORRELATION_CLOSURE}),
]);
const graphImport = 'import { mountReadonlyGraph } from "../tei-studio-graph/graph.ts";\n';
const commandImport = 'import { mountCommandPanel } from "../tei-studio-command/command.ts";\n';
const generatedImport = 'import { mountReadonlyGraph, mountCommandPanel } from "../../tools/reference-studio-static-composition/generated/ui.generated.mjs";\n';
const hash = data => createHash('sha256').update(data).digest('hex');

export function gitBlobSHA(text) {
  // Git stores normalized LF text even when a Windows checkout materializes CRLF.
  const normalized = text.replaceAll('\r\n', '\n');
  return createHash('sha1').update('blob ' + Buffer.byteLength(normalized) + '\0').update(normalized).digest('hex');
}
// This historical Host client is stored with BOM and mixed CRLF/LF bytes in
// Git. Normalizing it would no longer validate the actual committed blob.
function exactGitBlobSHA(text) {
  return createHash('sha1').update('blob ' + Buffer.byteLength(text) + '\0').update(text).digest('hex');
}
export function inspectWorkbenchImports(source) {
  if (source.includes('ui.generated.mjs')) throw new Error('workbench_already_connected');
  for (const entry of [graphImport, commandImport]) {
    if (source.split(entry).length !== 2) throw new Error('workbench_import_missing_or_duplicate');
  }
  return true;
}
export function pinnedWorkbenchRevision(source, graphSource) {
  const blob = gitBlobSHA(source);
  // Source-only lookup identifies the latest candidate, not its qualification.
  const matched = WORKBENCH_PINS.findLast(pin => pin.mainBlob === blob);
  if (!matched) throw new Error('workbench_revision_mismatch');
  if (graphSource === undefined || !matched.graphBlob) return matched;
  // The same main.ts can have multiple Graph revisions. Select the newest
  // candidate for the actual Graph bytes, then still verify its entire closure.
  const graphBlob = gitBlobSHA(graphSource);
  const exact = WORKBENCH_PINS.findLast(pin => pin.mainBlob === blob && pin.graphBlob === graphBlob);
  if (!exact) throw new Error('graph_revision_mismatch');
  return exact;
}
// Verify actual source assets in the snapshot, not only their documented
// commit labels. The new Workbench requires Command's context-aware API.
export function inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource, closureSources) {
  if (!WORKBENCH_PINS.includes(pin)) throw new Error('workbench_revision_mismatch');
  if (gitBlobSHA(commandSource) !== pin.commandBlob)
    throw new Error('command_revision_mismatch');
  if (pin.responsesBlob && gitBlobSHA(responsesSource ?? '') !== pin.responsesBlob)
    throw new Error('responses_revision_mismatch');
  if (pin.graphBlob && gitBlobSHA(graphSource ?? '') !== pin.graphBlob)
    throw new Error('graph_revision_mismatch');
  if (pin.closureBlobs) {
    // Missing or unexpected files are not an acceptable replacement for the
    // exact browser source + build-lock closure qualified with this candidate.
    const expected = Object.keys(pin.closureBlobs).sort();
    if (!closureSources ||
        Object.keys(closureSources).sort().join('\\0') !== expected.join('\\0'))
      throw new Error('workbench_closure_missing_or_extra');
    for (const path of expected) {
      // The committed client.mjs has mixed line endings; compare its exact
      // source bytes, not the line-ending-normalized Workbench TS digest.
      const actualBlob = path === 'cmd/tei-studio/assets/client.mjs'
        ? exactGitBlobSHA(closureSources[path]) : gitBlobSHA(closureSources[path]);
      if (typeof closureSources[path] !== 'string' ||
          actualBlob !== pin.closureBlobs[path])
        throw new Error('workbench_closure_revision_mismatch:' + path);
    }
  }
  return true;
}
export function connectWorkbenchSource(source) {
  // Do not accept pin:false or any other request to skip source validation.
  if (arguments.length !== 1) throw new Error('workbench_pin_override_forbidden');
  source = source.replaceAll('\r\n', '\n');
  pinnedWorkbenchRevision(source);
  inspectWorkbenchImports(source);
  // Only these two import lines differ. The read-only Host envelope,
  // workspace allowlist and response-generation guards stay untouched.
  return source.replace(graphImport, generatedImport).replace(commandImport, '');
}
export function inspectGeneratedAssets(moduleSource, declarations, provenance) {
  if (provenance.generatedSha256 !== hash(moduleSource) ||
      provenance.declarationsSha256 !== hash(declarations))
    throw new Error('generated_asset_digest_mismatch');
  if (provenance.reference !== 'tei-studio-poc-b-reference-v0' ||
      provenance.uiContributions?.map(v => v.slot).join(',') !== 'commands,graph')
    throw new Error('invalid_generated_contributions');
  for (const symbol of ['mountCommandPanel', 'mountReadonlyGraph']) {
    if (!moduleSource.includes('export const ' + symbol + ' = ') ||
        !declarations.includes('export { ' + symbol + ' } from '))
      throw new Error('generated_mount_export_missing');
  }
  return true;
}

async function main() {
  const mainPath = process.argv[2];
  if (!mainPath || process.argv.length !== 3)
    throw new Error('usage: node connect-workbench.mjs /SNAPSHOT/reference/tei-studio-workbench/main.ts');
  const sourcePath = resolve(mainPath);
  if (sourcePath.split(/[\\/]/).at(-1) !== 'main.ts')
    throw new Error('expected_original_workbench_main');
  const outputPath = join(dirname(sourcePath), 'main.generated.ts');
  const generatedDir = resolve(dirname(sourcePath), '../../tools/reference-studio-static-composition/generated');
  const [original, moduleSource, declarations, rawMeta] = await Promise.all([
    readFile(sourcePath, 'utf8'),
    readFile(join(generatedDir, 'ui.generated.mjs'), 'utf8'),
    readFile(join(generatedDir, 'ui.generated.d.mts'), 'utf8'),
    readFile(join(generatedDir, 'ui.provenance.json'), 'utf8'),
  ]);
  const preliminary = pinnedWorkbenchRevision(original);
  const graphSource = preliminary.graphBlob
    ? await readFile(resolve(dirname(sourcePath), '../tei-studio-graph/graph.ts'), 'utf8')
    : undefined;
  const pin = pinnedWorkbenchRevision(original, graphSource);
  const commandSource = await readFile(
    resolve(dirname(sourcePath), '../tei-studio-command/command.ts'), 'utf8');
  const responsesSource = pin.responsesBlob
    ? await readFile(join(dirname(sourcePath), 'responses.ts'), 'utf8')
    : undefined;
  const closureSources = pin.closureBlobs
    ? Object.fromEntries(await Promise.all(Object.keys(pin.closureBlobs).map(async path =>
        [path, await readFile(resolve(dirname(sourcePath), '../..', path), 'utf8')])))
    : undefined;
  inspectPinnedDependencies(pin, commandSource, responsesSource, graphSource, closureSources);
  inspectGeneratedAssets(moduleSource, declarations, JSON.parse(rawMeta));
  const connected = connectWorkbenchSource(original);
  let existing;
  try { existing = await readFile(outputPath, 'utf8'); }
  catch (error) { if (error.code !== 'ENOENT') throw error; }
  if (existing !== undefined && existing !== connected)
    throw new Error('derived_workbench_output_conflict');
  if (existing === undefined) await writeFile(outputPath, connected, { flag: 'wx' });
  console.log('workbench_adapter_pass', pin.head, hash(connected));
}
if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch(error => { console.error(error); process.exitCode = 1; });
}
