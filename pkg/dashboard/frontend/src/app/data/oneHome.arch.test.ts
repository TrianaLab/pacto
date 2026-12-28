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
const RAW = new Map(walk(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const));
const SRC = [...RAW].map(([f, s]) => [f, code(s)] as const);

// id: the action; action: what the person does; offers: the code that offers it (a control, never a link); homes: how many
// modules may offer it. A home says so in its own code (a comment "home: <id>" beside the control), so the registry names no
// file: a module that offers a registered action without that declaration, or more homes than the action has, fails.
export const HOMES: { id: string; action: string; offers: RegExp; homes: number }[] = [
  // OwnerEdit with no kind is a service record's: a service on its page, and an outside system (its own object) on its own
  { id: 'change-owner', action: 'change the owner of a service', offers: /<OwnerEdit\b(?![^>]*(?:\bkind=|{kind}))|<OwnerEdit\b[^>]*kind="service"/, homes: 2 },
  { id: 'remove-service', action: 'remove or retire a service', offers: /(?<!function )svcDelItems\(/, homes: 1 },
  // a pending member is approved where it joins (its lifecycle drawn there); the cluster page links there (R7-16) and
  // offers only a joined member's own acts
  { id: 'approve-pending-member', action: 'approve a pending member cluster', offers: /<MemberActs\b(?![^>]*pending=\{false\})/, homes: 1 },
  { id: 'approve-joined-member', action: 'approve a joined member cluster again', offers: /<MemberActs\b[^>]*pending=\{false\}/, homes: 1 },
  // the decision page's model mints Approve and Reject; the To do's model mints them for its agent prompt only
  { id: 'decide', action: 'approve or reject a decision', offers: /\[`(?:approve|hold):\$\{/, homes: 2 },
];
const declares = (s: string, id: string) => new RegExp(`home: ${id}\\b`).test(s);

it('every registered action is offered from its home; every other place links there', () => {
  const bad: string[] = [];
  for (const h of HOMES) {
    const at = SRC.filter(([, s]) => h.offers.test(s));
    for (const [f, s] of at) if (!declares(RAW.get(f)!, h.id)) bad.push(`${f} offers "${h.action}" and is not its home: link to its home instead`);
    const homes = SRC.filter(([f]) => declares(RAW.get(f)!, h.id));
    if (homes.length > h.homes) bad.push(`"${h.action}" has ${homes.length} homes (${homes.map(([f]) => f).join(', ')}), at most ${h.homes}`);
    if (!at.length) bad.push(`"${h.action}" is offered nowhere: its registry entry is stale`);
  }
  expect(bad).toEqual([]);
});
