import { describe, it, expect, beforeEach } from 'vitest';
import { combineOf, combining, toggle, selectable, readCombined, keepCombined, dropCombined, type Drawn } from './combine.ts';
import { servicesOnly, type ServiceRow } from './reads.ts';
import type { Off } from './reads.ts';

// #706 W3 P4 (decision D3): the blocks a person selected on a service become the parts of one composed offering, which
// the server plans as one offering change with parts, the call the CLI and MCP make.
const off = (n: string, tune: string[] = []): Off => ({
  n, key: `svc:${n}`, v: '1.0.0', prov: 'declared', pub: 'platform', src: '', xrd: true, fixed: [], life: '', consumers: 0, hidden: 0, requestable: true,
  tune: tune.map((k) => ({ k, kind: 'any' as const })),
  snippet: { yaml: '', ref: `oci://reg.io/acme/${n}:1.0.0`, digest: 'sha256:d', entries: { configurations: [{ name: n, ref: `oci://reg.io/acme/${n}:1.0.0@sha256:d`, configuration: 'provisioning', required: true }] } },
}) as unknown as Off;
const OFFS = [off('postgresql', ['size', 'backupBucket']), off('bucket', ['class'])];
const NODES: Drawn[] = [
  { id: 's', kind: 'service', name: 'shop' },
  { id: 'a', kind: 'offering', name: 'shop-db', offering: 'postgresql', values: { size: 'm', backupBucket: '' } },
  { id: 'b', kind: 'offering', name: 'shop-store', offering: 'bucket', values: {} },
  { id: 'c', kind: 'offering', name: 'cache', offering: 'redis' },
];

describe('Combine: the mode, the selection and the parts', () => {
  beforeEach(() => sessionStorage.clear());

  it('the mode is the address: it survives a reload and a link, and leaves when ?combine=1 goes', () => {
    expect(combining(new URLSearchParams('combine=1&from=catalog'))).toBe(true);
    expect(combining(new URLSearchParams(new URLSearchParams('combine=1').toString()))).toBe(true);
    expect(combining(new URLSearchParams('from=catalog'))).toBe(false);
  });

  it('a plain click selects and a second one takes the block off; only offerings are selectable', () => {
    let sel: string[] = [];
    sel = toggle(sel, 'a'); sel = toggle(sel, 'b');
    expect(sel).toEqual(['a', 'b']);
    expect(toggle(sel, 'a')).toEqual(['b']);
    expect(selectable(NODES).map((n) => n.id)).toEqual(['a', 'b', 'c']);
  });

  it('each selected block is one part: its pinned reference, what was set as defaults and what was left open', () => {
    const x = combineOf(NODES, ['s', 'a', 'b', 'c'], OFFS);
    expect(x.blocks).toEqual(['shop-db', 'shop-store', 'cache']);
    expect(x.parts).toEqual([
      { name: 'shop-db', ref: 'oci://reg.io/acme/postgresql:1.0.0@sha256:d', values: { size: 'm' }, open: ['backupBucket'] },
      { name: 'shop-store', ref: 'oci://reg.io/acme/bucket:1.0.0@sha256:d', open: ['class'] },
      { name: 'cache', ref: 'redis' },
    ]);
  });

  it('the service picker in Combine lists services only', () => {
    const rows = [{ kind: 'service', label: 'shop' }, { kind: 'service', label: 'postgresql', offering: 'postgresql' }] as unknown as ServiceRow[];
    expect(servicesOnly(rows).map((r) => r.label)).toEqual(['shop']);
  });

  it('keeps the selection for the result page in this tab and drops it once published', () => {
    expect(readCombined()).toBeNull();
    keepCombined({ from: 'shop', name: 'shop-blocks', owner: 'payments', ...combineOf(NODES, ['a', 'b'], OFFS) });
    expect(readCombined()).toMatchObject({ from: 'shop', name: 'shop-blocks', owner: 'payments' });
    dropCombined();
    expect(readCombined()).toBeNull();
    sessionStorage.setItem('pacto-combine', '{not json');
    expect(readCombined()).toBeNull();
  });
});
