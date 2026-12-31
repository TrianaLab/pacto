import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import PubChip from './PubChip.svelte';
import type { Off } from '../../data/api/offerings.ts';

const chip = (o: Partial<Off>) => {
  const el = document.createElement('div'); document.body.append(el);
  const c = mount(PubChip, { target: el, props: { o: { n: 'postgresql', prov: 'declared', pub: '', ...o } as Off } }); flushSync();
  const t = el.querySelector('.tag')!; const r = [t.textContent, t.getAttribute('title')]; unmount(c); el.remove(); return r;
};

describe('the provenance chip', () => {
  it('stays short when two teams claim an offering: the count in the chip, the names in its tooltip', () => {
    const [text, title] = chip({ owners: ['infra-data', 'platform'] });
    expect(text).toBe('published, teams disagree on its owner');
    expect(title).toContain('infra-data and platform');
  });
  it('names a single owner', () => {
    expect(chip({ owner: 'platform' })[0]).toBe('published, owner platform');
  });
});
