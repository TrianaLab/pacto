import type { May } from '../../kit/acting.ts';
import { withArticle } from '../../kit/words.ts';
// RC70 (audit r6 R6-36), the one Add-list action of the service builder. Every entry of the Add list is one of these kinds,
// and a click on it does what its kind says, said on the entry itself and in the list's hint: an offering the service uses
// is added and connected to it at once; a service to call is placed and called from it at once; a shared gateway routes the
// service through it; an attachable goes on a block (asked when more than one could take it); a golden path starts a new
// service. No kind only places a block without saying so. addItem.test.ts walks every kind.
export const ADD_KINDS = ['use', 'call', 'route', 'attach', 'start'] as const;
export type AddKind = (typeof ADD_KINDS)[number];
export type AddEntry = { offering?: string; gp?: unknown; svc?: string; gw?: boolean };

export function addKindOf(it: AddEntry, attachable: (offering?: string) => boolean): AddKind {
  if (it.gp) return 'start';
  if (it.svc) return it.gw ? 'route' : 'call';
  return attachable(it.offering) ? 'attach' : 'use';
}

// what a click on an entry does, in one sentence, from its kind: the entry's title and the screen reader's description
export function addSays(k: AddKind, scope: string, label: string): string {
  switch (k) {
    case 'use': return `A click adds ${label} to ${scope} and connects it: ${scope} uses it once you publish.`;
    case 'call': return `A click places ${label} and connects it: ${scope} calls ${label} once you publish.`;
    case 'route': return `A click routes ${scope} through ${label}: it receives the traffic of ${scope} and connects at once.`;
    case 'attach': return `A click asks which block ${label} goes on when more than one can take it, then connects it there.`;
    case 'start': return `A click starts a new service from ${label}; it does not connect to ${scope}.`;
  }
}

// the Add list's hint under the entries: one line for every kind, so the list never promises one thing and does another
export const addHintOf = (scope: string) => `A click adds to ${scope} and connects it: an offering ${scope} uses, a service it calls. Something that goes on another block, such as a certificate or a backup, asks which one. Or drag it onto a block.`;

// what kind of thing a drawing model is, in words (offering-cache: a cache); '' for a model that is no kind a service uses
export const kindWordOf = (model: string): string => {
  const k = /^offering-(.+)$/.exec(model)?.[1];
  return k && k !== 'other' ? withArticle(k) : '';
};

// the duplicate-kind warning: what the service already uses of the same kind as the entry ('' when nothing). uses: each
// block the service uses on the drawing, with its model (one rule: the canvas's offModel, as the Add list's icons read it)
export function dupKindWarn(scope: string, label: string, model: string, uses: readonly { name: string; model: string }[]): string {
  const w = kindWordOf(model);
  if (!w) return '';
  const same = uses.filter((u) => u.model === model && u.name !== label).map((u) => u.name);
  if (!same.length) return '';
  const list = same.length === 1 ? same[0] : `${same.slice(0, -1).join(', ')} and ${same.at(-1)}`;
  return `${scope} already uses ${list}, ${same.length === 1 ? w : `each ${w}`}: add ${label} only if it needs another one.`;
}

// ── R14-01 (RC85 consumer): the start doors and the one gate every door intent passes ──
// START_DOORS: the five ways a new service starts. The picker lists every one whatever the person's permission state
// (loading, unknown, view-only or able): a newcomer always sees how a service starts. A door that cannot act for this
// person says why on itself; none is ever left out.
export const START_DOORS = [
  ['golden-path', 'From a golden path', 'A ready template your platform team keeps'],
  ['scratch', 'From scratch', 'A name, an owner and its interfaces; fine tune it in its panel'],
  ['workload', 'From a running workload', 'Adopt a Deployment or StatefulSet Pacto found'],
  ['repo', 'From a repository folder', 'Read the folder and describe what is there'],
  ['external', 'An external system', 'Only its interfaces: it runs outside the platform'],
] as const;
export type StartDoor = (typeof START_DOORS)[number][0];
// INTENTS: every address parameter a door opens the builder with something to do (add=, gp=, declare=, adopt=, through=)
export const INTENTS = ['add', 'gp', 'declare', 'adopt', 'through'] as const;
// intentStep: what a door's intent does now, from the one permission result (kit/acting mayDraft). Loading waits (the intent
// stays queued in the address and applies once the answer lands); allowed goes; anything else is said with a retry. No
// state drops an intent silently or reads a loading answer as a refusal.
export type IntentStep = { k: 'wait' } | { k: 'go' } | { k: 'refused'; why: string; retry: true };
export function intentStep(m: May, what: string): IntentStep {
  if (m.may === 'loading') return { k: 'wait' };
  if (m.may === 'allowed') return { k: 'go' };
  return { k: 'refused', why: m.why || `Pacto cannot tell who may act on ${what} yet.`, retry: true };
}
