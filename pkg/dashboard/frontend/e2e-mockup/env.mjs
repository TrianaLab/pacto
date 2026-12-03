// Where every job of the mockup suite finds its page, its sources and its tools. run.sh sets these; a job run by hand reads the same.
//   BASE   the page under test with its query (default http://127.0.0.1:$PW_MOCK_PORT/452-post-C-dashboard.html?live=0).
//          Jobs that build their own query use PAGE (BASE without its query) and add ?live=0 and the rest themselves.
//   SERVE  the directory memServe answers the page's .html from (one read per job); unset, every request goes to the server.
//   SRC    the page's source for the source-class jobs (default SERVE + the page path): one file, or a directory whose files
//          are read as one text (src/app once the port lands).
//   REAL   1 when BASE is the real build: data-bound jobs open the demo-named routes (names.mjs, parity-map.yaml dashboard:).
//   ART    where jobs write screenshots and findings (default e2e-mockup/.out, gitignored).
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';

export const HERE = path.dirname(fileURLToPath(import.meta.url));
export const NM = path.join(HERE, '..', 'node_modules') + '/';
export const DET = path.join(HERE, 'vqa-detect.js');
const u = new URL(process.env.BASE || `http://127.0.0.1:${process.env.PW_MOCK_PORT || 4611}/452-post-C-dashboard.html?live=0`);
export const ORIGIN = u.origin;
export const PAGE = ORIGIN + u.pathname;
export const BASE = process.env.BASE || PAGE + '?live=0';
export const SERVE = process.env.SERVE ? path.resolve(process.env.SERVE) : '';
export const SRC = process.env.SRC || (SERVE ? path.join(SERVE, decodeURIComponent(u.pathname.slice(1))) : '');
export const REAL = process.env.REAL === '1';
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
// booted(page): the page has drawn its heading. The approved HTML draws at once; the real build boots its data first (the
// demo's engine takes seconds under load), so a job's fixed settle sleep starts from here instead of from load.
export const booted = (p, timeout = 20000) => p.waitForSelector('h1', { timeout }).catch(() => {});
// loaded(page): resolve once the page region has drawn (a page, or its not-yet or error state) and no area read is pending (#app aria-busy, see RenderView). The
// approved HTML draws at once; the real build reads first (the demo boots its engine), so a fixed sleep is never enough there.
export const loaded = (p, ms = 60000) => p.waitForFunction(() => { const a = document.querySelector('#app'); return !!a && a.getAttribute('aria-busy') !== 'true' && a.children.length > 0 && !!a.querySelector('h1, h2, .empty'); }, null, { timeout: ms, polling: 100 });
// arrives(owner, what): on the real build, a check whose route arrives with another story prints this line instead of ok or
// FAIL; jobs.yaml lists the same checks under the job's arrives: with that owner, which turns them back on when it lands.
export const arrives = (owner, what) => console.log(`arrives-with (${owner}): ${what}`);
