/**
 * The words the dashboard uses with a special meaning (UX review, comprehension audit,
 * plus the five status parts), one sentence each with the docs page that explains it.
 * GlossaryView lists them and Term explains one in place.
 */
export interface GlossaryTerm {
  /** The id a Term and a #/glossary anchor use. */
  id: string;
  term: string;
  meaning: string;
  docs: string;
}

const DOCS = 'https://pacto.run/latest/';
const g = (anchor: string) => `${DOCS}glossary/#${anchor}`;

export const GLOSSARY: GlossaryTerm[] = [
  { id: 'attested', term: 'Attested', meaning: 'Signed by the party that ran a check, so you can verify who said it and when.', docs: g('record') },
  { id: 'autonomy-ladder', term: 'Autonomy level', meaning: 'How much a Stage promotes on its own, raised one level at a time after good changes and confirmed by a person.', docs: g('level') },
  { id: 'caller-versions', term: 'Caller versions', meaning: 'The client majors a consumer was seen calling, such as v1 and v2 at once while it migrates.', docs: g('consumer-range') },
  { id: 'completeness', term: 'Completeness', meaning: 'How much of what Pacto can judge a contract declares; a service Pacto cannot judge counts as unknown, never as complete.', docs: `${DOCS}dashboard-service-page/` },
  { id: 'contributed', term: 'Contributed', meaning: 'A fact another source added to a service, such as a cluster or a catalog, shown apart from what its contract declares.', docs: g('service') },
  { id: 'exact', term: 'Exact match', meaning: 'The running version is the very revision the contract names, digest for digest.', docs: g('target') },
  { id: 'explain', term: 'Explain cause and Show impact', meaning: 'Explain cause follows a problem in to where it starts; Show impact follows it out to what it affects.', docs: `${DOCS}investigate-a-problem/` },
  { id: 'external', term: 'External, not checked', meaning: 'A system your services call that has no Pacto contract, so nothing about it is checked.', docs: g('external-dependency') },
  { id: 'filter', term: 'Filter', meaning: 'Narrows every figure on the page to the items that match, such as the services missing a domain.', docs: `${DOCS}fleet-map/` },
  { id: 'gate-only', term: 'Gate only', meaning: 'A check that holds a change until it passes and records nothing else.', docs: g('check') },
  { id: 'hub-member', term: 'Hub and member', meaning: 'The hub cluster approves member clusters and reads what each member sees.', docs: g('hub') },
  { id: 'inferred', term: 'Inferred', meaning: 'Seen running but declared by no contract; inferred facts are muted and never clear a gate.', docs: g('inferred-contract') },
  { id: 'match', term: 'Declared and observed', meaning: 'What a contract says against what Pacto sees running; a mismatch is a finding.', docs: g('finding') },
  { id: 'offering', term: 'Offering', meaning: 'Something the platform provides to services, such as a database, consumed only through the offering, planned and checked.', docs: g('platform-offering') },
  { id: 'placement', term: 'Placement', meaning: 'Which clusters and namespaces a version is applied to in an environment.', docs: g('target') },
  { id: 'refused', term: 'Refused', meaning: 'A request Pacto turned down, with a code, the field it concerns and the closest valid value.', docs: g('plan') },
  { id: 'seen-through', term: 'Seen through', meaning: 'Observed by way of another component, such as a mesh or a gateway, rather than at the service itself.', docs: g('evidence') },
  { id: 'stage', term: 'Stage', meaning: 'One environment of one service in delivery: the version it runs and the checks a new one must pass.', docs: g('stage') },
  { id: 'target', term: 'Target', meaning: 'One place a service runs: a cluster, a namespace and a workload.', docs: g('target') },
  { id: 'unknown', term: 'Unknown', meaning: 'Pacto cannot see enough to decide; unknown never counts as a pass.', docs: g('unknown') },
  { id: 'unverified', term: 'Unverified', meaning: 'Declared but not yet backed by evidence; it reads unknown until evidence arrives.', docs: g('evidence') },
  // The five parts of every status strip (Decision 2).
  { id: 'contract-valid', term: 'Contract valid', meaning: 'The contract passes the schema and its own rules.', docs: g('invalid') },
  { id: 'runtime-conforms', term: 'Runtime conforms', meaning: 'What runs matches what the contract declares.', docs: g('compliant') },
  { id: 'dependencies-fit', term: 'Dependencies fit', meaning: 'Every service it calls runs a version its ranges accept.', docs: g('consumer-range') },
  { id: 'health', term: 'Health', meaning: 'Whether its targets report healthy and fresh.', docs: g('resource-health') },
  { id: 'ready-for-production', term: 'Ready for production', meaning: 'Its readiness score meets the minimum with evidence that has not expired.', docs: g('readiness-assessment') },
];

export const GLOSSARY_BY_ID: Record<string, GlossaryTerm> = Object.fromEntries(GLOSSARY.map((t) => [t.id, t]));
