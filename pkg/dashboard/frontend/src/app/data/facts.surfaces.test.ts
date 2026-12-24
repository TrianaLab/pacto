// The server-computed facts on every surface that draws them (unified audit round 11, R11-01, RC12): the fixture is the
// demo server's own answers (examples/demo TestFactsUIFixture writes it from the real handlers, holds the server's
// invariant that the domains' erring services sum to the fleet's, and fails when the file goes stale). The real Home
// Problems fold, every domain page and the advisory page are mounted on it, and each figure they draw (data-fig-value
// under its fact key) is the server's, so a domain's ✕ and Home's ✕ come from one count and sum as the server says.
import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { mount, unmount, flushSync } from 'svelte';
import type { ProductAttentionList, ProductAffected } from '../../lib/api.ts';
import { domainModel } from './api/entity.ts';
import ViewDomain from '../views/entity/ViewDomain.svelte';
import OvFolds from '../views/home/OvFolds.svelte';
import ViewVuln from '../views/arrives/ViewVuln.svelte';

type Tally = Pick<ProductAttentionList, 'total' | 'severities' | 'services'>;
const FX: { attention: ProductAttentionList; domains: Record<string, Tally>; affected: ProductAffected } = JSON.parse(readFileSync('src/app/data/testdata/demo-facts.json', 'utf8'));

let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { for (const a of apps) unmount(a); apps = []; document.body.innerHTML = ''; });
const put = (C: any, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C, { target: d, props } as never)); flushSync(); return d; };
// the figure an element draws under a fact key, as stress.spec's factProblems reads it
const fig = (d: Element, key: string) => { const el = d.querySelector(`[data-fact="${key}"]`); return el ? Number(el.getAttribute('data-fig-value') ?? el.textContent!.match(/\d+/)?.[0]) : null; };
const meta = FX.attention.meta;

describe('the server-computed facts, drawn from the demo server\'s answers', () => {
  it('Home\'s Problems fold draws findings.open, services.error and services.warning as the server counts them', () => {
    const d = put(OvFolds, { items: FX.attention.items ?? [], externals: null, group: 'domain', hash: '#/', map: { groups: [], ribbons: [], totals: { services: 0 } }, truncated: FX.attention.truncated, total: FX.attention.total, services: FX.attention.services });
    expect(fig(d, 'findings.open')).toBe(FX.attention.total);
    expect(fig(d, 'services.error')).toBe(FX.attention.services.errors);
    expect(fig(d, 'services.warning')).toBe(FX.attention.services.warnings);
  });

  it('every domain page draws its own server count, and the domains\' ✕ sum to Home\'s', () => {
    let sum = 0;
    for (const [key, a] of Object.entries(FX.domains)) {
      const detail = { meta, entityStatus: null, entity: { kind: 'domain', key, label: key }, domain: { services: { total: 0, items: [] }, owners: { items: [] } } };
      const d = put(ViewDomain, { m: domainModel(detail as never, undefined, a.services) });
      expect(fig(d, 'services.error'), key).toBe(a.services.errors);
      expect(fig(d, 'services.warning'), key).toBe(a.services.warnings);
      // the services it lists under Services with errors are the server's, at most 12 shown of the count
      expect(d.querySelectorAll('.folds .chipl').length, key).toBe(Math.min(12, (a.services.erring ?? []).length));
      sum += fig(d, 'services.error') ?? 0;
    }
    const home = put(OvFolds, { items: FX.attention.items ?? [], externals: null, group: 'domain', hash: '#/', map: { groups: [], ribbons: [], totals: { services: 0 } }, total: FX.attention.total, services: FX.attention.services });
    expect(sum).toBe(fig(home, 'services.error'));
  });

  it('the advisory page draws cve.consumers and sbom.missing as the server counts them, never from one page of revisions', () => {
    const d = put(ViewVuln, { id: FX.affected.query, adv: FX.affected, gates: [] });
    expect(fig(d, 'cve.consumers')).toBe(FX.affected.summary.consumers);
    if (FX.affected.summary.missingSbom) expect(fig(d, 'sbom.missing')).toBe(FX.affected.summary.missingSbom);
    expect(FX.affected.summary.consumers).toBeGreaterThan(0);
  });
});
