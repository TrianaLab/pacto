// node --test (the gate leg, Makefile test-browser-functional): the stress leg's total check (e2e/stress.spec.ts
// totalProblems) owes a page that lists part of a homed population a link with no number to its home, judged by the one
// home rule (onHome). It once tested an address against homeRx, a regex over page keys, and found no link leading
// anywhere; this holds the rule to the addresses a page really carries, so the check can pass and can fail.
import test from 'node:test';
import assert from 'node:assert/strict';
import { onHome } from './fact-divergence-lib.mjs';

test('onHome judges addresses and links as the page carries them', () => {
  assert.equal(onHome('#/audit', '#/audit?obj=a,b&show=all&back=x'), true);
  assert.equal(onHome('#/', 'http://127.0.0.1/index.html?live=0#/?show=all&lens=security'), true);
  assert.equal(onHome('#/audit', '#/teams/payments'), false);
  assert.equal(onHome('#/', '#/audit'), false);
});
