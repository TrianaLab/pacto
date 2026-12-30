// The changes area (#600, phase M6): the sankey draws its recorded markup (changes.fixtures.json), and every page draws what the API answered and nothing else: a
// breaking change lists its affected consumers with their confidence, unknown is never counted as compatible, a name
// resolves to a key or to nothing, and the history and the compare read fleet-history and fleet-compare.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, type Component } from 'svelte';
import fixtures from './changes.fixtures.json' with { type: 'json' };
import Sankey from './Sankey.svelte';
import ViewChanges from './ViewChanges.svelte';
import ViewExtChanges from './ViewExtChanges.svelte';
import AggDiff from './AggDiff.svelte';
import HistorySection from './HistorySection.svelte';
import { canonAll } from '../../kit/canon.ts';
import { gateOf } from './changes.ts';
import { api, type ProductImpact, type HistoryWindow, type RevisionCompare } from '../../../lib/api.ts';
import { resolve, defaultPair, fromOf, askedPair, versionList, runningVersion, impactProposal, impactContract, tallyOf, verdictOf, compareToken, loadHistory, suggestNow, type Consumer } from '../../data/api/changes.ts';
import { forget } from '../../data/core.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => {
  if (app) unmount(app);
  app = undefined;
  document.body.innerHTML = '';
  forget();
  vi.restoreAllMocks();
  history.replaceState(null, '', '#/');
});
const draw = (C: Component<any>, props: Record<string, unknown>) => { // eslint-disable-line @typescript-eslint/no-explicit-any
  app = mount(C, { target: document.body, props });
  flushSync();
  return document.body;
};
const canonHtml = (html: string) => { const t = document.createElement('template'); t.innerHTML = html; return canonAll(t.content); };

const meta = { schemaVersion: '1', snapshotId: 's1', asOf: '2026-11-30T10:00:00Z', completeness: 'complete', sourceCounts: { total: 1, available: 1, partial: 0, stale: 0, unavailable: 0 }, clusters: [{ id: 'c1', name: 'eu-prod', status: 'available', targets: 3 }] } as ProductImpact['meta'];
const ref = (label: string, kind = 'service') => ({ kind, key: label, label, href: '', hiddenConsumers: 0, hiddenProviders: 0 });
const consumer = (name: string, verdict: string, confidence: string, extra: Partial<Consumer> = {}) => ({ service: ref(name), path: [], pathTotal: 1, pathTruncated: false, depth: 1, direct: true, confidence, compatibilityVerdict: verdict, provenance: 'declared', owner: 'team-' + name, clusters: ['c1'], ...extra }) as Consumer;
const preview = { items: [], total: 0, count: 0, truncated: false };
function impact(over: Partial<ProductImpact> = {}): ProductImpact {
  return {
    service: ref('billing'), owners: preview, activeTargets: preview, templates: preview, meta, snapshotId: 's1', snapshotMatch: true, classification: 'BREAKING', gate: 'blocked', gateReason: 'the change is BREAKING',
    limitations: { total: 0, count: 0, truncated: false, items: [] },
    changes: { total: 2, count: 2, truncated: false, breaking: 1, potential: 0, nonBreaking: 1, items: [{ path: 'interfaces.api.PUT /orders/{id}/cancel', type: 'removed', classification: 'BREAKING' }, { path: 'configuration.retryBudget', type: 'added', classification: 'NON_BREAKING' }] },
    consumers: {
      items: [consumer('checkout', 'incompatible', 'contractual'), consumer('ledger', 'unknown', 'inferred', { unseen: true }), consumer('reports', 'compatible', 'declared')],
      highlights: [], total: 3, matching: 3, count: 3, limit: 50, offset: 0, truncated: false, refused: 0, direct: 3, directIncompatible: 1, beyondRanking: 0, noOwner: 0, owners: 3,
      byVerdict: [], byConfidence: [], byOwner: [], byOutcome: [{ key: 'incompatible', count: 1 }, { key: 'unknown', count: 1 }, { key: 'compatible', count: 1 }, { key: 'unclassified', count: 0 }], unseen: 1,
    },
    ...over,
  } as ProductImpact;
}
const svc = { key: 'billing', name: 'billing', version: '1.4.0', owner: 'team-billing' };
// the one version list (B7): newest first, each with its served state
const revs = [{ key: 'r3', v: '2.0.0', tag: 'newest', state: 'next' }, { key: 'r2', v: '1.4.0', tag: 'running', state: 'running' }, { key: 'r1', v: '1.3.0', state: 'older' }];

describe('the sankey', () => {
  const fx = fixtures as Record<string, { call: string; html: string }>;
  const cases: Record<string, Record<string, unknown>> = {
    'sankey-compare': { left: { label: 'billing <2>.0.0' }, mids: [{ k: 'b', label: 'removes PUT /orders/{id}/cancel', tone: 'err' }, { k: 'a', label: 'adds POST cancellations & retryBudget', tone: 'ok' }], rights: [{ k: 'inc', label: 'incompatible', tone: 'err', glyph: '✕' }, { k: 'unk', label: 'unknown', tone: 'unknown', glyph: '?' }, { k: 'ok', label: 'compatible', tone: 'ok', glyph: '✓' }], flows: [{ from: 'b', to: 'inc', n: 3 }, { from: 'b', to: 'unk', n: 1 }, { from: 'a', to: 'ok', n: 5 }] },
    'sankey-empty-lane': { left: { label: 'stripe 0.0.2' }, mids: [{ k: 'm', label: 'OpenAPI document moved', tone: 'info' }], rights: [{ k: 'att', label: 'need attention', tone: 'info', glyph: 'i' }, { k: 'unk', label: 'unknown', tone: 'unknown', glyph: '?' }], flows: [{ from: 'm', to: 'att', n: 2 }, { from: 'm', to: 'unk', n: 0 }] },
  };
  for (const [id, props] of Object.entries(cases)) it(`draws the recorded markup: ${id}`, () => {
    expect(canonAll(draw(Sankey, props))).toBe(canonHtml(fx[id].html));
  });
});

