// #706 B2: Review is the plan engine's answer, as `pacto block plan` prints it. For seeded plans (notes with and without
// the served warning flag, repeated by code and field, a version in the declarations, other files), ChangeFlow lists under
// Before you publish exactly the plan's warnings, once each by (code, field), in the plan's order, each with its code
// (data-code); folds the contract the publish signs (planFiles) once; names the version the plan writes on its publish
// button; and says "Ready to publish" if and only if the plan warns of nothing.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick, createRawSnippet } from 'svelte';
import ChangeFlow from './ChangeFlow.svelte';
import { createBlockFlow } from '../data/blockFlow.svelte.ts';
import { api } from '../../lib/api.ts';
import { resetPending } from '../data/write.ts';
import { planFiles, type PlanNote } from '../data/changeFlow.ts';

// a seeded generator (mulberry32), as the other property tests draw theirs
const rng = (seed: number) => () => { seed |= 0; seed = (seed + 0x6d2b79f5) | 0; let t = Math.imul(seed ^ (seed >>> 15), 1 | seed); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
const CODES = ['GatewayCertMissing', 'OwnerRequired', 'NoBackup', 'ConformanceUnknown', 'AllowedListUnchecked', 'SecretInBlock'];

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); resetPending(); });
const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const edit = createRawSnippet(() => ({ render: () => '<p>form</p>' }));

describe('#706 B2: Review lists exactly what the plan warns of', () => {
  for (let seed = 1; seed <= 24; seed++) it(`seed ${seed}`, async () => {
    const r = rng(seed * 7919);
    const pick = <T,>(xs: readonly T[]) => xs[Math.floor(r() * xs.length)]!;
    const notes: PlanNote[] = Array.from({ length: Math.floor(r() * 6) }, (_, i) => ({ code: pick(CODES), path: `configurations.${pick(['db', 'gw', 'cache'])}`, message: `note ${i} of seed ${seed}`, warning: r() < 0.6 }));
    // a repeated (code, field) in some seeds, so the once-each rule is drawn, never assumed
    const warned = notes.find((n) => n.warning);
    if (warned && r() < 0.5) notes.push({ ...warned, message: `${warned.message} again` });
    const name = 'n'.repeat(1 + Math.floor(r() * 200)).slice(0, 63);
    const version = `1.${Math.floor(r() * 50)}.0`;
    const plan = { kind: 'offering', name, declarations: `service:\n  name: ${name}\n  version: ${version}\n`, files: r() < 0.5 ? { 'producers.yaml': 'producers: []\n' } : undefined, intentDigest: 'sha256:o', notes };
    vi.spyOn(api, 'blockPlan').mockResolvedValue(plan as never);
    const flow = createBlockFlow(() => [{ kind: 'offering', name, edit: { 'service.owner.team': 'platform' } }]);
    const d = document.createElement('div'); document.body.append(d);
    apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'offering', name, home: '#/offerings/x', edit, sentences: [{ text: `Offers ${name}` }] } }));
    flushSync();
    d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();

    // the oracle, written apart from the implementation: the warnings in plan order, the first of each (code, field)
    const seen = new Set<string>(), want: PlanNote[] = [];
    for (const n of notes) { const k = `${n.code}|${n.path}`; if (n.warning && !seen.has(k)) { seen.add(k); want.push(n); } }
    const listed = [...d.querySelectorAll('[aria-label="Before you publish"] [data-cf-check]')];
    expect(listed.map((x) => x.getAttribute('data-code')), 'the plan warnings, once each, in plan order').toEqual(want.map((n) => n.code));
    expect(/Ready to publish/.test(d.textContent ?? ''), 'Ready only when the plan warns of nothing').toBe(want.length === 0);
    expect([...d.querySelectorAll('pre.code')].map((p) => p.textContent), 'the contract the publish signs, once').toEqual([planFiles(plan)]);
    expect(d.querySelector('[data-cf-publish]')?.textContent, 'the publish names the version the plan writes').toContain(version);
  });
});
