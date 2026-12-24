// R11-26 (RC50), the class detector: every change and every operation draws the one stepper (data/changeFlow.ts flowSteps),
// so a person never reads "Edit / Review and publish / Result" in one dialog and "Check / Confirm / Sign / Done" in the
// next. Each flow the operation registry routes (data/flows/ops.ts: changeflow -> kit/ChangeFlow, stage -> OpsGroup, a
// removal -> kit/DelMenu) reads flowSteps, and no component spells a step list of its own words for a change.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { OPS } from './flows/ops.ts';
import { flowSteps } from './changeFlow.ts';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(d, e.name)) : e.name.endsWith('.svelte') ? [join(d, e.name)] : []));
const src = (rel: string) => readFileSync(join(APP, rel), 'utf8');
// the component each route of the registry opens
const HOST: Record<string, string> = { changeflow: 'kit/ChangeFlow.svelte', stage: 'views/entity/OpsGroup.svelte' };

it('the one stepper: Edit, Review and publish, Result', () => {
  expect(flowSteps()).toEqual(['Edit', 'Review and publish', 'Result']);
  expect(flowSteps(true)).toEqual(['Edit', 'Review']);
});

it.each(Object.entries(OPS).filter(([, s]) => s.via in HOST))('%s opens a flow that draws flowSteps', (_id, s) => {
  expect(src(HOST[s.via]), HOST[s.via]).toMatch(/flowSteps\(/);
});

it('a removal draws the same stepper', () => expect(src('kit/DelMenu.svelte')).toMatch(/const STEPS = flowSteps\(\)/));

it('no component spells a change stepper of its own words', () => {
  const own = walk(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const)
    .filter(([, t]) => /\[\s*'(?:Check|Edit)',\s*'(?:Confirm|Review)[^']*',\s*'(?:Sign|Result|Done)'/.test(t));
  expect(own.map(([r]) => r)).toEqual([]);
});
