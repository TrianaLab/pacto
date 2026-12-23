// The shell lane's Home facts (unified audit round 6, lane shell): the fleet map, attention, findings and drills Home and the
// palette read, each one selector over the one server read (data/api/home.ts, findings.ts, map.ts), memoized there per
// revision (data/core.ts cached). A shell view reads a Home fact here and never from the raw client (facts.arch.test.ts).
export { SETI, setWords } from '../api/settings.ts';
export { entPk, svcOf, keyName, FAMILY, FAMILY_TITLE, type Family, itemPk, findingName, findingKey, readinessScore } from '../api/findings.ts';
export { drillEntAttention, scopeQuery, problemsOf, type DrillFinding, type HomeExtra, homeExtra, readAttention, attentionTally, teamRows, unownedOf, listPage, type ListPage, type ListRow, type TeamRow, drillItems, drillNeighborhood, drillAttention, drillFindings, drillDomains, drillStages, readBlocks, type Blocks } from '../api/home.ts';
export { fleetStore, fleetMapRead, groupByOf, groupOf } from '../api/map.ts';
export { readStats } from '../api/ops.ts';
