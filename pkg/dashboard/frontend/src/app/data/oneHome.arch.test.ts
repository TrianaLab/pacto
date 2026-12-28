// R17-12 (RC101): one home per action. An action a person takes on an object is offered by one component on one page (its
// home); every other place links there. The round found Approve and Reject in four places (the decision page, the Delivery
// chip dialog with its own confirm, the palette's confirm), Change owner and Remove both under the service page's More and
// in the builder's panel, and a cluster approval with a modal of its own. HOMES names each action, the code that offers it
// and the one module that may: this reads every module and fails one that offers a registered action outside its home.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !/\.(test|typetest)\.ts$/.test(f) ? [p] : []; });
// a module's code without its comments: a comment that names an action offers nothing
const code = (s: string) => s.replace(/<!--[^]*?-->/g, '').replace(/^\s*\/\/.*$/gm, '');
const SRC = walk(APP).map((f) => [relative(APP, f), code(readFileSync(f, 'utf8'))] as const);

// action: what the person does; offers: the code that offers it (a control, never a link); home: the one module that may
export const HOMES: { action: string; offers: RegExp; home: string[] }[] = [
  // OwnerEdit with no kind is a service record's: a service on its page, an outside system (its own object) on its own
  { action: 'change the owner of a service', offers: /<OwnerEdit\b(?![^>]*(?:\bkind=|{kind}))|<OwnerEdit\b[^>]*kind="service"/, home: ['views/entity/ViewService.svelte', 'views/entity/ViewExternal.svelte'] },
  { action: 'remove or retire a service', offers: /svcDelItems\(/, home: ['views/entity/ViewService.svelte', 'kit/del.ts'] },
  // a pending member is approved where it joins (its lifecycle drawn there); the cluster page links there (R7-16) and
  // offers only a joined member's own acts
  { action: 'approve a pending member cluster', offers: /<MemberActs\b(?![^>]*pending=\{false\})/, home: ['views/ops/ViewAddCluster.svelte'] },
  { action: 'approve a joined member cluster again', offers: /<MemberActs\b[^>]*pending=\{false\}/, home: ['views/entity/ViewCluster.svelte'] },
  { action: 'approve or reject a decision', offers: /\[`(?:approve|hold):\$\{/, home: ['data/api/decision.ts', 'data/attention.svelte.ts'] },
];

it('every registered action is offered from its one home; every other place links there', () => {
  const bad: string[] = [];
  for (const h of HOMES) for (const [f, s] of SRC) if (h.offers.test(s) && !h.home.includes(f)) bad.push(`${f} offers "${h.action}", whose home is ${h.home.join(', ')}: link there instead`);
  expect(bad).toEqual([]);
  // every home still offers it: a registry entry whose action moved names a home that offers nothing
  for (const h of HOMES) expect(SRC.some(([f, s]) => h.home.includes(f) && h.offers.test(s)), h.action).toBe(true);
});
