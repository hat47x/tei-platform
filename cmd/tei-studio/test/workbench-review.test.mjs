// A late Review answer and an old save receipt must not speak for what is on screen (#4583).
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const asset = (await readFile(new URL('../assets/workbench/main.js', import.meta.url), 'utf8')).replaceAll('\r\n', '\n');
const built = name => new RegExp(`^(?:async )?function ${name}\\([\\s\\S]*?^\\}`, 'm').exec(asset)[0];

// Runs the built functions with their collaborators replaced.
function screen() {
  const answers = [];
  const status = {textContent: '', dataset: {}};
  const review = {hidden: true, textContent: ''};
  const run = new Function('saveClient', 'element', 'currentRequiredContext', 'clearRequiredReview',
    'requiredChangeTarget', 'inspectedSnapshot', 'syncAcceptButton', 'describeFailure', `
    let reviewSerial = 0, reviewedChange = null, acceptInFlight = false, unknownAccept = null;
    const context = {workspaceID: 'w'};
    currentRequiredContext = () => context;
    ${built('showSaveStatus')}
    ${built('reviewRequired')}
    ${built('showAccepted')}
    return {reviewRequired, showAccepted, showSaveStatus, shown: () => reviewedChange?.change};
  `)({plan: () => new Promise(resolve => answers.push(resolve))},
    id => id === 'required-save-status' ? status : review, null, () => {},
    () => ({}), () => 's', () => {}, () => '');
  return {...run, answers, status};
}

const change = (candidate, acceptable) => ({ok: true, value: {candidate, acceptable, writerGrant: 'granted'}});

test('only the latest Review request answers', async () => {
  for (const [late, latest] of [[true, false], [false, true], [true, true]]) {
    const s = screen();
    const first = s.reviewRequired();
    const second = s.reviewRequired();
    s.answers[1](change('new', latest));
    await second;
    s.answers[0](change('old', late));
    await first;
    assert.equal(s.shown().candidate, 'new');
    assert.equal(s.status.dataset.state, latest ? 'reviewed' : 'refused');
  }
});

test('a save receipt does not outlive its message', () => {
  const s = screen();
  const saved = {sourcePath: 'p', sourceFingerprint: 'f', snapshotFingerprint: 's', attributeId: 'a', required: true};
  s.showAccepted({saved, decisionRecord: 'd'});
  assert.equal(s.status.dataset.savedSourcePath, 'p');
  assert.doesNotMatch(s.status.textContent, /異なります/);
  assert.equal(s.status.dataset.resultBasis, 'accept-response');
  s.showSaveStatus('next', 'refused');
  assert.deepEqual(s.status.dataset, {state: 'refused'});
  // A lookup that reads a later Source says so.
  s.showAccepted({saved}, {sourcePath: 'p', afterFingerprint: 'other'});
  assert.match(s.status.textContent, /異なります/);
  assert.equal(s.status.dataset.resultBasis, 'candidate-lookup');
});
