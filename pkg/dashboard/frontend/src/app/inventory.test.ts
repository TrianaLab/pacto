// The port's ledger (#600): every top-level function of the approved mockup's scripts, recorded by
// scripts/mockup-inventory.mjs, with what it is, the phase that ports it and where. The ledger has to agree with the tree:
// a builder is ported exactly when its component exists, and every component of the kit is some builder's port.
import { describe, it, expect } from 'vitest';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import inventory from './inventory.json';

type Row = { name: string; line: number; kind: string; phase: string; target: string | null; status: string; by?: string };
const rows = inventory as Row[];
const ROOT = join(__dirname, '../..');
const KINDS = ['builder', 'logic', 'data', 'retired', 'dead', 'unused', 'replaced'];
const PHASES = ['M1', 'M2', 'M3', 'M4', 'M5', 'M6', 'M7', 'M8', 'M9', 'M10', 'retired'];

describe('mockup inventory', () => {
  it('lists every top-level function of the mockup, each once', () => {
    expect(rows.length).toBe(1043);
    const live = rows.filter((r) => r.kind !== 'dead').map((r) => r.name);
    expect(new Set(live).size).toBe(live.length);
  });

  it('gives every row a known kind and phase, and a target to everything that is ported later', () => {
    for (const r of rows) {
      expect(KINDS, r.name).toContain(r.kind);
      expect(PHASES, r.name).toContain(r.phase);
      if (['builder', 'logic'].includes(r.kind)) expect(r.target, r.name).toMatch(/^src\/app\//);
      if (r.kind === 'replaced') expect(r.by, r.name).toBeTruthy();
    }
  });

  it('marks a builder ported exactly when its component exists', () => {
    // arrives: the component waits for a source another story brings, and the row says which in by
    for (const r of rows.filter((x) => x.target?.endsWith('.svelte'))) expect(r.status, `${r.name} -> ${r.target}`).toBe(existsSync(join(ROOT, r.target!)) ? 'ported' : r.status === 'arrives' && r.by ? 'arrives' : 'pending');
  });

  it('marks a logic function ported only where its module names it', () => {
    for (const r of rows.filter((x) => x.status === 'ported' && !x.target!.endsWith('.svelte'))) expect(readFileSync(join(ROOT, r.target!), 'utf8'), r.name).toMatch(new RegExp(`\\b${r.name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\b`));
  });

  it('has no kit component that is not a mockup builder', () => {
    const targets = new Set(rows.map((r) => r.target));
    const kit = readdirSync(join(ROOT, 'src/app/kit')).filter((f) => f.endsWith('.svelte')).map((f) => `src/app/kit/${f}`);
    // GlossTip is the glossary's page-level tooltip, which the mockup builds once at boot instead of in a function;
    // ActionConfirm is the confirm dialog the mockup builds inline in its data-act click handler; SchemaForm is the parameter
    // form the mockup's viewCreateInfra builds inline (its ci-envv fieldset), drawn from an input_schema; Pager is the pager
    // markup pagedList and the History pager each write inline (CursorPager the History pager's, paged by cursor); AsOf and CodeBtn are the page header's as-of and Code button,
    // which the mockup's renderView appends to every header inline
    const INLINE = ['/GlossTip.svelte', '/ActionConfirm.svelte', '/SchemaForm.svelte', '/Pager.svelte', '/CursorPager.svelte', '/AsOf.svelte', '/CodeBtn.svelte'];
    expect(kit.filter((f) => !targets.has(f) && !INLINE.some((x) => f.endsWith(x)))).toEqual([]);
  });

  it('ports every M2 builder of the figure kit, the focus diagram, the status strip, the listbox and the range selector', () => {
    const want = ['st', 'pv', 'crumb', 'tabs', 'cli', 'table', 'tv', 'fig', 'pills', 'strip', 'keyRow', 'treemap', 'waffle', 'bus', 'station', 'stamp', 'treemapN', 'term', 'lbx', 'lbxSum', 'lbxChips', 'rselMount', 'focus', 'drawFocus', 'strip4'];
    expect(rows.filter((r) => want.includes(r.name) && r.status !== 'ported').map((r) => r.name)).toEqual([]);
  });

  it('leaves nothing of phase M2 pending', () => expect(rows.filter((r) => r.phase === 'M2' && r.status === 'pending').map((r) => r.name)).toEqual([]));
});
