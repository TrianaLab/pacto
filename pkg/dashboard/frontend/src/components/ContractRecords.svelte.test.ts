// The contract page's provenance, field provenance, metadata and source (#600 P20): an
// unsigned contract names who should have signed it, the digest copies whole, forty
// licences draw eight bars and one "other", the four provenances read apart, the source
// is the bundle's bytes and 200 metadata keys page at fifty.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import ContractProvenance from './ContractProvenance.svelte';
// @ts-expect-error — Svelte components have no declaration files
import FieldProvenanceRow from './FieldProvenanceRow.svelte';
// @ts-expect-error — Svelte components have no declaration files
import ContractMetadata from './ContractMetadata.svelte';
// @ts-expect-error — Svelte components have no declaration files
import ContractSource from './ContractSource.svelte';
// @ts-expect-error — Svelte components have no declaration files
import Copyable from './Copyable.svelte';
import { licenceBars, metadataView, breakExpiry, acceptedRows } from '../lib/contractFacts.ts';

const { docFn } = vi.hoisted(() => ({ docFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetRevisionDocument: docFn } };
});

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; location.hash = ''; });
const render = (C: unknown, props: Record<string, unknown>) => {
  app = mount(C as never, { target: document.body, props: props as never });
  flushSync();
  return document.body;
};
const preview = <T,>(items: T[]) => ({ total: items.length, count: items.length, truncated: false, items });

describe('provenance', () => {
  it('unsignedShowsExpectedSigner: an unsigned contract names the signer its publish.sign expects', () => {
    const el = render(ContractProvenance, { revision: {
      publish: { bundle: 'oci://ghcr.io/acme/pay', sign: { keyless: true, identity: 'https://github.com/acme/pay/.github/workflows/ci.yml@refs/heads/main', issuer: 'https://token.actions.githubusercontent.com' } },
      provenance: { sources: preview([]), bundle: { source: 'oci', checkedAt: '', signature: { status: 'unsigned', bundles: 0 }, referrers: preview([]) } },
    } });
    const chain = el.querySelector('[data-testid="sign-chain"]') as HTMLElement;
    const expected = [...chain.querySelectorAll('li')].find((li) => li.textContent?.startsWith('Expected signer'));
    expect(expected?.textContent).toContain('ci.yml@refs/heads/main');
    expect(chain.textContent).toContain('Unsigned');
    expect(chain.textContent).toContain('Owner right? not checked');
  });

  it('sbom40Licences: draws the top eight licences and folds the other 32 into one bar', () => {
    const licenses = Array.from({ length: 40 }, (_, i) => ({ license: `LIC-${i}`, count: 40 - i }));
    const { bars, rest } = licenceBars({ format: 'spdx', packages: 900, licenses, otherLicensed: 5 });
    expect(bars).toHaveLength(9);
    expect(bars[8].label).toBe('32 other licences');
    expect(bars[8].value).toBe(rest.reduce((n, l) => n + l.count, 0) + 5);
    const el = render(ContractProvenance, { revision: { provenance: { sources: preview([]) }, sbom: { format: 'spdx', packages: 900, licenses } } });
    expect(el.textContent).toContain('32 other licences');
    expect(el.querySelector('[data-testid="sbom-other-licences"]')?.textContent).toContain('LIC-39');
  });

  it('digestCopiesWhole: the digest copy control copies every character', async () => {
    const digest = `sha256:${'a1b2c3d4'.repeat(8)}`;
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });
    const el = render(Copyable, { value: digest });
    expect(el.textContent).toContain(digest);
    (el.querySelector('button') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(writeText).toHaveBeenCalledWith(digest));
  });

  it('breakExpiry: marks an expired break and one inside thirty days', () => {
    expect(breakExpiry('2026-11-01', '2026-11-27T00:00:00Z')).toBe('expired');
    expect(breakExpiry('2026-12-10', '2026-11-27T00:00:00Z')).toBe('near');
    expect(breakExpiry('2027-06-01', '2026-11-27T00:00:00Z')).toBe('');
    expect(breakExpiry(undefined, '2026-11-27T00:00:00Z')).toBe('');
  });
});

