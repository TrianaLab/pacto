// memServe(ctx): answer the page's .html requests from memory (SERVE, see env.mjs) instead of the single-threaded server.
// Each file is read once per process (a consistent snapshot for the whole job) and served to every page and context.
// Without SERVE, or for a file SERVE does not hold, the request goes to the server.
import fs from 'fs';
import path from 'path';
import * as ENV from './env.mjs';
const cache = new Map();
export async function memServe(ctx) {
  jobContext(ctx);
  if (!ENV.SERVE) return;
  await ctx.route((url) => url.origin === ENV.ORIGIN && /\.html$/.test(url.pathname), async (route) => {
    const u = new URL(route.request().url()); const f = path.join(ENV.SERVE, decodeURIComponent(u.pathname.slice(1)));
    let body = cache.get(f); if (body === undefined) { try { body = fs.readFileSync(f); } catch { body = null; } cache.set(f, body); }
    if (body === null) return route.continue();
    return route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body });
  });
}

// jobContext(ctx): the one hook every browser context of a job goes through (memServe calls it; a job that serves its
// page another way calls it itself, e2e-functional.test.mjs holds every job to it): the dirty-form guard answered
// (leaveGuard), every page's waits settled (settledWaits) and a duplicate list key fatal (keyGuard)
export function jobContext(ctx) { leaveGuard(ctx); settledWaits(ctx); keyGuard(ctx); }

// keyGuard(ctx): a keyed list that keys two rows alike throws each_key_duplicate and the part it draws stops answering (the
// Delivery map's held change opened nothing, round 19). That is never an expected failure: every job of the suite prints a
// FAIL line for it (run.sh fails a job on one) and exits non-zero, whatever the job itself checks or exits with. The journeys
// hold the same rule (e2e/fatal.ts).
export const KEY_DUP = /each_key_duplicate/;
let keyDups = 0;
process.on('exit', () => { if (keyDups) process.exitCode = 1; });
export function keyGuard(ctx) {
  ctx.on('page', (pg) => pg.on('pageerror', (e) => {
    if (!KEY_DUP.test(e.message)) return;
    keyDups++; process.exitCode = 1;
    console.log(`FAIL each_key_duplicate on ${pg.url()}: a keyed list keys two rows alike; key it on the rows' identity`);
  }));
}

// settledWaits(ctx): a job's pause (page.waitForTimeout after a fill, a press or a click) ends only once every check and
// read the page has on its way answered (__pactoFactsBusy, data/checks.ts: a field check from its debounce to its answer),
// capped at SETTLE_MS. pe-test read a version's refusal 200 ms after Tab, inside the field check's 250 ms debounce, and
// called a field that refuses at its own place, with its code and Continue held, unrefused: a guessed pause read the
// answer before it came, in every job that pauses after an input
export const SETTLE_MS = 5000;
export function settledWaits(ctx) {
  ctx.on('page', (pg) => {
    const pause = pg.waitForTimeout.bind(pg);
    pg.waitForTimeout = async (ms) => { await pause(ms); await pg.waitForFunction(() => !window.__pactoFactsBusy?.(), null, { timeout: SETTLE_MS, polling: 50 }).catch(() => {}); };
  });
}

// leaveGuard(ctx): the one dirty-form guard (src/app/kit/keep.ts, R13-13) asks window.confirm before a close drops what a
// person typed. Playwright dismisses a native dialog nobody answers, so every walk that filled a form and then left it
// stood still and read "nothing happened". Every context a job serves (memServe) answers the guard as a person who
// discards, so the step goes on, and counts the question on the page (page.leaveAsked) for a walker to report it. Any
// other native dialog is dismissed, as before (a listener on the context turns off Playwright's own accept of beforeunload).
export function leaveGuard(ctx) {
  ctx.on('dialog', (d) => {
    const pg = d.page();
    // a reload or a new address over typed input asks the browser's own question (beforeunload): the same guard, answered alike
    if (d.type() === 'beforeunload' || (d.type() === 'confirm' && GUARD.test(d.message()))) { if (pg) pg.leaveAsked = (pg.leaveAsked || 0) + 1; return d.accept().catch(() => {}); }
    return d.dismiss().catch(() => {});
  });
}
// the guard's question: "<what> is not saved. Discard it?"
export const GUARD = /is not saved\. Discard it\?$/;
