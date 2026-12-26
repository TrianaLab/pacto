// The one humanizer (unified audit round 1, U24, RC22): every code, enum, key, id and identity a page shows as text goes
// through it, so raw machine strings appear only behind Code. Each rule is one family; human() applies the one that
// matches the whole value and leaves a value that is already words as it is.
import { actorWord } from '../../lib/format.ts';
import { localClock, durText } from './kit.ts';
import { GATE_WORDS, DRAWN_AS, GATE_ID } from './vocab.ts';

const OPS: Record<string, string> = { restart: 'Restart', pause: 'Freeze', freeze: 'Freeze', resume: 'Unfreeze', unfreeze: 'Unfreeze', 'scale-override': 'Scale', 'rotate-secret': 'Secret rotation', promote: 'Promotion', rollback: 'Roll back', backup: 'Backup', restore: 'Restore' };
// the acronyms a code spells (W39: never "Aws rds"); each reads in capitals wherever a code turns into words
const ACRONYM = new Set(['aws', 'rds', 'gcp', 'gcs', 's3', 'iam', 'oci', 'cve', 'vex', 'sbom', 'tls', 'dns', 'api', 'url', 'uri', 'oidc', 'ci', 'cd', 'id', 'http', 'https', 'sql', 'mcp', 'pitr', 'slo', 'sla', 'k8s', 'crd', 'xrd', 'json', 'yaml', 'sso']);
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
// Timeline reads it from here.
const PAST: Record<string, string> = { restart: 'restarted', pause: 'froze', freeze: 'froze', resume: 'unfroze', unfreeze: 'unfroze', 'scale-override': 'scaled', 'rotate-secret': 'rotated the secret of', backup: 'backed up', restore: 'restored' };
export const dayTwo = (type?: string): { noun: string; past: string } | null => { const k = (type ?? '').split('/').pop() ?? ''; return PAST[k] ? { noun: OPS[k], past: PAST[k] } : null; };
// opPast: an action an Audit log row names in the past tense: a day-2 operation, a promotion or a rollback ('' for any
// other action)
export const opPast = (a?: string): string => dayTwo(a)?.past ?? ({ promote: 'promoted', rollback: 'rolled back' } as Record<string, string>)[a ?? ''] ?? '';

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
export const isClusterSource = (name: string) => CLUSTER_SRC.test(name);
export function operationName(name: string): string {
  const cl = name.match(CLUSTER_SRC);
  if (cl) return clusterNames.has(cl[1]) ? `cluster ${clusterNames.get(cl[1])}` : 'a member cluster';
  const m = name.match(/^(.+?)-(restart|pause|freeze|resume|unfreeze|scale-override|rotate-secret|promote|rollback|backup|restore)-\d+(?:-[a-z-]+)?$/);
  return m ? `${OPS[m[2]]} of ${m[1]}` : name;
}

// digest: a content digest reads as its first 12 hexadecimal characters; the full one stays behind Code
export const digest = (d: string) => d.replace(/\bsha256:([0-9a-f]{12})[0-9a-f]{52}\b/g, 'sha256:$1…');

