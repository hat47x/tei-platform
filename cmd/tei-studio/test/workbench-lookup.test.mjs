// An answer to an old lookup must not settle a newer unknown save (#5859).
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const asset = await readFile(new URL('../assets/workbench/main.js', import.meta.url), 'utf8');
const source = /^async function lookupRequired\(\) \{[\s\S]*?^\}/m.exec(asset.replaceAll('\r\n', '\n'))[0];

// Runs the built lookupRequired with its collaborators replaced.
function screen() {
  const answers = [];
  const shown = [];
  const hidden = {hidden: false};
  const run = new Function('saveClient', 'element', 'showSaveStatus', 'showAccepted',
    'reloadAfterSave', 'describeFailure', `
    let unknownAccept = null;
    ${source}
    return {lookupRequired, set: value => { unknownAccept = value; }, get: () => unknownAccept};
  `)({lookup: () => new Promise(resolve => answers.push(resolve))}, () => hidden,
    text => shown.push(text), () => shown.push('accepted'), async () => {}, () => '');
  return {...run, answers, shown, hidden};
}

const notRecorded = {ok: true, value: {state: 'not-recorded'}};
const accepted = {ok: true, value: {state: 'accepted', saved: {}}};
const unknown = fingerprint => ({workspaceID: 'w', candidateFingerprint: fingerprint});

test('one lookup settles the unknown save it asked about', async () => {
  const s = screen();
  s.set(unknown('a'));
  const lookup = s.lookupRequired();
  s.answers[0](notRecorded);
  await lookup;
  assert.equal(s.get(), null);
  assert.equal(s.hidden.hidden, true);
});

test('a late duplicate lookup leaves a newer unknown save alone', async () => {
  for (const late of [accepted, notRecorded, {ok: false, failure: {code: 'X'}}]) {
    const s = screen();
    s.set(unknown('a'));
    const first = s.lookupRequired();
    const second = s.lookupRequired();
    s.answers[0](notRecorded);
    await first;
    const newer = unknown('b');
    s.set(newer);
    s.hidden.hidden = false;
    const before = s.shown.length;
    s.answers[1](late);
    await second;
    assert.equal(s.get(), newer);
    assert.equal(s.hidden.hidden, false);
    assert.equal(s.shown.length, before);
  }
});
