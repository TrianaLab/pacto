// The shell lane's Home facts (unified audit round 6, lane shell): the fleet map, attention, findings and drills Home and the
// palette read, each one selector over the one server read (data/api/home.ts, findings.ts, map.ts), memoized there per
// revision (data/core.ts cached). A shell view reads a Home fact here and never from the raw client (facts.arch.test.ts).
export { SETI, setWords } from '../api/settings.ts';
export { entPk, drillKey, rangeKey, parseDrill, dimOf, svcOf, keyName, familyOf, CATEGORIES, FAMILY_TITLE, type Family, itemPk, findingName, findingKey, readinessScore } from '../api/findings.ts';
export { drillEntAttention, scopeQuery, homeScope, attFactScope, factScopeOf, EVERY_TEAM, ownFactScope, problemsOf, type DrillFinding, type HomeExtra, homeExtra, readAttention, attentionTally, teamRows, unownedOf, listPage, type ListPage, type ListRow, type TeamRow, drillItems, drillNeighborhood, drillAttention, drillFindings, drillDomains, drillStages } from '../api/home.ts';
export { fleetStore, fleetMapRead, groupByOf, groupOf } from '../api/map.ts';
export { readStats } from '../api/ops.ts';
export { FIRST_RUN, NEXT_STEP, readBudget, readDoors, startLabel, type Budget, type DoorAnswer, type FirstRunStep } from '../api/door.ts';

// Home's watch strip (#706 4.1, D12): the facts a persona watches, one selector. A member of team platform watches the
// catalog's health (offerings teams cannot add), the drafts waiting for review and the data sources that did not answer;
// anyone else their services with an error or a warning, and the data sources too. Each is drawn as the identical FactFig
// where Home is its home, else as a link to its home with no number (one figure, one place).
export type Persona = 'platform' | 'team';
export const WATCH: Readonly<Record<Persona, readonly string[]>> = {
  // #706 C8: a repository with no CI step and a service found running with no contract are no decisions: Home watches them
  platform: ['offerings.notAvailable', 'drafts.review', 'services.inferred', 'sources.down'],
  team: ['services.error', 'services.warning', 'todo.repositories', 'services.inferred', 'sources.down'],
};
export const homeWatch = (p: Persona): readonly string[] => WATCH[p];
// what each watched fact is called: a figure's words after its number, a link's whole label
export const WATCH_SAID: Readonly<Record<string, string>> = {
  'offerings.notAvailable': 'Offerings teams cannot add', 'drafts.review': 'Drafts to review', 'sources.down': 'Some data sources did not answer',
  'services.error': 'with an error', 'services.warning': 'with a warning',
  'todo.repositories': 'repositories with no CI step', 'services.inferred': 'found running with no contract',
};
// firstRun (spec 5.2): an empty or small fleet, at most two services with a contract; unknown while the count is unread
export const firstRun = (declared: { state: string; total?: number }): boolean | null => (declared.state === 'known' ? (declared.total ?? 0) <= 2 : null);
export { FleetMapStore, type MapScope, type GroupBy } from '../api/map.ts';

// fleetTablePage: one page of the fleet drawing's Table view (fleet-entities, sorted by name), memoized per query
import { api, type ProductEntityList } from '../../../lib/api.ts';
import { cached } from '../core.ts';
export type TableQuery = { text?: string; owner?: string; domain?: string; viewScope?: 'me' | 'teams' | 'fleet'; teams?: string; limit: number; offset: number };
export const fleetTablePage = (q: TableQuery): Promise<ProductEntityList> => {
  const query = { kinds: ['service', 'external'] as ('service' | 'external')[], ...q, sort: 'name' as const };
  return cached(`fleet-table:${JSON.stringify(query)}`, () => api.fleetEntities(query));
};