describe('a service\'s Changes', () => {
  const props = { svc, revs, pair: [revs[1], revs[0]], mode: '' as const, imp: impact(), landed: [], code: null, page: 1 };

  it('says incomplete evidence in words with hashes behind Details, and lands only this service with readable times (cold test minor 5)', () => {
    const h = 'sha256:' + 'a'.repeat(64);
    const limitations = { total: 1, count: 1, truncated: false, items: [{ code: 'EXTERNAL_CATALOG_MISMATCH', message: `the record ${h} does not match the catalog` }] };
    const landed = [{ key: 'a', label: 'billing 2.0.0', svc: 'billing', href: '', at: '2026-11-30T10:00:00Z' }, { key: 'b', label: 'orders 1.1.0', svc: 'orders', href: '', at: '2026-11-30T10:05:00Z' }];
    const body = draw(ViewChanges, { ...props, imp: impact({ limitations } as never), landed });
    const lim = body.querySelector('[aria-labelledby="chg-lim-h"]')!;
    const shown = [...lim.querySelectorAll('.rows > li')].map((li) => [...li.childNodes].filter((n) => !(n instanceof HTMLElement && n.tagName === 'DETAILS')).map((n) => n.textContent).join(''));
    // text diet: the row names what is incomplete; the server's words and the code open under Why
    expect(shown[0]).toBe('External catalog does not match');
    expect(lim.querySelector('.rows > li details')!.textContent).toContain('the record of an unnamed revision does not match the catalog');
    expect(lim.querySelector('.rows > li details')!.textContent).toContain('EXTERNAL_CATALOG_MISMATCH');
    const strip = body.querySelector('[data-live="landed"]')!;
    expect(strip.textContent).toContain('billing 2.0.0');
    expect(strip.textContent).not.toContain('orders');
    expect(strip.textContent).not.toContain('2026-11-30T');
  });

  it('a pair Pacto could not compare stays picked in the selectors the message names (R14-35)', () => {
    const body = draw(ViewChanges, { ...props, pair: null, imp: null, miss: { a: '9.0.0', b: '1.3.0' } });
    const sel = (k: string) => body.querySelector<HTMLSelectElement>(`[data-chg="${k}"]`)!;
    expect([sel('from').value, sel('to').value]).toEqual(['9.0.0', '1.3.0']);
    expect(sel('from').selectedOptions[0].textContent).toBe('9.0.0 · not found');
    expect(body.querySelector('[data-cmp-none]')!.textContent).toContain('could not compare 9.0.0 with 1.3.0');
  });
  it('lists the consumers a breaking change affects, with their confidence', () => {
    const body = draw(ViewChanges, props);
    expect(body.querySelector('.gate .stamp')!.textContent).toBe('Blocked');
    const rows = [...body.querySelectorAll('.tv tbody tr')].map((tr) => [...tr.querySelectorAll('td')].map((td) => td.textContent));
    expect(rows).toEqual([['checkout', 'team-checkout', 'contractual'], ['ledger', 'team-ledger', 'inferred'], ['reports', 'team-reports', 'declared']]);
    const inc = body.querySelector('.vlane.vl-err')!;
    // one figure, one place: the lane names its verdict; its count is the Sankey's beside it
    expect(inc.querySelector('.vh')!.textContent).toBe('✕Incompatible');
    expect(inc.querySelector('a.chipl')!.getAttribute('title')).toBe('eu-prod / checkout, owner team-checkout, confidence contractual');
    // a label longer than its column wraps on whole parts (audit r3 W37), cut only past two lines, and keeps its full text in the title (#600 M13b3)
    const lane = [...body.querySelectorAll('.sankey text')].find((t) => t.textContent!.startsWith('✕ removes'))!;
    expect([...lane.querySelectorAll('tspan')].map((x) => x.textContent)).toEqual(['✕ removes interfaces.api.', 'PUT /orders/{id}/cancel']);
    expect(lane.querySelector('title')!.textContent).toBe('removes interfaces.api.PUT /orders/{id}/cancel');
    // R14-33: the wrapped lines read as words, one space between them
    expect(lane.textContent).toContain('✕ removes interfaces.api. PUT /orders/{id}/cancel');
  });

  it('counts a consumer on a cluster Pacto cannot see as unknown, never as compatible', () => {
    const body = draw(ViewChanges, props);
    const unk = body.querySelector('.vlane.vl-unknown a.chipl')!;
    expect(unk.textContent).toContain('ledger');
    expect(unk.getAttribute('title')).toContain('on a cluster Pacto cannot see right now');
    expect(body.querySelector('.gate b')!.textContent).toContain('consumers on a cluster Pacto cannot see right now count as unknown');
  });
  // one figure, one place: the gate's sentence says some, every or none; the counts are the Sankey's and the lanes'
  it('counts its callers for real: the direct ones, apart from the services that reach it through them', () => {
    let body = draw(ViewChanges, props);
    expect(body.querySelector('.gate b')!.textContent).toContain('Some callers are incompatible;');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    const base = impact();
    const far = consumer('reports-ui', 'unknown', 'inferred', { direct: false, depth: 2 });
    body = draw(ViewChanges, { ...props, imp: { ...base, consumers: { ...base.consumers, items: [...base.consumers.items!, far], total: 4, direct: 3 } } });
    expect(body.querySelector('.gate b')!.textContent).toContain('Some callers are incompatible, and more services depend on it through them');
    expect(body.querySelector('.gate .stamp')!.textContent).toBe('Blocked');
  });

  it('flow audit B1: the callers sentence reads the server\'s direct consumers by outcome, never one page of them', () => {
    // TODO PR #680: ProductImpact.consumers.directByOutcome[] comes from the server; this answer lists 3 and counts 19 of 58
    const base = impact();
    const body = draw(ViewChanges, { ...props, imp: { ...base, consumers: { ...base.consumers, direct: 58, total: 58, directIncompatible: 19, directByOutcome: [{ key: 'incompatible', count: 19 }, { key: 'unknown', count: 39 }] } } });
    expect(body.querySelector('.gate b')!.textContent).toContain('Some callers are incompatible');
  });

  it('pages the consumers table past 50 matching consumers (the parity map\'s Previous page and Next page)', () => {
    const base = impact();
    const body = draw(ViewChanges, { ...props, page: 2, imp: { ...base, consumers: { ...base.consumers, matching: 120, total: 120 } } });
    const pager = body.querySelector('.pager [role=navigation]')!;
    expect(pager.querySelector('[aria-label="Previous page"]')).not.toBeNull();
    expect(pager.querySelector('[aria-label="Next page"]')).not.toBeNull();
    expect(pager.querySelector('[aria-current=page]')!.textContent).toBe('2');
    expect(body.querySelector('.pager span')!.textContent).toBe('51–100 of 120');
  });

  it('shows the answer\'s asOf and says a partial answer is partial', () => {
    const body = draw(ViewChanges, { ...props, imp: impact({ meta: { ...meta, completeness: 'partial' } }) });
    expect(body.querySelector('.asof-t')!.textContent).toMatch(/^2026-11-30 \d\d:\d\d$/);
    expect(body.querySelector('.gate .more')!.textContent).toContain('Partial answer');
  });

  it('asks what a removal reaches and names what each consumer holds on the service', () => {
    const held = consumer('gift-cards', 'unknown', 'declared', { effect: 'breaks', resources: [{ entry: 'PostgreSQLInstance prod/gift-cards-db', environment: 'production', phase: 'Ready', provenance: 'observed', verified: true }, { phase: 'Unknown', provenance: 'observed', verified: false }], resourcesTotal: 2 } as Partial<Consumer>);
    const imp = impact({ event: { kind: 'removed', service: 'billing' }, consumers: { ...impact().consumers, items: [held], byOutcome: [{ key: 'breaks', count: 1 }] } });
    const body = draw(ViewChanges, { ...props, pair: null, mode: 'removed', imp });
    expect(body.querySelector('.chg-f')!.getAttribute('data-mode')).toBe('removed');
    expect(body.querySelector('.gate b')!.textContent).toContain('Its consumers lose a dependency');
    const row = body.querySelector('[aria-labelledby="chg-res-h"] li')!;
    expect(row.textContent).toBe('gift-cardsPostgreSQLInstance prod/gift-cards-db in production: Ready · 1 more Pacto cannot name');
  });

  it('cites what delivery recorded against a regressed digest, and says a version names no artifact', () => {
    const lim = { total: 1, count: 1, truncated: false, items: [{ code: 'DELIVERY_EVIDENCE_UNAVAILABLE', message: 'name the artifact digest (sha256:...) to read delivery evidence: a version does not identify one artifact' }] };
    let body = draw(ViewChanges, { ...props, pair: null, mode: 'regressed', rev: '2.0.1', imp: impact({ limitations: lim }) });
    expect(body.querySelector('[aria-labelledby="chg-ev-h"] p')!.textContent).toContain('Delivery recorded nothing Pacto can cite against 2.0.1');
    expect(body.querySelector('[aria-labelledby="chg-lim-h"] .mono')!.textContent).toBe('DELIVERY_EVIDENCE_UNAVAILABLE');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    body = draw(ViewChanges, { ...props, pair: null, mode: 'regressed', rev: 'sha256:a', imp: impact({ regression: [{ kind: 'failed', namespace: 'test', stage: 'payments', message: 'listed as failed' }, { kind: 'rollback', namespace: 'test', stage: 'payments', operation: 'payments-rollback-9', record: 'sha256:1dc4b024abe2aa' }] }) });
    expect([...body.querySelectorAll('[aria-labelledby="chg-ev-h"] .t1')].map((x) => x.textContent)).toEqual(['listed as failed in test/payments', 'rolled back in test/payments']);
    expect(body.querySelector('[aria-labelledby="chg-lim-h"]')).toBeNull();
  });

  it('keeps the first two limitations in view and folds the rest under More details', () => {
    const items = ['A', 'B', 'C', 'D'].map((code) => ({ code, message: code.toLowerCase() }));
    const body = draw(ViewChanges, { ...props, imp: impact({ limitations: { total: 4, count: 4, truncated: false, items } }) });
    const box = body.querySelector('[aria-labelledby="chg-lim-h"]')!;
    expect([...box.querySelectorAll(':scope > ul .mono')].map((x) => x.textContent)).toEqual(['A', 'B']);
    expect(box.querySelector(':scope > details > summary')!.textContent).toBe('More details');
  });

  it('flow audit B6: a limitation names its keys in words outside its Details fold', () => {
    const items = [{ code: 'EVIDENCE_STALE', message: 'evidence older than 24h before asOf' }];
    const body = draw(ViewChanges, { ...props, imp: impact({ limitations: { total: 1, count: 1, truncated: false, items } }) });
    const s = body.querySelector('[aria-labelledby="chg-lim-h"] li details .s')!;
    expect(s.textContent).toContain('before as of');
    expect(s.textContent).not.toContain('asOf');
  });

  it('asks an offering\'s question of every provider and offers no compare', () => {
    const body = draw(ViewChanges, { ...props, revs: [], pair: null, mode: 'unavailable', offering: true, imp: impact({ event: { kind: 'unavailable', service: '', offering: 'postgresql' } }) });
    expect([...body.querySelectorAll('[data-chg="event"] option')].map((o) => o.getAttribute('value'))).toEqual(['unavailable', 'removed']);
    expect(body.querySelector('.gate .more')!.textContent).toContain('Every provider of the offering at once.');
    expect(body.querySelector('.crumb a, nav a[href^="#/offerings/"]')).not.toBeNull();
  });

  it('is the service\'s Changes tab: running now, the next version preselected, the older ones and View file', async () => {
    let body = draw(ViewChanges, props);
    expect([...body.querySelectorAll('nav.tabs a')].map((a) => [a.textContent, a.getAttribute('aria-current')])).toEqual([['Overview', null], ['Changes', 'page'], ['History', null], ['Cost', null]]);
    // V07: the versions list moved to the service's Overview; Changes keeps none of its own
    expect(body.querySelector('.chg-vers')).toBeNull();
    expect(body.querySelector('#chg-next-h')!.textContent).toBe('What would my next change break?');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    // with the newest running there is no next change: the page says so instead of comparing older versions
    body = draw(ViewChanges, { ...props, svc: { ...svc, version: '2.0.0' }, pair: null, imp: null });
    expect(body.querySelector('#chg-next-h')!.textContent).toBe('What would my next change break?');
    expect(body.querySelector('.empty b')!.textContent).toBe('No unpublished change yet');
  });
  // U07 (RC06): the versions list and each version's state are the server's (pkg/facts service.versionStates, its Go tests)
  it('says a service with one revision has nothing to compare', () => {
    const body = draw(ViewChanges, { ...props, revs: revs.slice(0, 1), pair: null, imp: null });
    expect(body.querySelector('.empty b')!.textContent).toBe('billing has one revision');
  });
});

