// The stylelint ratchet (#600). Runs stylelint.config.mjs over src and compares
// each file's count per rule with stylelint-allowlist.json:
//   - more than listed (or a file not listed): a new violation, printed, exit 1;
//   - fewer than listed: the list is stale, exit 1 until `--write` lowers it.
// `--write` only lowers counts and drops entries, so the list can never grow by hand
// through this script. The baseline is the approved mockup's stylesheet and markup at the
// cutover (#600 M12).
import { readFileSync, writeFileSync } from 'node:fs';
import { relative } from 'node:path';
import stylelint from 'stylelint';

const LIST = new URL('../stylelint-allowlist.json', import.meta.url);
const root = new URL('..', import.meta.url).pathname;
const allow = JSON.parse(readFileSync(LIST, 'utf8'));
const write = process.argv.includes('--write');

const { results } = await stylelint.lint({ files: 'src/**/*.{css,svelte}', cwd: root });
const found = {};
const warnings = {};
for (const r of results) {
  if (r.parseErrors?.length || r.invalidOptionWarnings?.length) {
    console.error(r.source, r.parseErrors, r.invalidOptionWarnings);
    process.exitCode = 1;
  }
  const rel = relative(root, r.source);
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
      console.error(`${rel}: ${have - listed} new ${rule} (listed ${listed}, found ${have}); use a token from src/styles/tokens.css`);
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
