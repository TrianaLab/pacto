// The data box area (#452 Lane M item 9): #/services/<service>/data/<configuration>, a data box's own page.
import { page } from '../../router.ts';
import { addDataHref } from '../../kit/kit.ts';
import { readDataBox } from '../../data/shell/entity.ts';
import ViewDataBox from './ViewDataBox.svelte';

export const pages = [page({ match: (r) => r.seg[0] === 'services' && r.seg[2] === 'data' && !!r.seg[3], load: async (r) => ({ box: await readDataBox(r.seg[1], r.seg[3], r.query.get('env') ?? '') }), view: ViewDataBox,
  missing: (p, r) => (p.box ? null : { kind: 'Database', name: r.seg[3], back: [r.seg[1], '#/services/' + encodeURIComponent(r.seg[1])], add: ['Add data', addDataHref(r.seg[1])] }) })];