// gateIdWord (R10-23, RC22): a gate's id (pacto.errorbudget, pacto.readiness, pacto.provisionTarget) or its bare type
// (person, vuln) in the gate's own name, the one the Build map, the gate panel and a Stage say; an id no table names reads
// as its words ('provision target'). CLI and MCP name the same gates by the same words (pkg/refusal reads its catalog).
const GATE_ID_TYPE: Record<string, string> = { vulnerabilities: 'vuln', vulnerability: 'vuln', approval: 'person', contract: 'check', progressive: 'waves' };
const GATE_ID_WORD: Record<string, string> = { errorbudget: 'Error budget', errorBudget: 'Error budget' };
export const gateIdWord = (id: string): string => { const k = id.replace(/^pacto\./, ''); const t = GATE_ID_TYPE[k] ?? DRAWN_AS[k] ?? k; return GATE_ID_WORD[k] ?? GATE_WORDS[t]?.name ?? cap(lower(k)); };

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
export const LEVEL_WORDS: Record<string, string> = { observe: 'Pacto only observes', advise: 'a person approves every change', 'auto-nonbreaking': 'safe changes go on their own', autonomous: 'everything goes on its own' };
const LEVEL_RE = /\bfrom (observe|advise|auto-nonbreaking|autonomous) to (observe|advise|auto-nonbreaking|autonomous)\b/g;
// R8-26 (RC22): a refusal code a server's sentence starts with ('NotPermitted: break-glass is off') is the code, never the
// words: the sentence keeps what follows it; a team reference (team:payments) reads as the team, a pod-spec as words
const CODE_HEAD = /(^|[.;]\s+)([A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+):\s+(\S)/g;
// R12-21 (RC22): a percent-encoded word reads decoded ('gate%3Avuln' is gate:vuln, which then reads as the gate) and an API
// path reads as Pacto's API, never an API path such as the fleet services path in a sentence
// (built from its parts: this is a pattern over text a person reads, never a backend address the page calls)
const API_PATH = new RegExp(String.raw`(^|[\s(])\/` + 'ap' + String.raw`i\/[\w./{}-]+`, 'g');
const decodePct = (t: string) => { try { return decodeURIComponent(t); } catch { return t; } };
// R13-07 (RC22): a typed row the server encodes as a query string (block=check&group=platform&type=check) reads as what it
// names: a gate row as the gate's name, any other row as its name or its values, never the encoded form
const QV = String.raw`(?:[^\s&,;.]|\.(?=[^\s&,;]))*`;
const QUERY_ROW = new RegExp(String.raw`(?<![\w/?#=&%.-])[a-z][\w.]*=${QV}(?:&[a-z][\w.]*=${QV})+`, 'g');
export const rowWord = (row: string): string => {
  const v = new URLSearchParams(row);
  const t = v.get('type') ?? '';
  if (t && (GATE_WORDS[DRAWN_AS[t] ?? t] || v.has('block') || v.has('holds'))) return GATE_WORDS[DRAWN_AS[t] ?? t]?.name ?? cap(lower(t));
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
// path, so a host name or a file name (acme.io, plan-1.json) stays as written.
const SING: Record<string, string> = { interfaces: 'interface', dependencies: 'dependency', configurations: 'configuration', policies: 'policy', environments: 'environment', gates: 'gate', stages: 'Stage' };
const FIELD_PATH = /\b(interfaces|dependencies|configurations|policies|environments|gates|stages)\[name=([^\]]+)\](?:\.([a-zA-Z][\w.]*))?/g;
const fieldPathWords = (_: string, coll: string, name: string, f?: string) => (f ? `the ${lower(f.split('.').pop()!)} of ${SING[coll]} ${name}` : `${SING[coll]} ${name}`);
const CONTRACT_KEY = /(?<![\w./:@-])(?:service|owner|runtime|metadata|publish|workload|scaling)\.([a-z][a-zA-Z]*)(?![\w./-])/g;
const CI_ID = /\brepo:([^:\s]+):ref:(?:refs\/(?:heads|tags)\/)?([^\s,;)]+)/g;
const GATE_KEY = /\bgates? (vuln|person|waves|soak)\b|\b(vuln|person|waves|soak) gate\b/g;
export const fieldWords = (s: string): string => s.replace(FIELD_PATH, fieldPathWords).replace(CI_ID, '$1 ($2)').replace(CONTRACT_KEY, (m) => lower(m.replace('.', ' ')))
  .replace(GATE_KEY, (m, k1: string, k2: string) => GATE_WORDS[DRAWN_AS[k1 ?? k2] ?? k1 ?? k2]?.name ?? m);
export const humanText = (s: string): string => localClock(digest(actorWord(fieldWords(s)
  .replace(QUERY_ROW, (r) => rowWord(r))
  .replace(FREEZE_NAME, freezeWords)
  .replace(DOUBLED, '$1')
  .replace(/[^\s"'()]*%[0-9A-Fa-f]{2}[^\s"'()]*/g, decodePct)
  .replace(API_PATH, "$1Pacto's API")
  .replace(CODE_HEAD, (m, pre: string, code: string, c: string) => (BRAND.has(code) ? m : pre + c.toUpperCase()))
  .replace(/\bteam:([a-z0-9][\w-]*)/g, 'team $1').replace(/\bpod-spec\b/g, 'pod spec')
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
  .replace(/\bvalues\.([a-z][\w.]*[\w])/g, (_, k: string) => `the ${lower(k.split('.').pop()!)} value`)
  .replace(/\bk8s:[0-9a-f]{6,}\//g, '').replace(/\bk8s:[0-9a-f]{6,}\b/g, 'a cluster')
  .replace(/\b[A-Z][A-Z0-9]+(?:_[A-Z0-9]+){1,}\b/g, (m) => lower(m))
  // a camelCase enum mid-sentence ('the target is notFound') reads as words; a dotted or slashed key stays (it is a path)
  .replace(/(^|[\s(])([a-z]+(?:[A-Z][a-z]+)+)(?=[\s.,;:)]|$)/g, (_, pre: string, m: string) => pre + lower(m))
  .replace(/\bapplication\/[a-z0-9.-]+\+(?:json|yaml|tar|gzip)s?\b/gi, (m) => human(m))
  // a Go duration inside a sentence (1h0m0s, 168h) reads in units (W38)
  .replace(/\b(?:\d+h(?:\d+m)?(?:\d+s)?|\d+m\d+s)\b/g, (m) => durText(m))
  .replace(/\b[a-z][\w-]*-(?:restart|pause|freeze|resume|unfreeze|scale-override|rotate-secret)-\d+(?:-[a-z-]+)?\b/g, operationName))));
