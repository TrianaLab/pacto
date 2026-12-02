/**
 * An environment offering's Targets block (515-S13): collapsed, one card per target
 * with its state in words beside the glyph, the ProviderConfig it maps to, and the
 * code and next step in the tip; risk says it is a risk.
 */
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import OfferingEntity from './OfferingEntity.svelte';

let cleanup: (() => void) | null = null;
afterEach(() => { cleanup?.(); cleanup = null; vi.unstubAllGlobals(); });

const target = (name: string, state: string, extra: Record<string, string> = {}) => ({
  name, state, parameter: 'target', providerConfig: `aws.upbound.io/v1beta1/ProviderConfig/${name}`, reason: `${name} reason`, ...extra,
});

function render(targets: unknown) {
  vi.stubGlobal('matchMedia', (q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} }));
  const el = document.createElement('div');
  document.body.appendChild(el);
  const c = mount(OfferingEntity, { target: el, props: { detail: { entity: { kind: 'offering', key: 'environment-cloud' }, offering: { targets } } } });
  flushSync();
  cleanup = () => { unmount(c); el.remove(); };
  return el;
}

describe('OfferingEntity Targets', () => {
  const targets = { completeness: 'complete', asOf: '2026-12-01T10:00:00Z', items: [
    target('prod-eu', 'unavailable', { code: 'ProviderConfigMissing', next: "ask a platform admin to create ProviderConfig 'prod-eu' with federated identity" }),
    target('dev-eu', 'available'),
    target('lab-eu', 'risk'),
  ] };

  it('stays collapsed until opened, then shows each target with its state in words', () => {
    const el = render(targets);
    const block = el.querySelector('[data-testid="offering-targets"]')!;
    expect(block.textContent).toContain('Targets');
    expect(block.querySelectorAll('[data-testid="offering-target"]')).toHaveLength(0);
    const details = block.querySelector('details') as HTMLDetailsElement;
    expect(details.open).toBe(false);
    details.open = true;
    details.dispatchEvent(new Event('toggle'));
    flushSync();
    const cards = [...block.querySelectorAll('[data-testid="offering-target"]')] as HTMLElement[];
    expect(cards.map((c) => c.dataset.state)).toEqual(['unavailable', 'available', 'risk']);
    expect(cards[0].textContent).toContain('unavailable');
    expect(cards[0].textContent).toContain('ProviderConfig prod-eu');
    expect(cards[2].textContent).toContain('risk: static keys');
    const tip = cards[0].textContent ?? '';
    expect(tip).toContain('Code ProviderConfigMissing');
    expect(tip).toContain("Next: ask a platform admin to create ProviderConfig 'prod-eu'");
  });

  it('is absent for an offering whose targets need no ProviderConfig', () => {
    expect(render(undefined).querySelector('[data-testid="offering-targets"]')).toBeNull();
  });
});
