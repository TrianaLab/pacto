// A figure whose fact takes no team (the Audit log's registries, the reader's offerings, any fleet or person key) stays drawn
// under a team Showing and says, in words, that it counts the whole organization, so it never reads as the team's figure.
// A figure the server took over a team never says it, and under Showing everything nothing is added.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import FactFig from './FactFig.svelte';
import { fromWire } from '../data/fact.svelte.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; location.hash = ''; });
const F = (key: string, scope: Record<string, string>, unit: string) => fromWire({ key, total: 3, known: true, rows: [], unit, scope, asOf: '' });
const drawn = (hash: string, f: ReturnType<typeof F>, bare = false) => {
  location.hash = hash;
  const d = document.createElement('p'); document.body.append(d);
  apps.push(mount(FactFig, { target: d, props: { f, bare } }));
  flushSync();
  return { text: d.textContent!.replace(/\s+/g, ' ').trim(), title: d.querySelector('.fact')!.getAttribute('title') ?? '' };
};
const ORG = 'across the organization';

it('an organization-wide figure under a team Showing says so in words', () => {
  for (const [key, unit] of [['audit.registries', 'registry'], ['offerings.requestable', 'offering']])
    expect(drawn('#/audit?show=team:billing', F(key, {}, unit)).text, key).toContain(ORG);
  expect(drawn('#/?show=team:billing,team:growth', F('clusters.listed', {}, 'cluster')).text).toContain(ORG);
});

it('a team-scoped or one-object figure never says it, and Showing everything adds nothing', () => {
  expect(drawn('#/?show=team:billing', F('services.error', { team: 'team:billing' }, 'service')).text).not.toContain(ORG);
  expect(drawn('#/?show=team:billing', F('services.error', { service: 'payments' }, 'service')).text).not.toContain(ORG);
  expect(drawn('#/audit?show=all', F('audit.registries', {}, 'registry')).text).not.toContain(ORG);
});

it('a bare figure leaves the words to its sentence, as it leaves its unit, and its label still says them', () => {
  const b = drawn('#/audit?show=team:billing', F('audit.registriesRead', {}, 'registry'), true);
  expect(b.text).toBe('3');
  expect(b.title).toContain(ORG);
});

// every figure still read is busy, as kit/Waiting is, so a page never reports drawn while a '…' will still grow into its
// words and move what sits beside it (stress build-path: the ladder legend's figures moved the legend after it drew)
it('a figure still read marks itself busy, and an answered one is not', () => {
  const d = document.createElement('p'); document.body.append(d);
  apps.push(mount(FactFig, { target: d, props: { f: { state: 'loading', key: 'ladders.followers' } } }));
  flushSync();
  expect(d.querySelector('.fact')!.getAttribute('aria-busy')).toBe('true');
  for (const f of [F('ladders.followers', {}, 'service'), fromWire({ key: 'ladders.followers', total: 0, known: false, rows: [], unit: 'service', scope: {}, asOf: '' })]) {
    const e = document.createElement('p'); document.body.append(e);
    apps.push(mount(FactFig, { target: e, props: { f } }));
    flushSync();
    expect(e.querySelector('.fact')!.hasAttribute('aria-busy')).toBe(false);
  }
});
