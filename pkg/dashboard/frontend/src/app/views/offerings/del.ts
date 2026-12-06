// What a person can retire or delete on a golden path's pages (the mockup's delItems for golden-paths/<name>), with the
// services created from it as the impact: one behaviour on its page and on Create service.
import { plural } from '../../kit/kit.ts';
import type { DelItem } from './DelActions.svelte';

export const gpDel = (name: string, kids: string[], total = kids.length, version = ''): DelItem[] => [
  { key: 'retire-mgp:' + name, label: 'Retire golden path', verb: 'Retire', kind: 'golden path', name, version, uses: kids.slice(0, 40), usesLabel: 'Services created from it (they keep running)' },
  { key: 'mgp:' + name, label: 'Delete golden path', verb: 'Delete', kind: 'golden path', name, uses: total ? [`${plural(total, 'service')} were created from it`] : [], usesLabel: 'Services created from it' },
];
