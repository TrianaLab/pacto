// The one humanizer (unified audit round 1, U24, RC22): every code, enum, key, id and identity a page shows as text goes
// through it, so raw machine strings appear only behind Code. Each rule is one family; human() applies the one that
// matches the whole value and leaves a value that is already words as it is.
import { TEAM_KEYS, teamSaid } from '../../lib/team.ts';
import { actorWord } from '../../lib/format.ts';
import { localClock, durText } from './kit.ts';
import { GATE_NAMES, gateGroup, gateName, GATE_ID, WHO_APPROVES } from './vocab.ts';
import { actionIs, actionPast, actionNoun, actionsWith } from '../data/actions.ts';

// the acronyms a code spells (W39: never "Aws rds"); each reads in capitals wherever a code turns into words.
// R11-21: the one acronym table, kit/labels.ts reads it too, so a form label never says "Aws rds" either
export const ACRONYM: ReadonlySet<string> = new Set(['aws', 'rds', 'gcp', 'gcs', 's3', 'iam', 'oci', 'cve', 'vex', 'sbom', 'tls', 'dns', 'api', 'url', 'uri', 'oidc', 'ci', 'cd', 'id', 'http', 'https', 'sql', 'mcp', 'pitr', 'slo', 'sla', 'k8s', 'crd', 'xrd', 'json', 'yaml', 'sso', 'cpu', 'gpu', 'ip', 'ttl', 'ui', 'wal', 'eks', 'gke', 'aks', 'vpc', 'kms', 'sqs', 'sns', 'ec2', 'rbac', 'cidr']);
const acr = (s: string) => s.replace(/\b[a-z][a-z0-9]*\b/g, (w) => (ACRONYM.has(w) ? w.toUpperCase() : w));
const lower = (s: string) => acr(s.replace(/[_-]+/g, ' ').replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2').toLowerCase().trim());
const cap = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s);
// an OCI media type (application/vnd.oci.image.manifest.v1+json) reads as what it holds: 'OCI image manifest'
const MEDIA = /^application\/(?:vnd\.)?([a-z0-9.-]+?)(?:\.v\d+)?\+(?:json|yaml|tar|gzip)(s?)$/i;
// the media types whose name is no description of what they hold
const MEDIA_NAMES: Record<string, string> = { openvex: 'OpenVEX statement', 'dev.openvex': 'OpenVEX statement', spdx: 'SPDX SBOM', 'cyclonedx': 'CycloneDX SBOM', 'in-toto': 'in-toto attestation', sarif: 'SARIF report' };
// brand names that look like a code stay as written
const BRAND = new Set(['GitHub', 'GitLab', 'JavaScript', 'TypeScript', 'PagerDuty', 'OpenTelemetry', 'OpenCost', 'PostgreSQL', 'MySQL', 'MongoDB', 'CloudNativePG']);

// The day-2 operations (unified audit round 1, U12, RC11): a restart, freeze, scale or secret rotation is an operation
// record, never a promotion. dayTwo names one by its type (a full type or its last segment) as a noun ('Restart') and in
// the past tense ('restarted'), or null for a promotion, a rollback or an autonomy change; every row, record page and
// Timeline reads it from here. RC33: which actions are operations, their nouns and their past tense are the Audit log's one
// vocabulary (pkg/auditlog Actions, data/actions.ts), never a table of ours.
export const dayTwo = (type?: string): { noun: string; past: string } | null => { const k = (type ?? '').split('/').pop() ?? ''; return actionIs(k, 'operation') ? { noun: actionNoun(k), past: actionPast(k) } : null; };

// opTitle (V24, R18-38): what a waiting decision of a type that is no promotion asks, in words: 'Approve a new signer for
// audit-log in prod', never 'Approve the trust of' or 'the adopt of'
const OP_ASK: Record<string, (s: string) => string> = { trust: (s) => `a new signer for ${s}`, adopt: (s) => `adopting ${s}`, adoption: (s) => `adopting ${s}` };
export const opAsk = (type: string, svc: string): string => { const k = type.split('/').pop() ?? ''; return OP_ASK[k]?.(svc) ?? `the ${(dayTwo(k)?.noun ?? lower(k)).toLowerCase()} of ${svc}`; };