describe('an external system\'s Changes', () => {
  it('reads the move of its inferred contract and never counts a consumer as fine', () => {
    const imp = impact({ gate: 'unverified', external: { identity: 'stripe', change: { from: '0.0.1', to: '0.0.2', checked: false, openapiTo: 'sha256:b' } }, consumers: { ...impact().consumers, items: [consumer('checkout', '', 'inferred', { effect: 'attention' }), consumer('ledger', '', 'inferred', { effect: 'unknown' })], byOutcome: [{ key: 'attention', count: 1 }, { key: 'unknown', count: 1 }] } });
    const body = draw(ViewExtChanges, { name: 'stripe', ext: { key: 'stripe', name: 'Stripe', version: '', owner: '' }, imp, page: 1 });
    expect(body.querySelector('h2')!.textContent).toBe('Who does a change to it reach?');
    expect(body.querySelector('.faside .stamp')!.textContent).toBe('Unverified');
    expect([...body.querySelectorAll('.faside a.chipl')].map((a) => [a.getAttribute('aria-label'), a.textContent, a.classList.contains('muted')])).toEqual([['checkout: affected', 'checkout', false], ['ledger: unknown', 'ledger', true]]);
    // R7-06: titled Changes like every other changes page, and a partial answer never sits beside a bare 0 unknown
    expect(body.querySelector('h1')!.textContent).toContain('stripe · Changes');
    expect(body.querySelector('.sankey')!.textContent).toContain('OpenAPI document moved');
  });
});

