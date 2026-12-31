// cold test W8: a newcomer learns what an offering costs and whether it fits a free tier from its page, per environment,
// from block get's summary (producer.CostSummary); a price Pacto did not read is unknown, never free.
import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import PriceSection from './PriceSection.svelte';

const draw = (cost: Parameters<typeof PriceSection>[1]['cost']) => {
  const el = document.createElement('div'); document.body.append(el);
  const c = mount(PriceSection, { target: el, props: { cost, what: 'cache' } }); flushSync();
  const out = [...el.querySelectorAll('p, dt, dd, [data-price-class]')].map((x) => x.textContent?.replace(/\s+/g, ' ').trim()).join(' | '); const link = el.querySelector('a')?.getAttribute('href') ?? '';
  unmount(c); el.remove(); return [out, link];
};

describe('the price section', () => {
  it('says where each environment runs it, its free-tier fit and each class price with its page', () => {
    const [t, link] = draw({
      prod: { runs: 'provider', freeTier: 'no', said: '12.5 USD a month, no free tier', classes: [{ class: 'small', monthly: 12.5, currency: 'USD', freeTier: 'no', link: 'https://example.com/pricing', price: '12.5 USD a month' }] },
      '*': { runs: 'in-cluster', freeTier: 'yes', said: '0 USD, runs on your own nodes' },
    });
    expect(t).toContain('prod | billed by its provider; priced, no free tier');
    expect(t).toContain('class small: 12.5 USD a month');
    expect(t).toContain('every other environment | runs on your own nodes, so no provider bills it; fits a free tier');
    expect(link).toBe('https://example.com/pricing');
  });
  it('says a class billed per use in the server words, never 0 USD a month', () => {
    const [t] = draw({ '*': { runs: 'provider', freeTier: 'no', said: 'billed per use, no free tier', classes: [{ class: 'm', currency: 'USD', freeTier: 'no', usage: [{ price: 3, per: 'million input tokens' }], price: '3 USD per million input tokens' }] } });
    expect(t).toContain('class m: 3 USD per million input tokens');
    expect(t).not.toContain('0 USD');
  });
  it('says a price it did not read is unknown, never free', () => {
    expect(draw(null)[0]).toContain('Pacto read no price for cache: unknown, not free.');
    expect(draw({ '*': { freeTier: 'unknown', said: 'price unknown' } })[0]).toContain('where it runs is unknown; free tier unknown: no checked price');
  });
});
