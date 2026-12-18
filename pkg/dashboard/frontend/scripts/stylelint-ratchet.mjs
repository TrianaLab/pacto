// The stylelint ratchet (#600). Runs stylelint.config.mjs over src and compares
// each file's count per rule with stylelint-allowlist.json:
//   - more than listed (or a file not listed): a new violation, printed, exit 1;
//   - fewer than listed: the list is stale, exit 1 until `--write` lowers it.
// `--write` only lowers counts and drops entries, so the list can never grow by hand
// through this script. The baseline is the stylesheet and markup at the cutover (#600 M12).
//
// `--base <ref>` (npm run lint passes origin/main) also compares the list with the base branch's copy, read with
// `git show`: a count above the base's, or a file or rule the base does not list, fails. That catches a hand edit to
// the JSON, which the per-run check above cannot see. A change to stylelint.config.mjs (a rule added, a property made
// strict) skips this comparison once, since its new baseline is written by hand and read by the reviewer.
//
// The docs site (section 6.6): docs/stylesheets/extra.css is linted with stylelint.docs.config.mjs and listed in the
// same file under its repository path, so the same ratchet and base comparison hold it.
import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { relative } from 'node:path';
import stylelint from 'stylelint';

const LIST = new URL('../stylelint-allowlist.json', import.meta.url);
const root = new URL('..', import.meta.url).pathname;
const repo = new URL('../../../../', import.meta.url).pathname;
const allow = JSON.parse(readFileSync(LIST, 'utf8'));
const write = process.argv.includes('--write');
const baseAt = process.argv.indexOf('--base');
const base = baseAt > 0 ? process.argv[baseAt + 1] : '';

const dash = await stylelint.lint({ files: 'src/**/*.{css,svelte}', cwd: root });
const docs = await stylelint.lint({ files: `${repo}docs/stylesheets/extra.css`, configFile: `${root}stylelint.docs.config.mjs` });
const found = {};
const warnings = {};
for (const [r, from] of [...dash.results.map((x) => [x, root]), ...docs.results.map((x) => [x, repo])]) {
  if (r.parseErrors?.length || r.invalidOptionWarnings?.length) {
    console.error(r.source, r.parseErrors, r.invalidOptionWarnings);
    process.exitCode = 1;
  }
  const rel = relative(from, r.source);
  for (const w of r.warnings) {
    (found[rel] ??= {})[w.rule] = (found[rel][w.rule] ?? 0) + 1;
    (warnings[rel] ??= []).push(w);
  }
}

const next = {};
let fresh = 0;
let stale = 0;
for (const rel of new Set([...Object.keys(allow), ...Object.keys(found)])) {
  for (const rule of new Set([...Object.keys(allow[rel] ?? {}), ...Object.keys(found[rel] ?? {})])) {
    const have = found[rel]?.[rule] ?? 0;
    const listed = allow[rel]?.[rule] ?? 0;
    if (have > listed) {
      fresh++;
      console.error(`${rel}: ${have - listed} new ${rule} (listed ${listed}, found ${have}); use a token from src/app/styles/tokens.css`);
      for (const w of warnings[rel].filter((x) => x.rule === rule)) console.error(`  ${rel}:${w.line}:${w.column} ${w.text}`);
    } else if (have < listed) {
      stale++;
      if (!write) console.error(`${rel}: ${rule} is down to ${have} (listed ${listed}); run npm run stylelint:write to lower the list`);
    }
    const keep = Math.min(have, listed);
    if (keep) (next[rel] ??= {})[rule] = keep;
  }
}
if (write) writeFileSync(LIST, JSON.stringify(Object.fromEntries(Object.entries(next).sort()), null, 2) + '\n');
if (fresh || (stale && !write)) process.exitCode = 1;
const total = Object.values(next).reduce((n, r) => n + Object.values(r).reduce((a, b) => a + b, 0), 0);
console.log(`stylelint ratchet: ${fresh} new, ${write ? 0 : stale} stale, ${total} allowlisted in ${Object.keys(next).length} files`);

if (base) {
  const git = (...a) => execFileSync('git', a, { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
  // a shallow CI checkout has no base ref: fetch the one commit
  try { git('rev-parse', '--verify', '--quiet', `${base}^{commit}`); } catch {
    const [remote, ...branch] = base.split('/');
    git('fetch', '--no-tags', '--depth=1', remote, `+refs/heads/${branch.join('/')}:refs/remotes/${base}`);
  }
  const show = (f) => { try { return git('show', `${base}:./${f}`); } catch { return null; } };
  const baseList = show('stylelint-allowlist.json');
  const changed = ['stylelint.config.mjs', 'stylelint.docs.config.mjs'].filter((f) => show(f) !== readFileSync(new URL(`../${f}`, import.meta.url), 'utf8'));
  if (changed.length || baseList === null) {
    console.log(`stylelint ratchet: ${changed.join(' and ') || 'the allowlist'} ${changed.length > 1 ? 'differ' : 'differs'} from ${base}; the base comparison waits for the new baseline to land`);
  } else {
    const was = JSON.parse(baseList);
    let grown = 0;
    for (const [rel, rules] of Object.entries(allow)) {
      for (const [rule, n] of Object.entries(rules)) {
        const b = was[rel]?.[rule];
        if (b === undefined || n > b) { grown++; console.error(`${rel}: ${rule} is listed at ${n}, ${b === undefined ? 'unlisted' : b} on ${base}; the list only shrinks`); }
      }
    }
    if (grown) process.exitCode = 1;
    console.log(`stylelint ratchet: ${grown} grown against ${base}`);
  }
}