describe('the changes data', () => {
  it('lists a typed name at once from the services read with the page, prefix matches first; a version waits for the server', () => {
    const pool = [{ key: 'k1', name: 'shipping-payments', version: '1.0.0', owner: 'ops' }, { key: 'k2', name: 'payments', version: '2.0.0', owner: 'pay' }, { key: 'k3', name: 'orders', version: '', owner: '' }];
    expect(suggestNow(pool, 'Pay')!.map((x) => [x.name, x.why])).toEqual([['payments', '2.0.0 · pay'], ['shipping-payments', '1.0.0 · ops']]);
    expect(suggestNow(pool, 'payments@1')).toBeNull();
    expect(suggestNow(pool, '  ')).toBeNull();
  });
  it('counts may-degrade and attention as unknown and nothing as compatible in an event answer', () => {
    const ev = impact({ event: { kind: 'unavailable', service: 'billing' }, consumers: { ...impact().consumers, byOutcome: [{ key: 'breaks', count: 2 }, { key: 'may-degrade', count: 1 }, { key: 'unknown', count: 1 }] } });
    expect(tallyOf(ev)).toEqual({ inc: 2, unk: 2, ok: 0 });
    expect(verdictOf(consumer('a', 'compatible', 'declared', { effect: 'may-degrade' }), true)).toBe('unk');
    expect(verdictOf(consumer('a', '', 'unknown'), false)).toBe('unk');
  });

  it('names a blocked change\'s refusal codes with their next step, and says nothing applied to a proposal', () => {
    const props = { svc, revs, pair: [revs[1], revs[0]], mode: '' as const, imp: impact(), landed: [], code: null, page: 1 };
    const refusals = [
      { code: 'DependencyRangeBroken', message: 'checkout accepts ^1.0', path: 'checkout', cli: 'pacto impact a b' },
      { code: 'DependencyRangeBroken', message: 'ledger accepts ^1.2', path: 'ledger', cli: 'pacto impact a b' },
    ];
    let body = draw(ViewChanges, { ...props, imp: impact({ refusals, refusalsTotal: 2 }) });
    const box = body.querySelector('.chg-ref')!;
    expect(box.querySelector('b')!.textContent).toBe('Would it be stopped? Yes, because:'); // question wording (R6-26)
    // each refusal reads as its cause and one next step (flow audit B6): the code stays on data-code, never as text
    expect([...box.querySelectorAll('[data-refusal]')].map((x) => x.getAttribute('data-code'))).toEqual(['DependencyRangeBroken', 'DependencyRangeBroken']);
    expect(box.textContent).not.toContain('DependencyRangeBroken');
    expect(box.textContent).toContain('Checkout accepts ^1.0.');
    expect(box.querySelector('code')!.textContent).toBe('pacto impact a b');
    expect(box.textContent).not.toContain('Pacto applied nothing');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    const proposed = { key: 'oci://r/billing@sha256:p', v: '3.0.0', tag: 'proposed' };
    body = draw(ViewChanges, { ...props, pair: [revs[1], proposed], proposal: proposed.key, imp: impact({ refusals, refusalsTotal: 2 }) });
    expect(body.querySelector('.chg-ref b')!.textContent).toBe('Would it be stopped? Yes: billing 3.0.0, because:');
    expect(body.querySelector('.chg-ref')!.textContent).toContain('Pacto applied nothing.');
    // a proposal is no revision to pick: the page names it instead of offering From and To
    expect(body.querySelector('.chg-prop')!.textContent).toBe('1.4.0 → 3.0.0 proposed, not published');
    expect(body.querySelector('[data-chg="to"]')).toBeNull();
  });

  // at scale: 3,000 consumers with long names, the breaking lane draws eight, each naming its owner, and Show all opens
  // the rest in place
  it('caps each lane at eight over 3,000 consumers, the breaking ones naming owner and cluster', () => {
    const items = Array.from({ length: 3000 }, (_, i) => consumer(`consumer-${i}-${'n'.repeat(150)}`, i % 3 ? 'compatible' : 'incompatible', 'declared'));
    const body = draw(ViewChanges, { svc, revs, pair: [revs[1], revs[0]], mode: '', imp: impact({ consumers: { ...impact().consumers, items, total: 3000, matching: 3000, count: 3000 } }), landed: [], code: null, page: 1 });
    const inc = body.querySelector('.vlane.vl-err')!;
    expect(inc.querySelectorAll('.chipl').length).toBe(8);
    expect(inc.querySelector('.chipl [data-owner]')!.textContent).toBe('· team-consumer-0-' + 'n'.repeat(150));
    expect(inc.querySelector('.chipl .more')!.textContent).toBe('eu-prod /');
    const all = inc.querySelector<HTMLButtonElement>('button.linkb')!;
    expect(all.textContent).toBe('Show all');
    all.click(); flushSync();
    expect(inc.querySelectorAll('.chipl').length).toBe(1000);
    // the consumers lead: the lanes come before the drawing, and what changed waits below it
    const html = body.innerHTML;
    expect(html.indexOf('class="vlanes"')).toBeLessThan(html.indexOf('<svg'));
  });

  it('compares a proposal with what runs, by its reference', async () => {
    const post = vi.spyOn(api, 'fleetImpactByIdentity').mockResolvedValue(impact());
    await impactProposal(svc, revs[1], 'oci://r/billing@sha256:p');
    expect(post).toHaveBeenCalledWith({ serviceKey: 'billing', fromRevisionKey: 'r2', toRef: 'oci://r/billing@sha256:p', limit: 50, offset: 0 });
    await impactContract(svc, revs[1], 'service:\n  name: billing\n');
    expect(post).toHaveBeenLastCalledWith({ serviceKey: 'billing', fromRevisionKey: 'r2', toContract: 'service:\n  name: billing\n', limit: 50, offset: 0 });
  });

  // B7: the one version list is the served service.versionStates, its revision key in the fourth column
  it('reads the one version list from the served fact, unpublished versions naming no revision', async () => {
    const rows = ['2.0.0\tnext\t\tr3', '1.4.0\trunning\tprod,staging\tr2', '1.3.5\tunpublished\tdev\t', '1.3.0\tolder\t\tr1'];
    vi.spyOn(api, 'facts').mockResolvedValue({ facts: [{ key: 'service.versionStates', scope: { object: 'billing' }, total: rows.length, known: true, rows, unit: 'version', asOf: '' }] } as never);
    const list = await versionList('billing');
    expect(list!.map((r) => [r.v, r.state, r.key, r.envs.join(',')])).toEqual([['2.0.0', 'next', 'r3', ''], ['1.4.0', 'running', 'r2', 'prod,staging'], ['1.3.5', 'unpublished', '', 'dev'], ['1.3.0', 'older', 'r1', '']]);
    expect(defaultPair(list, (e) => e === 'prod')!.map((r) => r.key)).toEqual(['r2', 'r3']);
    // an address names a published version only: an unpublished one is no revision to compare
    expect(askedPair(list, '1.3.5..2.0.0')).toBeNull();
    expect(askedPair(list, '1.3.0..1.4.0')!.map((r) => r.key)).toEqual(['r1', 'r2']);
  });

  // B7 property: over generated histories, the default pair is production's running version → the next candidate
  it('opens on running in production → the next candidate, over generated histories', () => {
    const rng = (seed: number) => { let x = seed; return () => ((x = (x * 1103515245 + 12345) % 2147483648) / 2147483648); };
    const ENVS = ['dev', 'staging', 'prod', 'prod-eu'], isProd = (e: string) => e.startsWith('prod');
    for (let seed = 1; seed <= 400; seed++) {
      const r = rng(seed), n = 1 + Math.floor(r() * 12);
      // newest first; a version that runs is running (or unpublished without a key), above every run the newer ones are next
      const runs = Array.from({ length: n }, () => (r() < 0.35 ? ENVS.filter(() => r() < 0.4) : []));
      const top = runs.findIndex((e) => e.length);
      const list = runs.map((envs, i) => {
        const unpub = envs.length > 0 && r() < 0.15;
        const state = envs.length ? (unpub ? 'unpublished' : 'running') : (top < 0 ? i === 0 : i < top) ? 'next' : 'older';
        return { v: `${n - i}.0.0`, key: unpub ? '' : `k${n - i}`, envs, state } as const;
      }).map((x) => ({ ...x, envs: [...x.envs] }));
      const pair = defaultPair(list, isProd);
      const next = list.find((x) => x.state === 'next' && x.key);
      const running = list.filter((x) => x.state === 'running');
      if (!next) { expect(pair, `seed ${seed}: no next candidate`).toBeNull(); continue; }
      const want = running.find((x) => x.envs.some(isProd)) ?? running.at(-1) ?? list.find((x) => x.state === 'older');
      if (!want) { expect(pair, `seed ${seed}: nothing to compare from`).toBeNull(); continue; }
      expect(pair, `seed ${seed}`).not.toBeNull();
      expect(pair![1], `seed ${seed}: to is the newest next`).toBe(next);
      expect(pair![0], `seed ${seed}: from runs in production when anything does`).toBe(want);
      expect(fromOf(list, isProd)).toBe(want);
      expect(pair!.every((x) => x.key), `seed ${seed}: both sides are published revisions`).toBe(true);
    }
  });
  it('reads what runs now as the oldest version its targets run, in the server\'s semver order; none named is unknown', async () => {
    // R15-fields: the order is the server's (POST /api/versions/order); a prerelease runs before its release
    const order = vi.spyOn(api, 'versionOrder').mockImplementation(async (vs) => ({ versions: [...vs].reverse() }));
    order.mockResolvedValueOnce({ versions: ['2.2.0', '2.2.0-rc.1'] });
    expect(await runningVersion(['2.2.0-rc.1', '2.2.0', '', '2.2.0-rc.1']), 'the server\'s order, never string order').toBe('2.2.0-rc.1');
    expect(order).toHaveBeenCalledWith(['2.2.0-rc.1', '2.2.0']);
    expect(await runningVersion(['', ''])).toBe('');
    order.mockRejectedValueOnce(new Error('down'));
    expect(await runningVersion(['10.0.0', '9.1.0']), 'an order Pacto could not read is unknown').toBe('');
  });
  it('never reads Clear with an incompatible caller', () => {
    expect(gateOf('clear', { inc: 1 })).toEqual(['Blocked', 'err']);
    expect(gateOf('unverified', { inc: 0 })).toEqual(['Unverified', 'unk']);
    expect(gateOf('clear', { inc: 0 })).toEqual(['Clear', 'ok']);
    expect(gateOf('', { inc: 0 })).toEqual(['Unknown', 'unk']);
  });

  it('resolves a key first, then an exact name; several names are ambiguous', async () => {
    const page = (entities: object[]) => Promise.resolve({ entities } as Awaited<ReturnType<typeof api.fleetEntities>>);
    vi.spyOn(api, 'fleetEntities').mockReturnValueOnce(page([ref('Stripe', 'external'), { ...ref('x', 'external'), key: 'stripe', label: 'Stripe' }]));
    expect(await resolve('external', 'stripe')).toMatchObject({ key: 'stripe' });
    vi.spyOn(api, 'fleetEntities').mockReturnValueOnce(page([{ ...ref('a'), key: 'reg/a' }, { ...ref('a'), key: 'reg2/a' }]));
    expect(await resolve('service', 'a')).toBe('ambiguous');
    forget();
    vi.spyOn(api, 'fleetEntities').mockReturnValueOnce(page([ref('ab')]));
    expect(await resolve('service', 'a')).toBeNull();
  });

  it('resolves as the entity pages do: an inferred service by its workload key\'s last step (frontend-10)', async () => {
    const page = (entities: object[]) => Promise.resolve({ entities } as Awaited<ReturnType<typeof api.fleetEntities>>);
    forget();
    vi.spyOn(api, 'fleetEntities').mockReturnValueOnce(page([{ ...ref('workload checkout'), key: 'inferred:k8s/shop/checkout', version: '' }]));
    expect(await resolve('service', 'checkout')).toMatchObject({ key: 'inferred:k8s/shop/checkout' });
    forget();
    vi.spyOn(api, 'fleetEntities').mockReturnValueOnce(page([{ ...ref('svc:a'), key: 'svc:b' }, { ...ref('other'), key: 'svc:a', version: '1.2.0' }]));
    expect(await resolve('service', 'svc:a'), 'a key wins over a label').toMatchObject({ key: 'svc:a', version: '1.2.0' });
  });

  it('turns the compare form\'s words into fleet-compare names', () => {
    expect(['running in production', 'Latest', 'last breaking', 'first version', '1.2.0'].map(compareToken)).toEqual(['running:production', 'latest', 'last-breaking', 'first', '1.2.0']);
  });
});

