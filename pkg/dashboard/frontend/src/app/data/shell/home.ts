// The shell lane's Home facts (unified audit round 6, lane shell): the fleet map, attention, findings and drills Home and the
// palette read, each one selector over the one server read (data/api/home.ts, findings.ts, map.ts), memoized there per
// revision (data/core.ts cached). A shell view reads a Home fact here and never from the raw client (facts.arch.test.ts).
export { SETI, setWords, homeOfKey } from '../api/settings.ts';
export { entPk, drillKey, rangeKey, parseDrill, dimOf, svcOf, keyName, familyOf, CATEGORIES, FAMILY_TITLE, type Family, itemPk, findingName, findingKey, readinessScore } from '../api/findings.ts';
export { drillEntAttention, scopeQuery, homeScope, attFactScope, factScopeOf, EVERY_TEAM, ownFactScope, problemsOf, type DrillFinding, type HomeExtra, homeExtra, readAttention, attentionTally, teamRows, unownedOf, listPage, type ListPage, type ListRow, type TeamRow, drillItems, drillNeighborhood, drillAttention, drillFindings, drillDomains, drillStages, readBlocks, type Blocks } from '../api/home.ts';
export { fleetStore, fleetMapRead, groupByOf, groupOf } from '../api/map.ts';
export { readStats } from '../api/ops.ts';
export { FleetMapStore, type MapScope, type GroupBy } from '../api/map.ts';

// fleetTablePage: one page of the fleet drawing's Table view (fleet-entities, sorted by name), memoized per query
import { api, type ProductEntityList } from '../../../lib/api.ts';
import { cached } from '../core.ts';
export type TableQuery = { text?: string; owner?: string; domain?: string; viewScope?: 'me' | 'teams' | 'fleet'; teams?: string; limit: number; offset: number };
export const fleetTablePage = (q: TableQuery): Promise<ProductEntityList> => {
  const query = { kinds: ['service', 'external'] as ('service' | 'external')[], ...q, sort: 'name' as const };
  return cached(`fleet-table:${JSON.stringify(query)}`, () => api.fleetEntities(query));
};
