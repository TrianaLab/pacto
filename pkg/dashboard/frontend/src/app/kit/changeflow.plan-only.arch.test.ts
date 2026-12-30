// #706 B2: Review's findings are the plan's alone. No ChangeFlow caller hands it findings of its own (checks), and every
// review that takes the place of a form living on another page step (steps={false} with no drawer) names where Keep
// editing goes (keep), so Keep editing never empties the review in place.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : [p]; });
const tags = walk(APP).filter((f) => f.endsWith('.svelte')).flatMap((f) => (readFileSync(f, 'utf8').match(/<ChangeFlow\b[\s\S]*?\/?>(?=\s*(?:\n|\{|<|$))/g) ?? []).map((t) => ({ f: relative(APP, f), t })));

it('finds the ChangeFlow callers', () => expect(tags.length).toBeGreaterThan(20));

it('no ChangeFlow caller passes findings of its own', () => {
  expect(tags.filter(({ t }) => /\schecks=/.test(t)).map(({ f }) => f)).toEqual([]);
});

it('a review on a page step of its own names where Keep editing goes', () => {
  expect(tags.filter(({ t }) => /\ssteps=\{false\}/.test(t) && !/\sdrawer[\s=>]/.test(t) && !/\skeep=/.test(t)).map(({ f }) => f)).toEqual([]);
});

// the builder's client copies of what the plan says (a route that serves no environment both run in, the step after publishing)
// never reach a Review: a file that renders ChangeFlow imports none of them, and the plan's after is the next step
it('no ChangeFlow host composes a plan finding or next step of its own', () => {
  const hosts = [...new Set(tags.map(({ f }) => f))];
  const copies = /\b(gatewayNote|routeWords|nextSteps|afterPublish|deliverOf)\b/;
  expect(hosts.filter((f) => copies.test(readFileSync(join(APP, f), 'utf8').match(/<script[\s\S]*?<\/script>/)?.[0] ?? ''))).toEqual([]);
});