const hist = (over: Partial<HistoryWindow> = {}): HistoryWindow => ({
  service: ref('billing'), revisions: 7, matching: 7, completeness: 'complete', meta,
  bins: [{ start: '2026-01-01T00:00:00Z', end: '2026-02-01T00:00:00Z', revisions: 3 }, { start: '2026-02-01T00:00:00Z', end: '2026-03-01T00:00:00Z', revisions: 4, breaking: 1, held: 1 }],
  ticks: [{ key: 'r1', version: '1.0.0', at: '2026-01-02T00:00:00Z' }, { key: 'r5', version: '2.0.0', at: '2026-02-10T00:00:00Z' }],
  marks: [{ key: 'r5', class: 'breaking', version: '2.0.0', at: '2026-02-10T00:00:00Z', reason: 'removes PUT /x' }, { key: 'r7', class: 'held', version: '3.0.0', at: '2026-02-20T00:00:00Z' }],
  running: [{ key: 'r6', version: '2.0.1', environment: 'production', targets: 2, at: '2026-02-15T00:00:00Z' }],
  anchors: { first: { key: 'r1', version: '1.0.0', at: '2026-01-02T00:00:00Z' }, latest: { key: 'r6', version: '2.0.1', at: '2026-02-15T00:00:00Z' }, lastBreaking: { key: 'r5', version: '2.0.0', at: '2026-02-10T00:00:00Z' } },
  groups: [
    { label: '3.0', steps: [{ key: 'r7', version: '3.0.0', class: 'held', at: '2026-02-20T00:00:00Z' }] },
    { label: '2.0', steps: [{ key: 'r6', version: '2.0.1', class: 'compatible', at: '2026-02-15T00:00:00Z', signers: ['ci@acme'] }, { key: 'r5', version: '2.0.0', class: 'breaking', reason: 'removes PUT /x', at: '2026-02-10T00:00:00Z' }] },
    { label: '1.0', steps: [{ key: 'r4', version: '1.0.4', class: 'compatible', folded: 3, through: { key: 'r4', version: '1.0.4' }, at: '2026-01-20T00:00:00Z' }, { key: 'r1', version: '1.0.0', class: 'initial', at: '2026-01-02T00:00:00Z' }] },
  ],
  ...over,
}) as HistoryWindow;

