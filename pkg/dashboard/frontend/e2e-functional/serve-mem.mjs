// memServe(ctx): answer the page's .html requests from memory (SERVE, see env.mjs) instead of the single-threaded server.
// Each file is read once per process (a consistent snapshot for the whole job) and served to every page and context.
// Without SERVE, or for a file SERVE does not hold, the request goes to the server.
import fs from 'fs';
import path from 'path';
import * as ENV from './env.mjs';
const cache = new Map();
export async function memServe(ctx) {
  if (!ENV.SERVE) return;
  await ctx.route((url) => url.origin === ENV.ORIGIN && /\.html$/.test(url.pathname), async (route) => {
    const u = new URL(route.request().url()); const f = path.join(ENV.SERVE, decodeURIComponent(u.pathname.slice(1)));
    let body = cache.get(f); if (body === undefined) { try { body = fs.readFileSync(f); } catch { body = null; } cache.set(f, body); }
    if (body === null) return route.continue();
    return route.fulfill({ status: 200, contentType: 'text/html; charset=utf-8', body });
  });
}
