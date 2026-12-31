// node --test (the gate leg, Makefile test-browser-functional): the stress leg's total check (e2e/stress.spec.ts
// totalProblems) owes a page that lists part of a homed population a link with no number to its home, judged by the one
// home rule (onHome). It once tested an address against homeRx, a regex over page keys, and found no link leading
// anywhere; this holds the rule to the addresses a page really carries, so the check can pass and can fail.
import test from 'node:test';
import assert from 'node:assert/strict';
import { onHome, judge, wordedKey } from './fact-divergence-lib.mjs';

test('onHome judges addresses and links as the page carries them', () => {
  assert.equal(onHome('#/audit', '#/audit?obj=a,b&show=all&back=x'), true);
  assert.equal(onHome('#/', 'http://127.0.0.1/index.html?live=0#/?show=all&lens=security'), true);
  assert.equal(onHome('#/audit', '#/teams/payments'), false);
  assert.equal(onHome('#/', '#/audit'), false);
});

// rule 8, worded figures: "Who follows it" over the services with a Stage on the ladder's environments (ladders.services,
// the figure before 2026-12-31) fails; the same words over ladders.followers pass; a figure worded otherwise is free
test('a figure worded as followers reads ladders.followers', () => {
  const fig = (key, where, sent = '') => ({ key, at: '', of: '', val: '', text: '3', n: 3, unknown: false, loading: false, comp: 'heading', where, sent, sec: '' });
  const page = (f) => [{ route: '#/build/path', obs: { landed: '#/build/path', figs: [f], ...Object.fromEntries(['lists', 'factLists', 'words', 'waiting', 'status', 'acts', 'writes', 'nones', 'unnamed', 'idents', 'strays', 'stateWords', 'lenses', 'canvasGroups', 'canvasMarks', 'struck', 'chips', 'minScores', 'decides', 'pristine', 'nexts', 'repeats', 'toasts'].map((k) => [k, []])) }, served: {} }];
  const r8 = (f) => judge(page(f)).filter((v) => v.a === 8 && /worded/.test(v.seen));
  assert.equal(r8(fig('ladders.services', 'Who follows it')).length, 1);
  assert.equal(r8(fig('services.staged', 'Changes', 'It applies to 3 services that follow the web ladder')).length, 1);
  assert.equal(r8(fig('ladders.followers', 'Who follows it')).length, 0);
  assert.equal(wordedKey(fig('services.staged', 'Stages here')), null);
});