describe('the history section', () => {
  it('groups the window\'s revisions by major and minor and folds a run of compatible patches', async () => {
    history.replaceState(null, '', '#/services/billing/contract?gx=1.0,2.0');
    // a group's breaking count is served (pkg/facts history.groupBreaking over every revision of the group)
    const { serveFacts, settle } = await import('../../data/facts.testkit.ts');
    serveFacts({ 'history.groupBreaking|||||billing@2.0': { total: 1, known: true, rows: ['2.0.0'], unit: 'breaking change' } });
    const body = draw(HistorySection, { name: 'billing', read: { full: hist(), win: hist(), a: 0, b: 1 }, curVer: '2.0.1' });
    await settle();
    expect([...body.querySelectorAll('.vgt')].map((e) => e.textContent)).toEqual(['3.x › 3.0', '2.x › 2.0', '1.x › 1.0']);
    expect(body.querySelector('.vfold b')!.textContent).toBe('compatible patches');
    expect(body.querySelector('.vs2.on .vstep2')!.getAttribute('href')).toBe('#/services/billing/v/2.0.1');
    expect(body.querySelector('.vg.open .pill.e')!.textContent?.replace(/\s+/g, ' ')).toBe('✕ 1');
    expect(body.querySelector('h2')!.textContent).toBe('How has this contract changed over time?');
  });

  it('opens a compared pair in the one version-diff view, the service\'s Changes tab (R13-28)', () => {
    history.replaceState(null, '', '#/services/billing/contract');
    const body = draw(HistorySection, { name: 'billing', read: { full: hist(), win: hist(), a: 0, b: 1 } });
    const f = body.querySelector<HTMLFormElement>('[data-hcmp]')!;
    f.querySelector<HTMLInputElement>('[name=a]')!.value = '1.0.0'; f.querySelector<HTMLInputElement>('[name=b]')!.value = '2.0.1';
    f.dispatchEvent(new Event('submit', { cancelable: true }));
    expect(location.hash).toBe('#/services/billing/changes?compare=1.0.0..2.0.1');
  });

  it('compares what runs with the latest, or the revision before the latest when the latest runs (contracts-03)', () => {
    history.replaceState(null, '', '#/services/billing/contract');
    const a = (h: HistoryWindow) => [...draw(HistorySection, { name: 'billing', read: { full: h, win: h, a: 0, b: 1 } }).querySelectorAll<HTMLInputElement>('input[name=a]')].at(-1)!.value;
    expect(a(hist())).toBe('2.0.0');
    expect(a(hist({ running: [{ key: 'r5', version: '2.0.0', environment: 'production', targets: 2, at: '2026-02-10T00:00:00Z' }] }))).toBe('running in production');
  });

  it('suggests versions and signers to jump to, and ends the strip where the window ends (contracts-06, contracts-26)', () => {
    history.replaceState(null, '', '#/services/billing/contract');
    const body = draw(HistorySection, { name: 'billing', read: { full: hist(), win: hist(), a: 0, b: 1 } });
    expect(body.querySelector('input[name=j]')!.getAttribute('list')).toBe('jump-billing');
    expect([...body.querySelectorAll('#jump-billing option')].map((o) => (o as HTMLOptionElement).value)).toEqual(['3.0.0', '2.0.1', '2.0.0', '1.0.4', '1.0.0', 'ci@acme']);
    expect(body.querySelector('[role=slider][data-side=lo]')!.getAttribute('aria-valuetext')).toBe('2026-01-01');
    expect(body.querySelector('[role=slider][data-side=hi]')!.getAttribute('aria-valuetext')).toBe('2026-03-01');
  });

  it('says an undated history is undated instead of an empty window (contracts-33)', () => {
    history.replaceState(null, '', '#/services/billing/contract?gx=2.0');
    const undated = hist({ bins: [], groups: [{ label: '2.0', steps: [{ key: 'r6', version: '2.0.1', class: 'compatible' }] }] });
    const body = draw(HistorySection, { name: 'billing', read: { full: undated, win: undated, a: 0, b: 0 } });
    expect(body.textContent).toContain('Undated: no source says when it read these revisions');
    expect(body.textContent).not.toMatch(/Window\s+–/);
    expect(body.querySelector('[data-hd=from]')).toBeNull();
    expect(body.querySelector('.vgh .more')!.textContent).toBe('undated');
  });

  it('picks A then B and opens their compare', () => {
    history.replaceState(null, '', '#/services/billing/contract?gx=2.0');
    const body = draw(HistorySection, { name: 'billing', read: { full: hist(), win: hist(), a: 0, b: 1 } });
    (body.querySelector('.pick[data-pick="2.0.0"]') as HTMLButtonElement).click();
    expect(location.hash).toContain('ca=2.0.0');
  });

  it('opens the groups of the page\'s revision and the compared pair until the address picks groups', () => {
    history.replaceState(null, '', '#/services/billing/contract?compare=1.0.0..2.0.1');
    let body = draw(HistorySection, { name: 'billing', read: { full: hist(), win: hist(), a: 0, b: 1 } });
    expect([...body.querySelectorAll('.vg.open .vgt')].map((e) => e.textContent)).toEqual(['2.x › 2.0', '1.x › 1.0']);
    expect(body.querySelector('.vg.open .vgh')!.getAttribute('href')).toBe('#/services/billing/contract?compare=1.0.0..2.0.1&gx=1.0');
    unmount(app!); document.body.innerHTML = '';
    history.replaceState(null, '', '#/services/billing/v/3.0.0?gx=none');
    body = draw(HistorySection, { name: 'billing', read: { full: hist(), win: hist(), a: 0, b: 1 }, curVer: '3.0.0', focus: ['3.0.0'] });
    expect(body.querySelectorAll('.vg.open').length).toBe(0);
  });

  it('reads the brushed window as a span of the whole history\'s bins', async () => {
    const spy = vi.spyOn(api, 'fleetHistory').mockImplementation(async () => hist());
    const r = await loadHistory('billing', new URLSearchParams('hw=1-1&fb=1'));
    expect(r).toMatchObject({ a: 1, b: 1 });
    expect(spy).toHaveBeenLastCalledWith({ service: 'billing', since: '2026-02-01T00:00:00Z', until: '2026-03-01T00:00:00Z', breaking: true });
  });

  it('sends the last visit with the whole span, so the server can anchor "Since my last visit"', async () => {
    const spy = vi.spyOn(api, 'fleetHistory').mockImplementation(async () => hist());
    await loadHistory('billing', new URLSearchParams(), '2026-02-15T00:00:00Z');
    expect(spy).toHaveBeenNthCalledWith(1, { service: 'billing', lastVisit: '2026-02-15T00:00:00Z' });
  });
});

