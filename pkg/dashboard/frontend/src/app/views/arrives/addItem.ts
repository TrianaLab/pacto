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
  return k && k !== 'other' ? `a ${k}` : '';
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
