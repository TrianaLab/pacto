// R6-10 (RC46): every Remove and Discard control in the builder goes through the one destructive flow: the one removal of a
// draft (data/facts removeDraft) or the one 10 s Undo window (kit/acting toastAct, data/previews discardHeld), or opens the
// confirm (data-act, DelMenu). This walks every builder file, finds each control named Remove or Discard (by its text or its
// data attribute), resolves the handler its onclick calls and fails one whose body reaches none of them, so a new Remove
// cannot drop work at once.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

const DIR = __dirname, KIT = join(__dirname, '..', '..', 'kit');
const FILES = [...readdirSync(DIR).filter((f) => f.endsWith('.svelte')).map((f) => join(DIR, f)), join(KIT, 'PendingDrafts.svelte')]
  .filter((f) => !f.endsWith('ViewSettings.svelte')); // Settings is lane shell's page, not the builder's
const FLOW = /removeDraft\(|toastAct\(|discardHeld\(/;
// a control that only moves the focus to the one Discard (a notice's "Discard above") removes nothing itself
const ONLY_POINTS = /^\(\) => \w+El\?\.focus\(\)$/;

export function controls(src: string): { tag: string; handler: string }[] {
  const attr = /(?:[^>{]|\{(?:[^{}]|\{[^{}]*\})*\})*/.source;
  return [...src.matchAll(new RegExp(`<button\\b(${attr})>\\s*(?:\\{[^}]*\\})?\\s*([^<]*)<`, 'g'))]
    .filter((m) => /data-[\w-]*(remove|discard|rmedge)[\w-]*/.test(m[1]) || /^(Remove|Discard)\b/.test(m[2].trim()))
    .filter((m) => !/data-act=/.test(m[1]))
    .map((m) => ({ tag: (m[1].match(/data-[\w-]*(remove|discard|rmedge)[\w-]*/)?.[0] ?? m[2].trim()), handler: m[1].match(/onclick=\{((?:[^{}]|\{[^{}]*\})*)\}/)?.[1] ?? '' }));
}
export function body(src: string, handler: string): string {
  if (FLOW.test(handler)) return handler;
  const name = handler.match(/^\(\) => (\w+)\(/)?.[1] ?? handler.match(/^(\w+)$/)?.[1];
  if (!name) return handler;
  const at = src.search(new RegExp(`(function ${name}\\(|const ${name} = )`));
  if (at < 0) return '';
  const next = src.slice(at + 1).search(/\n  (function |const |let |\$effect)/);
  return src.slice(at, next < 0 ? undefined : at + 1 + next);
}

it('every Remove and Discard control in the builder goes through the one destructive flow (R6-10)', () => {
  const bad: string[] = [];
  let seen = 0;
  for (const f of FILES) {
    const src = readFileSync(f, 'utf8');
    for (const c of controls(src)) {
      seen++;
      if (ONLY_POINTS.test(c.handler)) continue;
      if (!FLOW.test(body(src, c.handler))) bad.push(`${f.split('/').pop()}: ${c.tag} (${c.handler || 'no onclick'})`);
    }
  }
  expect(seen, 'the walk finds the builder\'s Remove and Discard controls').toBeGreaterThanOrEqual(5);
  expect(bad, 'route it through removeDraft (data/facts.ts), toastAct (kit/acting.ts) or a data-act confirm').toEqual([]);
});

it('the detector catches a Remove that drops work at once (seeded)', () => {
  const src = `<script>\n  function zap() { c.nodes = []; }\n  function ok() { removeDraft('canvas', id); }\n</script><button data-x-remove onclick={zap}>Remove</button><button onclick={() => ok()}>Discard</button>`;
  const cs = controls(src);
  expect(cs.map((c) => FLOW.test(body(src, c.handler)))).toEqual([false, true]);
});