describe('the compare of two revisions', () => {
  // R11-31 (RC56): an added list names what it adds
  it('names each dependency it adds', () => {
    const cmp = { service: ref('billing'), a: { key: 'r1', version: '1.0.0' }, b: { key: 'r2', version: '1.1.0' }, classification: 'NON_BREAKING', completeness: 'complete', steps: 1, meta,
      changes: [{ category: 'dependencies', path: 'dependencies', type: 'added', to: 'ledger, payments', classification: 'NON_BREAKING', introducedBy: { key: 'r2', version: '1.1.0' } }] } as RevisionCompare;
    const body = draw(AggDiff, { name: 'billing', cmp });
    expect(body.querySelector('[data-diff-named]')!.textContent).toBe('ledger, payments');
  });
  it('lists every change by section with the revision that introduced it', () => {
    const cmp = { service: ref('billing'), a: { key: 'r1', version: '1.0.0' }, b: { key: 'r6', version: '2.0.1' }, classification: 'BREAKING', completeness: 'complete', steps: 5, meta,
      changes: [{ category: 'operations', path: 'PUT /x', type: 'removed', classification: 'BREAKING', introducedBy: { key: 'r5', version: '2.0.0' } }, { category: 'configuration', path: 'retryBudget', type: 'added', classification: 'NON_BREAKING' }] } as RevisionCompare;
    const body = draw(AggDiff, { name: 'billing', cmp });
    expect(body.querySelector('h2')!.textContent).toBe('What changed from 1.0.0 to 2.0.1?');
    const removed = body.querySelector('.vdiff section')!;
    expect(removed.querySelector('.dchip.del')!.textContent).toBe('✕removes PUT /xremoved in 2.0.0');
    const nc = [...body.querySelectorAll('.vdiff section')].find((s) => s.querySelector('h3')!.textContent === 'Not comparable')!;
    expect(nc.querySelector('.dchip.unk')!.textContent).toContain('adds retry budget');
    // R7-06: the empty sections fold into one line, never a box that says none
    expect([...body.querySelectorAll('.vdiff section h3')].map((h) => h.textContent)).toEqual(['Operations removed', 'Not comparable']);
    expect(body.querySelector('[data-diff-empty]')!.textContent).toMatch(/^No change in operations added, accepted ranges, configuration/);
  });
});

