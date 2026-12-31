// node --test (the gate leg): every result kind crawl.mjs writes as a literal is a check of its own (a control's kind comes
// from the page), and asym.mjs and baseline-from-ci.mjs leave exactly those out through CHECK_KINDS, so a check the
// crawler adds (state, sibling) can never read as an extra control of the baseline.
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'fs';
import { CHECK_KINDS, routeOf } from './check-kinds.mjs';

const read = (f) => fs.readFileSync(new URL(f, import.meta.url), 'utf8');
test('the crawler\'s checks are one list, and no baseline tool keeps its own', () => {
  const written = new Set([...read('./crawl.mjs').matchAll(/\bkind: '([a-z-]+)'/g)].map((m) => m[1]));
  assert.ok(written.size > 0);
  for (const k of written) assert.ok(CHECK_KINDS.has(k), `crawl.mjs writes kind ${k}, which check-kinds.mjs does not list`);
  for (const f of ['./asym.mjs', './baseline-from-ci.mjs']) {
    const s = read(f);
    assert.match(s, /CHECK_KINDS\.has\(x\.kind\)/, `${f} leaves the checks out through CHECK_KINDS`);
    assert.doesNotMatch(s, /\(route\|link-target/, `${f} keeps a list of its own`);
  }
});

test('a known defect is judged on the route widths its match names', () => {
  assert.equal(routeOf('^owner@(1440|390) button:Change owner > text:.+$'), '^owner@(1440|390)');
  assert.equal(routeOf('^(service-declare|service-inferred)@(1440|390) button:(Scale|Rotate secret) > x$'), '^(service-declare|service-inferred)@(1440|390)');
  assert.equal(routeOf('^x-contract-2 missing button:Table view$'), '^x-contract-2');
  assert.ok(new RegExp(routeOf('^owner@(1440|390) button:x')).test('owner@1440') && !new RegExp(routeOf('^owner@(1440|390) button:x')).test('owner-2@1440'));
});
