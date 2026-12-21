// Where every job of the detector suite finds its page, its sources and its tools. run.sh sets these; a job run by hand reads the same.
//   BASE   the page under test with its query (default http://127.0.0.1:$PW_SUITE_PORT/index.html?live=0).
//          Jobs that build their own query use PAGE (BASE without its query) and add ?live=0 and the rest themselves.
//   SERVE  the directory memServe answers the page's .html from (one read per job); unset, every request goes to the server.
//   SRC    the page's source for the source-class jobs (default SERVE + the page path): one file, or a directory whose files
//          are read as one text.
//   ART    where jobs write screenshots and findings (default e2e-functional/.out, gitignored).
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

export const HERE = path.dirname(fileURLToPath(import.meta.url));
export const NM = path.join(HERE, '..', 'node_modules') + '/';
export const DET = path.join(HERE, 'vqa-detect.js');
const u = new URL(process.env.BASE || `http://127.0.0.1:${process.env.PW_SUITE_PORT || 4611}/index.html?live=0`);
export const ORIGIN = u.origin;
export const PAGE = ORIGIN + u.pathname;
export const BASE = process.env.BASE || PAGE + '?live=0';
export const SERVE = process.env.SERVE ? path.resolve(process.env.SERVE) : '';
export const SRC = process.env.SRC || (SERVE ? path.join(SERVE, decodeURIComponent(u.pathname.slice(1))) : '');
// ponytail: every job runs on the built dashboard; REAL stays as a constant until the jobs drop their other branch
export const REAL = true;
// srcText(): the source-class jobs' text, SRC read whole (a directory: every file under it, sorted, concatenated)
export function srcText() {
  if (!SRC) throw new Error('SRC is not set (set SERVE or SRC, see env.mjs)');
  if (!fs.statSync(SRC).isDirectory()) return fs.readFileSync(SRC, 'utf8');
  return fs.readdirSync(SRC, { recursive: true }).sort().map((f) => path.join(SRC, f)).filter((f) => fs.statSync(f).isFile()).map((f) => fs.readFileSync(f, 'utf8')).join('\n');
}
export const ART = process.env.ART || path.join(HERE, '.out');
for (const d of ['', 'proof', 'consolidate', 'freemove', 'producer', 'vqa']) fs.mkdirSync(path.join(ART, d), { recursive: true }); // the subfolders jobs write into
// every request that leaves the page's origin (the sweeps abort them)
export const NOT_ORIGIN = new RegExp('^(?!' + ORIGIN.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&') + ')');
// booted(page): the page has drawn its heading and the demo's engine answers (it takes seconds under load), so a job's
// fixed settle sleep starts from here instead of from load. The page draws its heading before the engine boots: boot.js
// sets __pactoReady at once and __pactoServe when the engine is ready; a live dashboard runs no boot.js. (A function,
// never a string: the demo's CSP refuses eval.)
export const booted = (p, timeout = 20000) => p.waitForFunction(() => !!document.querySelector('h1') && (typeof window.__pactoServe === 'function' || typeof window.__pactoReady === 'undefined'), null, { timeout, polling: 100 }).catch(() => {});
// loaded(page): resolve once the page region has drawn (a page, or its not-yet or error state) and no area read is pending
// (#app aria-busy, see RenderView). The dashboard reads first (the demo boots its engine), so a fixed sleep is never enough.
export const loaded = (p, ms = 60000) => p.waitForFunction(() => { const a = document.querySelector('#app'); return !!a && a.getAttribute('aria-busy') !== 'true' && a.children.length > 0 && !!a.querySelector('h1, h2, .empty') && (typeof window.__pactoServe === 'function' || typeof window.__pactoReady === 'undefined'); }, null, { timeout: ms, polling: 100 });
// arrives(owner, what): a check whose route arrives with another story prints this line instead of ok or
// FAIL; jobs.yaml lists the same checks under the job's arrives: with that owner, which turns them back on when it lands.
export const arrives = (owner, what) => console.log(`arrives-with (${owner}): ${what}`);
// signInAgain answers the demo's simulated sign-in, which every publish asks for (journeys/lib.ts signInAgain): a
// no-op when none opens within timeout
export async function signInAgain(p, timeout = 5000) {
  const s = p.locator('#pacto-signin button.primary');
  if (await s.waitFor({ state: 'visible', timeout }).then(() => true, () => false)) await s.click();
}
// freeName(page): on a create flow's step 1, once Pacto answers whether the picked name is declared, a name already in
// the catalog gets a free one (the flow holds step 1 while step 1 refuses the pick): the walk goes on with a name the
// catalog does not hold yet. Returns the name the draft carries.
export async function freeName(p) {
  await p.waitForSelector('.cf-form[data-cfdeclared]', { timeout: 10000 }).catch(() => {});
  const f = p.locator('[data-cff="name"]');
  if ((await p.getAttribute('.cf-form', 'data-cfdeclared').catch(() => null)) !== 'true') return f.inputValue().catch(() => '');
  const n = ((await f.inputValue()) + '-new').slice(0, 63); await f.fill(n); await f.press('Tab');
  await p.waitForSelector('.cf-form[data-cfdeclared="false"]', { timeout: 10000 }).catch(() => {});
  return n;
}