// contracts-23: a change names its operation and field, never a raw JSON path
describe('pathWords', () => {
  it('reads an OpenAPI path as words and keeps any other path', async () => {
    const { pathWords } = await import('./changes.ts');
    expect(pathWords('openapi.paths[/payments/{id}].methods[GET].responses[200].content.application/json.schema.properties.currency')).toBe('GET /payments/{id} response 200 field currency');
    expect(pathWords('openapi.paths[/orders].methods[POST].requestBody.content.application/json.schema.properties.total')).toBe('POST /orders request body field total');
    expect(pathWords('service.version')).toBe('version') // R8-18: a contract key reads as the field it names;
    // R7-06: an OpenAPI path with no method reads as its endpoint
    expect(pathWords('openapi.paths[/status]')).toBe('the /status endpoint');
    // flow audit B6: a contract key never reads as a label
    expect(pathWords('pactoVersion')).toBe('contract format');
    expect(pathWords('configurations.db.values.backupBucket')).toBe('configurations.db.values.backup bucket');
    // an AsyncAPI payload reads as its channel's message, and the field name is a value a page draws apart
    expect(pathWords('asyncapi.channels[payment.refunded].publish.message.payload.required[charge_id]')).toBe('the payment.refunded message required field charge_id');
    expect(pathWords('asyncapi.channels[payment.refunded].publish.message.payload.properties.charge_id')).toBe('the payment.refunded message field charge_id');
    const { fieldSplit } = await import('./changes.ts');
    expect(fieldSplit('POST /refunds field charge_id')).toEqual(['POST /refunds field ', 'charge_id']);
    expect(fieldSplit('the /status endpoint')).toEqual(['the /status endpoint', '']);
  });
});

// R9-23 (RC56): every change a compare draws names what it changes, for each change type the diff answers
describe('changeText names what changed', () => {
  it('names the added entries, the contract format moved to and a description', async () => {
    const { changeText } = await import('./changes.ts');
    const c = (x: Record<string, string>) => changeText({ classification: 'NON_BREAKING', ...x } as never);
    expect(c({ type: 'added', path: 'dependencies', newValue: 'ledger, billing' })).toBe('adds dependencies: ledger, billing');
    expect(c({ type: 'changed', path: 'pactoVersion', oldValue: '2.4', newValue: '2.6' })).toBe('moves to contract format 2.6 from 2.4');
    expect(c({ type: 'changed', path: 'schema.description' })).toBe("changes the schema's description");
    for (const type of ['added', 'removed', 'changed']) expect(c({ type, path: 'service.version' })).not.toMatch(/\bundefined\b| : /);
    expect(c({ type: 'removed', path: 'schema.properties.backups', oldValue: '{"additionalProperties":false}' }), 'a schema object is named, never dumped').toBe('removes field backups');
  });
});