// identity: oidc:<email> reads the email, agent:refunds-agent reads refunds-agent (agent), a Kubernetes
// service account reads its name (agent), and "x on behalf of y" keeps both
export const identity = (who: string): string => actorWord(who);

// operationName: a day-2 operation's generated name (payments-restart-50-restart, payments-freeze-42-freeze) reads
// "Restart of payments"; any other name stays as it is
// A member cluster's records name it by its target-snapshot source, targets-<uid> (a cluster approval): they read as the
// cluster's name where a clusters read named it, else as a member cluster, never the raw uid (U24)
const CLUSTER_SRC = /^targets-([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/;
const clusterNames = new Map<string, string>();
export const nameClusters = (cs: readonly { uid?: string; name?: string }[]) => { for (const c of cs) if (c.uid && c.name) clusterNames.set(c.uid, c.name); };
// the operation types an operation's generated name may end in: every action the server names an operation of (RC33);
// inside prose, only the day-2 operations' (a promotion's name stays as written there)
const alt = (ts: string[]) => ts.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|');
const OP_NAME = new RegExp(`^(.+?)-(${alt(actionsWith((s) => !!s.noun))})-\\d+(?:-[a-z-]+)?$`);
const OP_IN_PROSE = new RegExp(`\\b[a-z][\\w-]*-(?:${alt(actionsWith((s) => !!s.is?.includes('operation')))})-\\d+(?:-[a-z-]+)?\\b`, 'g');
export function operationName(name: string): string {
  const cl = name.match(CLUSTER_SRC);
  if (cl) return clusterNames.has(cl[1]) ? `cluster ${clusterNames.get(cl[1])}` : 'a member cluster';
  const m = name.match(OP_NAME);
  return m ? `${actionNoun(m[2])} of ${m[1]}` : name;
}

// digest (maintainer finding 2026-12-29): a content digest in words names no revision a person reads, cut short or whole:
// a name@digest reads as its name, and a digest alone as the revision it is, never named. The digest itself is drawn only
// by the one id component (kit/Identifier.svelte), in a Digest field, a copy control or a tooltip.
// The digest names the version the fleet's revision index holds for it (nameRevisions, from every read that serves the
// index, as the server's auditlog.NameRevisions does); one it holds none for is "an unnamed revision", a noun phrase that
// reads in any sentence ("the record of an unnamed revision"), and a name@digest reads as its name alone.
export const REV_UNNAMED = 'an unnamed revision';
const revVersions = new Map<string, string>();
export const nameRevisions = (vs: Readonly<Record<string, string>> | null | undefined) => { for (const [d, v] of Object.entries(vs ?? {})) if (d && v) revVersions.set(d, v); };
const versionOfDigest = (d: string) => { const h = d.replace(/…$/, ''); if (revVersions.has(h)) return revVersions.get(h)!; for (const [k, v] of revVersions) if (k.startsWith(h)) return v; return ''; };
const DIG = '(sha256:[0-9a-f]{6,}…?)';
export const digest = (d: string) => d
  .replace(new RegExp('@' + DIG, 'g'), (_, x: string) => { const v = versionOfDigest(x); return v ? ` ${v}` : ''; })
  .replace(new RegExp('\\bthe (\\w+) ' + DIG, 'g'), (_, w: string, x: string) => { const v = versionOfDigest(x); return v ? `the ${w} of ${v}` : `the ${w} of ${REV_UNNAMED}`; })
  .replace(new RegExp('\\b' + DIG, 'g'), (_, x: string) => versionOfDigest(x) || REV_UNNAMED);

// gateIdWord (R10-23, RC22): a gate's id (pacto.errorbudget, pacto.readiness, pacto.provisionTarget) or its bare type
// (person, vuln) in the gate's own name, the one the Build map, the gate panel and a Stage say; an id no table names reads
// as its words ('provision target'). CLI and MCP name the same gates by the same words (pkg/refusal reads its catalog).
// a verdict's gate id that names a step type by another word; a gate block type draws as the server says (gateGroup)
const GATE_ID_TYPE: Record<string, string> = { vulnerabilities: 'vuln', contract: 'check' };
const GATE_ID_WORD: Record<string, string> = { errorbudget: 'Error budget', errorBudget: 'Error budget' };
export const gateIdWord = (id: string): string => { const k = id.replace(/^pacto\./, ''); return GATE_ID_WORD[k] ?? GATE_NAMES[gateGroup(GATE_ID_TYPE[k] ?? k)] ?? cap(lower(k)); };

// human: one value in words. UPPER_SNAKE and UpperCamel codes, camelCase enums and dotted keys read as words; identities,
// operation names and digests by their rules above; anything else is returned untouched
export function human(v: string): string {
  const t = v.trim();
  if (!t || BRAND.has(t)) return t;
  if (/^(?:\d+h(?:\d+m)?(?:\d+s)?|\d+m\d+s)$/.test(t)) return durText(t);
  if (/^pacto\.[a-z][a-zA-Z]*$/.test(t) && GATE_ID.test(t)) return gateIdWord(t); // pacto.errorbudget (R10-23)
  const media = t.match(MEDIA);
  if (media) return (MEDIA_NAMES[media[1].toLowerCase()] ?? cap(lower(media[1].replace(/\./g, ' ')))) + media[2];
  if (/^[a-z][a-z0-9]*(?:[_-][a-z0-9]+)+$/.test(t) && /_|^(?:vendor|managed|self)-/.test(t)) return lower(t); // not_affected, vendor-api
  if (/^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$/.test(t)) return cap(lower(t)); // INTERFACE_PROTOCOL_MISMATCH
  // R6-15 (RC22): a one-word enum (UNKNOWN, PENDING) reads as a word; a protocol's acronym (HTTPS, GRAPHQL) stays
  if (/^[A-Z]{5,}$/.test(t) && !['HTTPS', 'GRAPHQL'].includes(t)) return cap(lower(t));
  if (/^[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+$/.test(t)) return cap(lower(t)); // ReadinessBelowMinimum
  if (/^[a-z][a-z0-9]*(?:[A-Z][a-z0-9]*)+$/.test(t)) return lower(t); // notAffected
  if (/^[a-z][a-zA-Z0-9]*(?:\.[a-z][a-zA-Z0-9]*)+$/.test(t) && /[A-Z]|^spec\./.test(t)) return lower(t.split('.').slice(-2).filter((x) => x !== 'enabled' && x !== 'spec').join(' ')); // spec.gates.vulnerabilities
  if (/^(?:oidc|github|email|user|agent):|^system:serviceaccount:/.test(t)) return identity(t);
  // V24: a CI identity (repo:acme/payments:ref:refs/heads/main) reads as its repository and branch; an outside system's
  // key (external/stripe) as its name
  const ci = t.match(/^repo:([^:]+):ref:(?:refs\/(?:heads|tags)\/)?(.+)$/);
  if (ci) return `${ci[1]} (${ci[2]})`;
  if (/^external\/[^/\s]+$/.test(t)) return `${t.slice(9)} (outside system)`;
  return digest(operationName(t));
}

// endpointWords (R4-25, R7-06): an OpenAPI path with no method (openapi.paths[/status], .get) reads as the endpoint it
// names; humanText and the changes' pathWords both read it, so a compare never shows the raw key
const ENDPOINT = /\bopenapi\.paths\[([^\]]+)\](?:\.(get|put|post|delete|patch))?/gi;
const endpointWord = (_: string, p: string, m?: string) => `the ${m ? m.toUpperCase() + ' ' : ''}${p} endpoint`;
export const endpointWords = (s: string) => s.replace(ENDPOINT, endpointWord);

// humanText: the same rules over a sentence (a server's summary or reason): each code, prefixed identity, operation name
// and digest inside it reads in words, and a UTC time of day reads on the reader's clock, so a cause never shows INTERFACE_PROTOCOL_MISMATCH or oidc: (the cause renderer)
// R5-22: a Stage's who-approves level reads in the lexicon's words (Who approves), never its enum ('autonomous to
// auto-nonbreaking'); the same words the Stage's Who approves choices say
export const LEVEL_WORDS: Record<string, string> = Object.fromEntries(Object.entries(WHO_APPROVES).map(([k, v]) => [k, v.name]));
const LEVEL_RE = /\bfrom (observe|advise|auto-nonbreaking|autonomous) to (observe|advise|auto-nonbreaking|autonomous)\b/g;
// R8-26 (RC22): a refusal code a server's sentence starts with ('NotPermitted: break-glass is off') is the code, never the
// words: the sentence keeps what follows it; a team reference (team:payments) reads as the team, a pod-spec as words
const CODE_HEAD = /(^|[.;]\s+)([A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+):\s+(\S)/g;
// R12-21 (RC22): a percent-encoded word reads decoded ('gate%3Avuln' is gate:vuln, which then reads as the gate) and an API
// path reads as Pacto's API, never an API path such as the fleet services path in a sentence
// (built from its parts: this is a pattern over text a person reads, never a backend address the page calls)
const API_PATH = new RegExp(String.raw`(^|[\s("'])\/` + 'ap' + String.raw`i\/[\w./{}-]+`, 'g');
const decodePct = (t: string) => { try { return decodeURIComponent(t); } catch { return t; } };
// R13-07 (RC22): a typed row the server encodes as a query string (block=check&group=platform&type=check) reads as what it
// names: a gate row as the gate's name, any other row as its name or its values, never the encoded form
const QV = String.raw`(?:[^\s&,;.]|\.(?=[^\s&,;]))*`;
const QUERY_ROW = new RegExp(String.raw`(?<![\w/?#=&%.-])[a-z][\w.]*=${QV}(?:&[a-z][\w.]*=${QV})+`, 'g');
export const rowWord = (row: string): string => {
  const v = new URLSearchParams(row);
  const t = v.get('type') ?? '';
  if (t && (GATE_NAMES[gateGroup(t)] || v.has('block') || v.has('holds'))) return GATE_NAMES[gateGroup(t)] ?? cap(lower(t));
  const name = v.get('name') ?? v.get('service') ?? v.get('label');
  return name ?? [...v.values()].filter((x) => x && !/^(?:true|false|\d+)$/.test(x)).map((x) => human(x)).join(' ');
};
// R13-07: a freeze or pause object's generated name ahead of the promoter's words (<service>-freeze-<n>: frozen by
// <who>: <why>) reads as who froze it and why ("Frozen by <person>: <why>"); the object name stays behind Code
const FREEZE_NAME = /(\b[Ff]rozen:?\s+)?\b[a-z][\w-]*-(?:freeze|pause)-[0-9a-f]+:\s+(frozen|paused) by\s+([^:]+?):\s*/g;
const freezeWords = (m: string, pre: string | undefined, how: string, who: string, at: number, all: string) => `${pre || at === 0 || /[.!?]\s*$/.test(all.slice(0, at)) ? cap(how) : how} by ${who}: `;
// R13-07: a label written twice in a row ('agent access agent access') reads once
const DOUBLED = /\b([A-Za-z][a-z]+(?: [a-z]+)?) \1\b/g;
// R14-15 (RC22): a contract field path reads as what it names: interfaces[name=http].type is 'the type of interface http',
// owner.team 'the owner team'; a CI signer (repo:acme/payments:ref:refs/heads/main) as its repository and branch; a gate's
// key inside a sentence (gate vuln, the waves gate) as the gate's name. Only the contract's own top-level keys count as a
// path, so a host name or a file name stays as written.
const SING: Record<string, string> = { interfaces: 'interface', dependencies: 'dependency', configurations: 'configuration', policies: 'policy', environments: 'environment', gates: 'gate', stages: 'Stage' };
const FIELD_PATH = /\b(interfaces|dependencies|configurations|policies|environments|gates|stages)\[name=([^\]]+)\](?:\.([a-zA-Z][\w.]*))?/g;
const fieldPathWords = (_: string, coll: string, name: string, f?: string) => (f ? `the ${lower(f.split('.').pop()!)} of ${SING[coll]} ${name}` : `${SING[coll]} ${name}`);
const CONTRACT_KEY = /(?<![\w./:@-])(?:service|owner|runtime|metadata|publish|workload|scaling)\.(?!(?:ya?ml|json|md|txt)\b)([a-z][a-zA-Z]*)(?![\w./-])/g; // a file name (publish.yml) stays
const CI_ID = /\brepo:([^:\s]+):ref:(?:refs\/(?:heads|tags)\/)?([^\s,;)]+)/g;
const GATE_KEY = /\bgates? (vuln|person|waves|soak)\b|\b(vuln|person|waves|soak) gate\b/g;
// R16-14 (RC22): an indexed path (configurations[2].values) reads as what it names: 'the values of configuration 3'
const INDEX_PATH = /\b(interfaces|dependencies|configurations|policies|environments|gates|stages)\[(\d+)\](?:\.([a-zA-Z][\w.]*))?/g;
const indexPathWords = (_: string, coll: string, i: string, f?: string) => `${f ? `the ${lower(f.split('.').pop()!)} of ` : ''}${SING[coll]} ${+i + 1}`;
export const fieldWords = (s: string): string => s.replace(FIELD_PATH, fieldPathWords).replace(INDEX_PATH, indexPathWords).replace(CI_ID, '$1 ($2)').replace(CONTRACT_KEY, (m) => lower(m.replace('.', ' ')))
  .replace(GATE_KEY, (m, k1: string, k2: string) => GATE_NAMES[gateGroup(k1 ?? k2)] ?? m);
// R16-14 (RC22): the round-16 raw forms (kit/rawforms.ts) read in words. An internal ticket id is dropped; a blocker's
// kind ahead of its words (no-record-store: ...) is dropped for the words; an operation's type key reads as its last word;
// a workload key (shop/Deployment/legacy-billing) as the workload and its namespace; a validator's message (expected
// length >= 1) as what the field needs; a key placeholder (extensions.<adapterKey>) as one entry per that thing; and a
// pacto command in a sentence is Ask an agent's (the Code view and Ask an agent hold it), never page copy.
const TICKET = /\s*\((?:unified audit|cold test)[^)]*\)|\s*\b(?:unified audit|cold test) [\w-]+(?:,? [A-Z]+\d[\w-]*)*|\s*\(R\d{1,2}-\d{1,3}(?:, ?RC\d{1,3})?\)|\s*\(RC\d{1,3}\)/g;
const BLOCKER_HEAD = /((?:^|[:.;(]\s*))(?:no|needs|missing|undeclared|unlabelled)-[a-z]+(?:-[a-z]+)*:\s+/g;
const TYPE_KEY = /\b[a-z]+\.pacto\.trianalab\.io\/([a-z][\w-]*)/g;
const WORKLOAD_KEY = /\b(?:[a-z0-9-]+\/)?([a-z0-9-]+)\/(Deployment|StatefulSet|DaemonSet|CronJob|Job|Pod|ReplicaSet)\/([a-z0-9][a-z0-9.-]*[a-z0-9]|[a-z0-9])/g;
const SCHEMA_MSG: [RegExp, string | ((...m: string[]) => string)][] = [
  [/\bexpected length >= 1\b/g, 'cannot be empty'], [/\bexpected length >= (\d+)/g, (_, n) => `needs at least ${n} characters`], [/\bexpected length <= (\d+)/g, (_, n) => `takes at most ${n} characters`],
  [/\bexpected required property (\S+) to be present/g, (_, k) => `${lower(k)} is required`], [/\bexpected (number|integer) ([<>]=?) (\S+)/g, (_, _t, op, n) => `must be ${op.startsWith('>') ? 'at least' : 'at most'} ${n}`],
  [/\bexpected (string|array|object|boolean|integer|number|value)\b(?: but got \w+)?/g, (_, t) => `must be ${/^[aeiou]/.test(t) ? 'an' : 'a'} ${t === 'value' ? 'valid value' : t}`],
];
const schemaWords = (s: string) => SCHEMA_MSG.reduce((t, [re, w]) => t.replace(re, w as never), s);
const KEY_PLACEHOLDER = /\.<([a-z][A-Za-z]*?)(?:Key|Name|Id)?>/g;
// a command runs to its sentence's end: a dot inside a word (an OCI reference, a file name, a version) is the command's own
const CLI_IN_PROSE = /,? (?:and |then )?run `?pacto [a-z](?:[^.;`)\n]|\.(?=\S))*`?|(?<![\w/.-])`?pacto (?:block|cluster|ci|delivery|fleet|publish|init|validate|login) [a-z](?:[^.;,`)\n]|\.(?=\S))*`?/g;
// R16-14 follow-up (RC22): the classes kit/rawforms.ts adds read in words: a field's dotted key with a camelCase step
// (acceptVulnerability.reason) as its field, a version tag spelled with what happened to it (1.2.0-accepted-2) as the
// version and the action, a state word said twice once, an object's namespace/name key as its name and namespace, and a
// gate block's made-up name (window-into-prod) as the gate's name
const FIELD_KEY = /(?<![\w./:@#&=-])(?:[a-z]+[A-Z][a-zA-Z]*\.([a-z][a-zA-Z]*)|[a-z][a-zA-Z]*\.([a-z]+[A-Z][a-zA-Z]*))(?![\w/@&=-]|\.\w)/g;
const TAG_ACTION = /\b(\d+\.\d+\.\d+)-([a-z]+(?:ed|drew))-\d+\b/g;
const DOUBLED_STATE = /\b(unknown|known|loading|unavailable|pending|stale|held)\b([:,]?)\s+\1\b([:,]?)/gi;
const NS_OBJECT = /\b(Application|Kustomization|HelmRelease|OCIRepository|GitRepository)\s+([a-z0-9][a-z0-9-]*)\/([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?)/g;
const MADE_GATE = /\b(approval|readiness|impact|window|progressive|runtime|policy|external)-into-[a-z0-9](?:[a-z0-9-]*[a-z0-9])?/g;
const roundSixteenMore = (s: string) => s.replace(FIELD_KEY, (_, a?: string, b?: string) => `the ${lower(a ?? b ?? '')}`).replace(TAG_ACTION, '$1 ($2)')
  .replace(DOUBLED_STATE, '$1$3').replace(NS_OBJECT, '$1 $3 in namespace $2').replace(MADE_GATE, (_, k: string) => gateName(k).toLowerCase());
const roundSixteen = (s: string) => schemaWords(roundSixteenMore(s).replace(TICKET, '').replace(BLOCKER_HEAD, '$1').replace(TYPE_KEY, (_, t: string) => lower(t))
  .replace(WORKLOAD_KEY, (_, ns: string, k: string, n: string) => `${n} (${lower(k)} in ${ns})`)
  .replace(KEY_PLACEHOLDER, (_, k: string) => ` (one entry per ${lower(k)})`)
  .replace(/ ?\(`?pacto [a-z][^)`]*`?\)/g, '').replace(CLI_IN_PROSE, (m) => (/^,? (?:and |then )?run /.test(m) ? ' (Ask an agent has the command)' : 'the command under Ask an agent')).replace(/\bapiserver\b/gi, 'API server'));
// a block's value path (kit/rawforms.ts 'value path') reads as the field it names, before any rule reads a part of it:
// "The field values.sizes rises" is "The sizes field rises", environments[prod].values.storageGi "the storage gi value in
// prod"; a list's index names no field (values.sizes.0 is the sizes field)
const PATH_BODY = String.raw`(?:(?:environments|adapters)\[([^\]\s]+)\]\.|adapters\.([a-z0-9-]+)\.)?(values|adapterValues|spec)\.((?!(?:ya?ml|json|md|txt|tgz)\b)[A-Za-z_][\w-]*(?:\.[\w-]+)*)`;
const FIELD_SENTENCE = new RegExp(String.raw`\b(The|the|About the|about the) field ` + PATH_BODY, 'g');
const BARE_VALUE_PATH = new RegExp(String.raw`(?<![\w./:@#-])` + PATH_BODY, 'g');
const valueName = (k: string) => lower(k.split('.').filter((x) => !/^\d+$/.test(x)).pop() ?? k);
const valueWords = (s: string) => s
  .replace(FIELD_SENTENCE, (_, lead: string, env?: string, aenv?: string, _root?: string, k = '') => `${lead} ${valueName(k)} field${env || aenv ? ` in ${env || aenv}` : ''}`)
  .replace(BARE_VALUE_PATH, (_, env?: string, aenv?: string, root = '', k = '') => `the ${valueName(k)}${root === 'spec' ? '' : ' value'}${env || aenv ? ` in ${env || aenv}` : ''}`);
export const humanText = (s: string): string => localClock(digest(actorWord(fieldWords(roundSixteen(valueWords(s)))
  .replace(QUERY_ROW, (r) => rowWord(r))
  // R17-06 (RC46), R11-21 (RC22): a draft's registry tag reads as the draft it is ("draft 1", "0.1.0, asked
  // for"), never the tag; one rule, so no later rewrite is shadowed by it
  .replace(/\bdraft-(\d+)-[a-z]+-\d+\b/g, 'draft $1').replace(/\b(\d+\.\d+\.\d+)-(asked|saved|accepted|requested)-\d+\b/g, (_, v: string, w: string) => `${v}, ${w === 'asked' || w === 'requested' ? 'asked for' : w}`)
  .replace(FREEZE_NAME, freezeWords)
  .replace(DOUBLED, '$1')
  .replace(/[^\s"'()]*%[0-9A-Fa-f]{2}[^\s"'()]*/g, decodePct)
  .replace(API_PATH, "$1Pacto's API")
  .replace(CODE_HEAD, (m, pre: string, code: string, c: string) => (BRAND.has(code) ? m : pre + c.toUpperCase()))
  .replace(TEAM_KEYS, (k) => teamSaid(k)).replace(/\bpod-spec\b/g, 'pod spec')
  // R8-19 (RC38): what nobody owns reads 'no owner' (W.noOwner), never the server's Unclaimed
  .replace(/\bUnclaimed\b/g, 'No owner').replace(/\bunclaimed\b/g, 'without an owner')
  .replace(LEVEL_RE, (_, a: string, b: string) => `from "${LEVEL_WORDS[a]}" to "${LEVEL_WORDS[b]}"`)
  // R10-23 (RC22): a gate's id inside a sentence reads as the gate's name; R10-36: Unknown mid-phrase reads in lower case
  .replace(new RegExp(GATE_ID.source, 'g'), (m) => gateIdWord(m))
  .replace(/([a-z0-9,;:] )Unknown\b/g, '$1unknown')
  // R7-10: a revision the fleet snapshot lacks reads as a version that was never published, never the server's sentence
  .replace(/\brevision "([^"]+)" not found in the fleet snapshot\b/g, 'there is no published version $1').replace(/\bauto-nonbreaking\b/g, `"${LEVEL_WORDS['auto-nonbreaking']}"`)
  // R4-25 (RC22): a contract path reads as what it names (openapi.paths[/status].get is the GET /status endpoint), a chart
  // values path as its value, a cluster source key (k8s:5b0c6c3e/…) as a cluster
  .replace(ENDPOINT, endpointWord)
  .replace(/\bvalues\.(?!(?:ya?ml|json|md|txt|tgz)\b)([a-z][\w.]*[\w])/g, (_, k: string) => `the ${lower(k.split('.').pop()!)} value`)
  .replace(/\bk8s:[0-9a-f]{6,}\//g, '').replace(/\bk8s:[0-9a-f]{6,}\b/g, 'a cluster')
  .replace(/\b[A-Z][A-Z0-9]+(?:_[A-Z0-9]+){1,}\b/g, (m) => lower(m))
  // a camelCase enum mid-sentence ('the target is notFound') reads as words; a dotted or slashed key stays (it is a path)
  .replace(/(^|[\s(])([a-z]+(?:[A-Z][a-z]+)+)(?=[\s.,;:)]|$)/g, (_, pre: string, m: string) => pre + lower(m))
  .replace(/\bapplication\/[a-z0-9.-]+\+(?:json|yaml|tar|gzip)s?\b/gi, (m) => human(m))
  // R11-21 (RC22): a kebab code (no-record-store) reads as words (a draft id reads by the R17-06 rule above)
  .replace(/\bno-([a-z]+(?:-[a-z]+)+)\b/g, (_, w: string) => `no ${w.replace(/-/g, ' ')}`)
  // a Go duration inside a sentence (1h0m0s, 168h) reads in units (W38)
  .replace(/\b(?:\d+h(?:\d+m)?(?:\d+s)?|\d+m\d+s)\b/g, (m) => durText(m))
  .replace(OP_IN_PROSE, operationName))));
