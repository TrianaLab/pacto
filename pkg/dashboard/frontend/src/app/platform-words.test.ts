// One term per concept on the platform surfaces (#600 M15l): the create goals, the Connect dialog and the
// agent access form say the same words.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { CF_GOALS } from './data/api/arrives.ts';
import { AGENT_LEVELS, agentLevelOf, BANNED, MACHINE, LEXICON, lexiconLint, type PageCopy } from './kit/vocab.ts';
import ConnectDialog from './ConnectDialog.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

describe('platform words', () => {
  it('names connecting a source one way and promises no step count the flow does not have (P13)', () => {
    expect(CF_GOALS.find((g) => g[0] === 'source')![1]).toBe('Connect a data source');
    expect(CF_GOALS.map((g) => g[2]).join(' ')).not.toContain('four short steps');
  });
  it('names agent access and its two levels the same in the Connect dialog, and links to Settings (P9)', () => {
    app = mount(ConnectDialog, { target: document.body, props: { origin: 'https://p.example' } });
    flushSync();
    expect([...document.querySelectorAll('[data-cnscope]')].map((b) => b.textContent)).toEqual(['As granted', 'Read only', 'Propose changes']);
    expect(document.body.textContent).not.toMatch(/access grant|Authoring/);
    // W34 RC58: agent access has one page, Settings › Agents, and every other place links to it
    expect(document.querySelector('a[href="#/build/path/agents"]')).not.toBeNull();
    expect(Object.values(AGENT_LEVELS).map((l) => l[0])).toEqual(['Read only', 'Propose changes']);
    expect(agentLevelOf(['pacto_block_plan'])).toBe('propose');
    expect(agentLevelOf(undefined)).toBe('read');
  });
});

// LEXICON LINT (#600 M16 phase 2): the rules e2e/lexicon.spec.ts runs over every demo route. A page breaks a rule with a
// banned word anywhere, a machine string outside Code or Details, no H1, a first line of 15 words or more or an Oxford
// comma; ladder, gate and Stage stay the product's words.
describe('lexicon lint', () => {
  const page = (o: Partial<PageCopy>): PageCopy => ({ text: '', bare: '', h1: ['Home'], first: 'What waits for the payments team.', ...o });
  const rules = (o: Partial<PageCopy>) => lexiconLint(page({ bare: o.text ?? '', ...o })).map((h) => h.rule);
  // the words are spelt apart so this file never says them
  const I_DP = ['I', 'DP'].join(''), M_UP = ['mock', 'up'].join('');
  it.each([
    [`any ${I_DP}`, 'idp'], ['Hold', 'hold'], ['held at prod', 'hold'], ['Holding 2.2.0', 'hold'], ['Needs attention', 'needs-you'],
    ['Needs someone', 'needs-you'], ['3 things need you', 'needs-you'], [`the ${M_UP}`, 'mock'], ['Add a release check', 'release-check'], ['the release path', 'release-path'],
    ['Confirm placement', 'confirm-placement'], ['Break-glass', 'break-glass'], ['the DRI', 'dri'], ['its successor', 'successor'],
    ['What Pacto did for you', 'did-for-you'], ['Autonomy level', 'autonomy'], ['Explain cause', 'explain-cause'], ['Unclaimed', 'take-ownership'], ['Your preview is ready', 'temporary-environment'], ['Claim the external system stripe', 'take-ownership'],
    ['sha256:abc', 'digest'], ['system:serviceaccount:pacto:agent', 'service-account'], ['run pacto ci init', 'cli'],
    ['pacto_block_plan', 'tool'], ['INTERFACE_ABSENT', 'code'], ['pacto.errorbudget: 12% left', 'gate-id'], ['the pacto.provisionTarget gate', 'gate-id'], ['test, staging, and prod', 'oxford-comma'], ['decide, fix, or review', 'oxford-comma'], ['Uses, Used by, and Calls', 'oxford-comma'],
  ])('%s breaks %s', (text, rule) => expect(rules({ text })).toContain(rule));
  it.each([
    ['a ladder of test then prod'], ['the gate into prod'], ['payments-service in prod is a Stage'], ['test, staging and prod'],
    ['threshold'], ['IdP groups'], ['Pacto mode'], ['OK, Problem or Can\'t tell'], ['HTTP and OCI'], ['household'], ["the service's contract, pinned by digest, and goes"], ['A, B and C, or D'], ['edit pacto.yaml'], ['pacto.lock'], ['see pacto.run'], ['pacto.trianalab.io/gate'], ['pacto.inferred.yaml'], ['demo.pacto.local/payments'], ['registry.pacto.demo%2Fstory'],
  ])('%s breaks nothing', (text) => expect(rules({ text })).toEqual([]));
  it('allows a machine string inside Code or Details, never a banned word', () => {
    expect(rules({ text: 'digest sha256:abc', bare: 'digest' })).toEqual([]);
    expect(rules({ text: 'Hold', bare: '' })).toEqual(['hold']);
  });
  it('needs an H1 and a first line under 15 words', () => {
    expect(rules({ h1: [] })).toEqual(['no-h1']);
    expect(rules({ first: 'one two three four five six seven eight nine ten eleven twelve thirteen fourteen' })).toEqual([]);
    expect(rules({ first: 'one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen' })).toEqual(['first-line']);
  });
  it('keeps ladder, gate and Stage, and the three verdict words', () => {
    expect([LEXICON.ladder[0], LEXICON.gate[0], LEXICON.stage[0], LEXICON.step[0]]).toEqual(['ladder', 'gate', 'Stage', 'Step']);
    expect([LEXICON.ok[0], LEXICON.problem[0], LEXICON.cantTell[0]]).toEqual(['OK', 'Problem', "Can't tell"]);
    for (const [w, line] of Object.values(LEXICON)) expect(lexiconLint(page({ text: `${w}: ${line}`, bare: `${w}: ${line}` })).map((h) => h.rule), w).toEqual([]);
  });
  // removing a ban changes this snapshot, so it shows up in review
  it('R10-24: the person\'s own requests are Your requests on every page', () => {
    expect(rules({ text: 'My requests' })).toContain('your-requests');
    expect(rules({ text: 'Your requests' })).not.toContain('your-requests');
  });
  it('bans exactly these terms', () => {
    expect([...BANNED, ...MACHINE].map(([r, re]) => `${r} ${re}`)).toMatchSnapshot();
  });
});
