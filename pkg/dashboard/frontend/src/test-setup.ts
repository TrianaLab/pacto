import { vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// the page's first script (index.html): the one reader of the host switches and the theme before first paint
new Function(readFileSync(join(__dirname, '../public/host.js'), 'utf8'))();

/**
 * jsdom has no Web Animations API and no matchMedia. Svelte's transitions and
 * animate:flip call element.animate()/getAnimations(), and svelte/motion's
 * prefersReducedMotion calls matchMedia, so without these three stubs any
 * component carrying motion throws in the unit run.
 *
 * The stubs are inert on purpose -- they report "already finished", so a test
 * observes the RESTING DOM. Motion behaviour is proven in a real browser
 * (the Playwright specs in e2e/), never here.
 */
class FinishedAnimation {
  currentTime = 0;
  startTime = 0;
  playbackRate = 1;
  playState = 'finished';
  onfinish: (() => void) | null = null;
  oncancel: (() => void) | null = null;
  finished = Promise.resolve(this);
  effect = { getComputedTiming: () => ({ duration: 0 }), getTiming: () => ({ duration: 0 }) };
  cancel() { this.oncancel?.(); }
  finish() { this.onfinish?.(); }
  play() {}
  pause() {}
  reverse() {}
  commitStyles() {}
  persist() {}
  addEventListener() {}
  removeEventListener() {}
}

if (!Element.prototype.animate) {
  Element.prototype.animate = function () { return new FinishedAnimation() as unknown as Animation; };
}
if (!Element.prototype.getAnimations) {
  Element.prototype.getAnimations = function () { return []; };
}
if (!window.matchMedia) {
  window.matchMedia = ((q: string) => ({
    matches: false,
    media: q,
    onchange: null,
    addEventListener() {},
    removeEventListener() {},
    addListener() {},
    removeListener() {},
    dispatchEvent: () => false,
  })) as unknown as typeof window.matchMedia;
}

// jsdom has no ResizeObserver, which bind:clientWidth uses. Inert: jsdom lays nothing
// out, so every measured width stays 0 and a chart draws no on-bar labels here.
if (!('ResizeObserver' in globalThis)) {
  (globalThis as unknown as { ResizeObserver: unknown }).ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
}

// vi.waitFor gives up after 1s by default, which a loaded runner misses when a case waits
// for a lazily imported view (the fleet map's canvas, a figure) or the first answer. Every
// wait defaults to 4s instead, inside the 5s test timeout so a real failure still reports
// its assertion; a case that passes its own timeout keeps it (#600 P36e).
const waitFor = vi.waitFor.bind(vi);
vi.waitFor = ((callback, options) => waitFor(callback, typeof options === 'number' ? options : { timeout: 4_000, ...options })) as typeof vi.waitFor;

// Every test starts with the session answered (lib/session.svelte.ts canChange): a test of a page reads as the person its
// session names, or as the one person of a local dashboard when it names none. A test of the moment before the identity
// loads sets session.loaded to false itself (unified audit round 1, U02: unknown identity counts as restricted).
import { beforeEach } from 'vitest';
import { session } from './lib/session.svelte.ts';
beforeEach(() => { session.loaded = true; });

// Each test starts with no draft and no pending write: the one draft store (data/draftStore.ts) and the write path's
// pending registry (data/write.ts) keep theirs in localStorage, which a test file shares across its tests.
beforeEach(() => {
  try { for (const k of Object.keys(localStorage)) if (k.startsWith('pacto.draft:') || k === 'pacto.pending') localStorage.removeItem(k); } catch { /* no storage */ }
});

// kit/acting.ts reads person.may from the server; the unit run answers it for the test's session (src/test-may.ts)
import { testMay } from './test-may.ts';
(globalThis as { __pactoTestMay?: typeof testMay }).__pactoTestMay = testMay;

// R12-08 (RC88): an effect that writes state it reads loops until Svelte stops it with effect_update_depth_exceeded, which a
// boundary catches and logs. Any test whose run logs it fails, whatever it asserts (the same guard as the e2e-functional
// console fixture, e2e-functional/journeys/lib.ts DEPTH).
import { afterEach } from 'vitest';
const depthSeen: string[] = [];
for (const lvl of ['error', 'warn', 'log'] as const) {
  const was = console[lvl].bind(console);
  console[lvl] = (...a: unknown[]) => { const t = a.map((x) => (x instanceof Error ? `${x.message}` : String(x))).join(' '); if (t.includes('effect_update_depth_exceeded')) depthSeen.push(t.slice(0, 300)); was(...a); };
}
afterEach(() => { const seen = depthSeen.splice(0); if (seen.length) throw new Error(`effect_update_depth_exceeded logged during this test (an effect writes state it reads):\n${seen.join('\n')}`); });

// data/draftStore.ts creates a draft only after a person's input on the page; a unit test that saves one by hand needs no
// event (draftStore.input.test.ts turns this off to prove the rule)
(globalThis as { __pactoDraftsFree?: boolean }).__pactoDraftsFree = true;

/**
 * R15-forms: the field rules (POST /api/field-check) are the server's, proven in Go (pkg/validation TestFieldRules) and
 * against every form by the parity cases (kit/fieldCheck.parity.test.ts). In the unit run the check answers no refusal,
 * as a server does for a value that holds; a test that needs a refusal answers it itself (vi.spyOn(api, 'fieldCheck')).
 */
import { api } from './lib/api.ts';
api.fieldCheck = async () => ({ refusals: [] });

// The unit run reads the served refusal words once, as a page does (GET /api/refusal-words, R15-fields): the answer the
// server serves, kept by pkg/dashboard TestRefusalWordsRoute, never words written here.
import REFUSAL_WORDS from './app/data/refusal-words.fixtures.json' with { type: 'json' };
import { seedRefusalWords } from './app/data/refusalWords.svelte.ts';
seedRefusalWords(REFUSAL_WORDS as Parameters<typeof seedRefusalWords>[0]);
