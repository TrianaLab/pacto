// memServe(ctx): answer the page's .html requests from memory (SERVE, see env.mjs) instead of the single-threaded server.
// Each file is read once per process (a consistent snapshot for the whole job) and served to every page and context.
// Without SERVE, or for a file SERVE does not hold, the request goes to the server.
import fs from 'fs';
import path from 'path';
import * as ENV from './env.mjs';
const cache = new Map();
export async function memServe(ctx) {
  leaveGuard(ctx);
  if (!ENV.SERVE) return;
  await ctx.route((url) => url.origin === ENV.ORIGIN && /\.html$/.test(url.pathname), async (route) => {
    const u = new URL(route.request().url()); const f = path.join(ENV.SERVE, decodeURIComponent(u.pathname.slice(1)));
    let body = cache.get(f); if (body === undefined) { try { body = fs.readFileSync(f); } catch { body = null; } cache.set(f, body); }
    if (body === null) return route.continue();
    return route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body });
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