describe('field provenance', () => {
  it('fourProvenanceMarkers: declared, accepted, attested and inferred read apart without colour and are no tab stop', () => {
    const letters = ['declared', 'accepted', 'attested', 'inferred'].map((provenance) => {
      const el = render(FieldProvenanceRow, { label: 'service.owner', value: 'payments', mark: `${provenance} here`, provenance });
      const m = el.querySelector('.pl') as HTMLElement;
      expect(m.getAttribute('aria-hidden')).toBe('true');
      expect(m.tabIndex).toBe(-1);
      const out = m.textContent;
      unmount(app!); app = null; document.body.innerHTML = '';
      return out;
    });
    expect(letters).toEqual(['D', 'A', 'T', 'I']);
  });

  it('acceptedRows: each accepted range names its field, range and whether its signer was checked', () => {
    const rows = acceptedRows({ state: 'declared', signatureChecked: true, signer: { subject: 'ci', issuer: 'x', class: 'ci' }, accepted: ['dependencies[billing].compatibility ^1.2'] });
    expect(rows.map((r) => [r.field, r.value])).toEqual([['dependencies[billing].compatibility', '^1.2']]);
    expect(rows[0].note).toBe('Accepted by ci in its declaration; signature checked.');
    expect(acceptedRows({ state: 'declared', signatureChecked: true, claimedSubject: 'eve', notAccepted: 'not an allowed signer', accepted: ['x ^1'] })[0].note).toContain('not accepted: not an allowed signer');
  });
});

describe('metadata and extensions', () => {
  const keys = (n: number, p: string) => ({ scanned: n, ...preview(Array.from({ length: n }, (_, i) => ({ key: `${p}.k${i}`, value: i === 3 ? 'x'.repeat(300) : `v${i}` }))) });

  it('metadata200Keys: pages 200 keys at fifty, searches by key or value and keeps whole values', () => {
    const revision = { metadata: keys(200, 'team.labels'), extensions: keys(4, 'acme') };
    const el = render(ContractMetadata, { revision });
    expect(el.querySelectorAll('[data-testid="metadata-key"]').length).toBe(50);
    expect(el.querySelector('[data-testid="contract-metadata-pager"]')).toBeTruthy();
    const long = [...el.querySelectorAll('[data-testid="metadata-key"]')].find((c) => c.textContent?.includes('team.labels.k3'));
    expect(long?.querySelector('.copyable')?.getAttribute('title')).toBe('x'.repeat(300));
    expect(metadataView(revision.metadata, revision.extensions, 'acme.k', 0).items).toHaveLength(4);
    expect(metadataView(revision.metadata, revision.extensions, 'v199', 0).items.map((m) => m.key)).toEqual(['team.labels.k199']);
  });
});

describe('source', () => {
  it('sourceByteIdentical: the lines on screen joined are the bundle bytes', async () => {
    const content = 'pactoVersion: "2.4"\nservice:\n  name: pay   \n\n  version: 1.0.0\t# tab\n';
    docFn.mockResolvedValue({ document: { path: 'pacto.yaml', title: 'pacto.yaml', bytes: content.length, content } });
    const el = render(ContractSource, { revisionKey: 'd/pay@sha256:1' });
    await vi.waitFor(() => expect(el.querySelector('[data-testid="contract-source-code"]')).toBeTruthy());
    expect(docFn).toHaveBeenCalledWith('d/pay@sha256:1', 'pacto.yaml');
    const lines = [...el.querySelectorAll('.cs-line')].map((l) => {
      const c = l.cloneNode(true) as HTMLElement;
      c.querySelector('.cs-ln')?.remove();
      return (c.textContent ?? '').replace(/\n$/, '');
    });
    expect(lines.join('\n')).toBe(content);
  });

  it('pages a long source at 120 lines', async () => {
    const content = Array.from({ length: 300 }, (_, i) => `k${i}: v`).join('\n');
    docFn.mockResolvedValue({ document: { path: 'pacto.yaml', title: 'pacto.yaml', bytes: content.length, content } });
    const el = render(ContractSource, { revisionKey: 'd/pay@sha256:2' });
    await vi.waitFor(() => expect(el.querySelectorAll('.cs-line').length).toBe(120));
    expect(el.querySelector('[data-testid="contract-source-pager"]')).toBeTruthy();
  });
});
