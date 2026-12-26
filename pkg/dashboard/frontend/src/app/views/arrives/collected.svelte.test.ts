// R5-03 (RC64), the property: every wizard builds one planned change holding every field it collected. For every start a
// create wizard offers (each tab of each goal), every value the draft holds is said in the review's sentences, and every
// sentence that says it is in the published document is a value the planned change (cfChange) carries; a value kept
// elsewhere (the platform map draft, a portal) names where. A new start, or a new field, that the review drops fails here.
import { it, expect } from 'vitest';
import { cfChange, cfNew, cfTabs, cfStarters, cfChartPick, cfOwnPick, cfRunPick, type CfDraft, type CfPick } from '../../data/api/arrives.ts';
import { cfCollected, collectedSaid, dropped, MAP_DRAFT } from './arrives.ts';
import { planFiles } from '../../data/changeFlow.ts';

const found: Record<string, CfPick> = {
  offer: { ...cfRunPick({ cluster: 'hub', ns: 'data', name: 'xbucket', kind: 'helm', found: true }), src: 'found' },
  'golden-path': { src: 'found', key: 'template:default/springboot', id: 'springboot', title: 'springboot', says: '', tag: 'Backstage', start: { inferred: 'default/springboot' }, params: [] },
};
const iface: CfPick = { src: 'iface', id: 'postgresql', title: 'postgresql 1.0.0', says: '', tag: 'data', start: {}, params: [] };
const picks = (g: string): CfPick[] => cfTabs(g).flatMap((t): CfPick[] => t === 'found' ? [found[g], cfRunPick({ cluster: 'hub', ns: 'data', name: 'xbucket', kind: 'helm', found: true })]
  : t === 'starter' ? cfStarters(g).slice(0, 2) : t === 'iface' ? [iface] : [g === 'offer' ? cfChartPick('bitnami/redis:19.0.1') as CfPick : cfOwnPick('default/springboot-service')]);

for (const g of ['offer', 'golden-path']) for (const pick of picks(g)) {
  it(`${g} from ${pick.src} ${pick.id}: the review says every collected value, and the planned change carries each one it says it does`, () => {
    const d: CfDraft = { ...cfNew(g), name: 'pg-small', version: '0.2.0', owner: 'team-data', pick, ...(pick.src === 'iface' ? { ifaceRef: 'oci://reg/interfaces/postgresql:1.0.0@sha256:aa', adapterValues: { region: '"eu-west-1"', securityGroups: '["sg-1234abcd","sg-5678abcd"]' }, adapters: { '': 'oci://reg/adapters/cloudnativepg:1.1.1@sha256:bb', prod: 'oci://reg/adapters/rds:2.0.0@sha256:cc' } } : {}), avail: ['test', 'prod'] };
    const rows = cfCollected(d);
    const said = rows.map(collectedSaid).join('\n');
    const change = JSON.stringify(cfChange(d));
    // every value the steps collected is said
    for (const v of [d.name, d.version, d.owner, ...Object.values(d.adapters ?? {}), ...(g === 'offer' ? d.avail! : [])]) expect(said, v).toContain(v);
    // R6-14 (RC67): every value the adapter needs that the wizard asked for is said and carried at adapterValues.<field>
    for (const [f, v] of Object.entries(d.adapterValues ?? {})) { expect(change, f).toContain(`"adapterValues.${f}":${v}`); for (const x of [JSON.parse(v)].flat()) expect(said, f).toContain(String(x)); }
    // every value said to be in the document is in the change the plan publishes
    expect(dropped(rows, change).map((r) => r.what)).toEqual([]);
    // a value kept elsewhere names where
    for (const r of rows.filter((x) => x.where)) expect(collectedSaid(r)).toContain(`Kept in ${r.where}`);
    if (g === 'offer') expect(rows.find((r) => r.what === 'Available in')!.where).toBe(MAP_DRAFT);
    if (pick.start && 'inferred' in pick.start) expect(rows.find((r) => r.what === 'Template')?.where ?? '', 'a portal template says the portal keeps it').toMatch(/portal/);
  });
}

it('a plan that publishes the adapter in producers.yaml carries it in the text the review shows (planFiles)', () => {
  const plan = { declarations: 'service:\n  name: pg-small\n', files: { 'producers.yaml': 'adapter: oci://reg/adapters/cloudnativepg:1.1.1@sha256:bb\n' } };
  const d: CfDraft = { ...cfNew('offer'), name: 'pg-small', version: '0.1.0', pick: iface, ifaceRef: 'oci://reg/interfaces/postgresql:1.0.0@sha256:aa', adapters: { '': 'oci://reg/adapters/cloudnativepg:1.1.1@sha256:bb' } };
  const rows = cfCollected(d).filter((r) => r.what.startsWith('Adapter'));
  expect(dropped(rows, plan.declarations).length, 'the declarations alone drop the adapter').toBe(1);
  expect(dropped(rows, planFiles(plan))).toEqual([]);
});

// R7-21 (RC64), the property over every create wizard start: the review's sentences describe the one change the flow
// plans ([cfChange(d)]), so Review counts 1 whatever number of fields it says (data/draftStore.ts draftChanges)
import { draftChanges as changeCount } from '../../data/draftStore.ts';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
for (const g of ['offer', 'golden-path']) for (const pick of picks(g)) {
  it(`R7-21: ${g} from ${pick.src} ${pick.id}: Review counts the one planned change`, () => {
    const d: CfDraft = { ...cfNew(g), name: 'pg-small', version: '0.2.0', owner: 'team-data', pick, avail: ['test'] };
    const rows = cfCollected(d);
    expect(rows.length).toBeGreaterThan(1);
    expect(changeCount(rows.map(() => ({ of: `${g}/pg-small` })))).toBe([cfChange(d)].length);
  });
}
it('R7-21: every wizard names the change each of its sentences describes', () => {
  for (const f of ['CfView.svelte', 'CfOther.svelte']) expect(readFileSync(join(__dirname, f), 'utf8'), f).toMatch(/of: `/);
  expect(changeCount([{ text: 'a' }, { text: 'b' }] as never), 'sentences that name no change count one each').toBe(2);
});
