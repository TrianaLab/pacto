// One signature vocabulary for every page (code-quality D5): only a verified signature is fine. Unsigned is unknown, a
// signer nobody trusts is a warning, and a dangling referrer or a signature that does not match is an error.
import GATES from '../../lib/generated/gates.json' with { type: 'json' };
import NAMES from '../../lib/generated/names.json' with { type: 'json' };
import { builderHref, DOOR_TITLE } from './doors.ts';
import { markOf } from '../data/states.ts';
export type Sig = [tone: string, word: string];
// sigOf reads a verdict, or an event whose dangling flag outranks its verdict, as the server words it (pkg/facts States
// signature.verdict, RC06); a verdict it does not know reads unknown.
export const sigOf = (e?: string | { verdict?: string; dangling?: boolean } | null): Sig => markOf('signature.verdict', typeof e === 'string' ? e : e?.dangling ? 'dangling' : e?.verdict);

// The one name of the temporary environment action (unified audit U19): the builder's button, its hints and the search
// palette say it the same, so a person who reads one finds the other.
export const TRY_WORD = 'Try in a temporary environment';

// One word per security concept on every page (#600 M15l): an exception is the noun, its date is when it expires and a
// revision it covers is covered by an exception; a VEX statement is a document you download and commit; the software
// inventory is the SBOM; a fresh scan is pacto ci scan. vocab.test.ts fails a security page that uses another word.
export const SECW = { covered: 'covered by an exception', expires: 'expires', vexDl: 'Download a VEX document', rescan: 'pacto ci scan' } as const;
// The advisory ids (CVE, GHSA) a server message names, in order and once each: a gate refusal lists the ones it blocks on.
export const advIds = (s: string): string[] => [...new Set(s.match(/\b(CVE-\d{4}-\d{4,}|GHSA(?:-[0-9a-z]{4}){3})\b/gi) ?? [])];
// Platform words (#600 M15l): one term per concept on every surface.
// Agent access is the document that says what agent identities may call; its two levels are the tools it grants.
export const AGENT_LEVELS = { read: ['Read only', 'look up services, impact and status'], propose: ['Propose changes', 'draft and propose; people approve every change'] } as const;
export type AgentLevel = keyof typeof AGENT_LEVELS;
export const AGENT_TOOLS: Record<AgentLevel, string[]> = { read: ['pacto_block_list', 'pacto_block_get', 'pacto_fleet_search'], propose: ['pacto_block_list', 'pacto_block_get', 'pacto_block_plan', 'pacto_fleet_search'] };
export const agentLevelOf = (tools: unknown): AgentLevel => (Array.isArray(tools) && tools.includes('pacto_block_plan') ? 'propose' : 'read');
// The Agents screen's sentence row (#600 M16 phase 11): what an agent access lets its agents do, derived from its tools
// and environments ('can draft changes in test and prod; a person approves each one'), never its tool names.
export const agentSaid = (tools: unknown, envs: string[] = []): string => {
  const and = envs.length > 1 ? `${envs.slice(0, -1).join(', ')} and ${envs.at(-1)}` : envs[0] ?? '';
  return agentLevelOf(tools) === 'propose' ? `can draft changes${and ? ` in ${and}` : ''}; a person approves each one` : 'can read everything';
};
// A draft is an unsigned proposal a person accepts with their own signature; what a form holds before it is planned is
// unsaved changes. Every "saved as a draft" names where it is recorded.
export const draftSaid = (ref: string) => `Saved ${ref} as a draft: a person accepts it with their own signature. The Audit log records it.`;
// A publish reads as a plain sentence: the block and the version just published, never the registry reference (cold test 3 M7).
export const publishedSaid = (ref: string) => `${ref.replace(/^oci:\/\//, '').replace(/@sha256:.*$/, '').split('/').pop()!.replace(':', ' ')} is published.`;
export const DRAFT_HREF = '#/audit';
// what a view says when Pacto could not read what it lists: the list is unknown, never empty
export const unread = (what: string) => `Pacto could not read ${what}: unknown, not none.`;
// the agent tools that connect a data source
export const SOURCE_MCP = 'pacto_block_plan (kind source), then pacto_block_publish';
export const UNSAVED = 'Unsaved changes';
// R13-37 (RC96): the builder's add search says one thing as its name and its placeholder, never two alternating lines
// the hint fits the Add list's 210 px column (the builder's no-overflow journey measures it): the name says what it searches
export const ADD_SEARCH = { name: 'Search what you can add', hint: 'Such as a database' } as const;
// The CI step a repository needs: one instruction for the repository page, Home and every agent prompt.
export const CI_STEP = 'run pacto ci init in the repository to write the CI step';
// the same step as page copy (W28, RC22): the command itself stays behind Ask an agent
export const CI_STEP_SAID = "add Pacto's CI step to the repository (Ask an agent has the command)";
// The gate vocabulary is the server's one record (pkg/facts GateKinds, mirrored as lib/generated/gates.json by
// TestGateKindsMirror): the step type a gate block type draws as, the group a gate type is part of (waves and an error
// budget are one Progressive rollout) and each group's one name, on every surface. No table here restates it (RC10).
const GK = GATES as { drawnAs: Record<string, string>; dimensions: Record<string, string>; groups: Record<string, string>; names: Record<string, string>; labels: Record<string, string> };
export const GATE_NAMES: Readonly<Record<string, string>> = GK.names;
export const drawnAs = (t: string): string => GK.drawnAs[t] ?? t;
export const gateGroup = (t: string): string => GK.groups[drawnAs(t)] ?? drawnAs(t);
export const gateName = (t: string): string => GK.names[gateGroup(t)] ?? t;
// gateLabel: a gate of type t as a sentence names it, the server's one wording (GateKinds labels, facts.GateLabel of a
// name a form made): what a gate a draft adds reads before a published block serves its own label
export const gateLabel = (t: string): string => GK.labels[gateGroup(t)] ?? `the ${t} gate`;
// gateDimension: the check dimension a failing gate of type t reads (a Fix's checks:<service>:<dimension>), '' for none
export const gateDimension = (t: string): string => GK.dimensions[t] ?? '';
// New ladder, the one action every page offers (#600 M15l): Path to production adds a ladder to the shared draft and
// opens its panel there, so the Create menu and the palette link here
export const NEW_LADDER = '#/build/path?new=ladder';
// Build has three doors into one builder (maintainer, 2026-12-17): a service, the platform and the catalog. Building is
// choosing how deep to go (BUILD_LEVELS): a service is level 1, the catalog opens at level 2 and drills down to 5, and the
// platform is where and under which rules every level runs, apart from the levels.
export type Door = 'service' | 'platform' | 'catalog';
// lv: the levels a door opens, as [first, last] of BUILD_LEVELS (numbered from 1); none for the platform, apart from them.
// Each card names every level it opens with that level's one line (cold test 13 C22), never a bare range.
// Each door's title is the task registry's (pkg/tasks Doors, mirrored in doors.json by TestTasksMirror, #706 B4); its
// line is DOOR_LINE, which only Build and its Create menu load; its address and levels stay here.
export const BUILD_DOORS: { id: Door; t: string; h: string; lv?: [number, number] }[] = [
  { id: 'service', t: DOOR_TITLE.service, h: builderHref({}, 'build'), lv: [1, 1] },
  { id: 'platform', t: DOOR_TITLE.platform, h: '#/build/path' },
  { id: 'catalog', t: DOOR_TITLE.catalog, h: '#/build/catalog', lv: [2, 5] },
];
// Where each create goal starts, and the door it belongs to: one start per goal, so no goal is reached two ways (the
// goal-divergence test in arrives.test.ts holds every Build word, menu item and palette command to this table)
// Combining blocks into one offering (maintainer, 2026-12-17): one flow, Offer to teams at From blocks you combined; every
// place a person looks for it (Build, the catalog door, the palette) says it in these words and lands there
export const COMBINE = { t: 'Combine blocks into one offering', ex: 'a monitoring stack: database, bucket, routes and login in one', h: '#/build/new?goal=offer&step=1&tab=combined' } as const;
// The two sides of a step's gates (W5 P1, #706 C2): the gates the path to production sets on a step (◆) and the gates a
// service adds on its own Stage there (◇). Both are glossary labels (pkg/glossary gate row; names.test.ts holds them).
export const GATE_SIDES = { platform: 'Platform gate', stage: 'Stage gate' } as const;
// The parts of the platform plane (W5 P2, #706 D13), each its own panel at #/build/path/<part> over the scene, and the
// Settings tabs, which keep the installation's own facts. Every label is a glossary label (names.test.ts holds them).
export const PLATFORM_PARTS = { sources: 'Data sources', clusters: 'Clusters', agents: 'Agent access', safety: 'Safety rules' } as const;
export type PlatformPart = keyof typeof PLATFORM_PARTS;
export const SETTINGS_TAB_NAMES = { people: 'People', registry: 'Registry and signing', emergency: 'Emergency access', chart: 'Chart values' } as const;
export const BUILD_GOALS: Record<string, [door: Door, href: string]> = {
  service: ['service', builderHref({}, 'build')],
  environment: ['platform', '#/build/path?focus=new:env'], ladder: ['platform', NEW_LADDER], gate: ['platform', '#/build/path?focus=new:gate'],
  source: ['platform', '#/build/path/sources/connect?step=1'], cluster: ['platform', '#/build/path/clusters/add'], agent: ['platform', '#/build/new?goal=agent&step=1'],
  offer: ['catalog', '#/build/new?goal=offer&step=1'], combine: ['catalog', COMBINE.h], 'golden-path': ['catalog', '#/build/new?goal=golden-path&step=1'],
  interface: ['catalog', '#/build/catalog?import=interface'], adapter: ['catalog', '#/build/catalog?import=adapter'],
  // a producer is the catalog's level 5: it starts behind the catalog door, on its level-5 row, where Install a producer
  // goes on to Sources (BuildCatalog, unified audit round 1, U42: a goal never leaves its door before the person acts)
  // R5-26 (plan D15): the producer goal (Build ?goal=producer) is Add a cluster, its one home; installing one Crossplane
  // package on clusters already connected is Data sources' install flow (INSTALL_PRODUCER), which the catalog's level-5 row
  // and the palette open
  producer: ['platform', '#/build/path/clusters/add'], catalog: ['catalog', '#/build/catalog?import=catalog'],
};
export const INSTALL_PRODUCER = '#/build/path/sources?focus=src:crossplane&install=1';
export const doorOf = (id: Door) => BUILD_DOORS.find((d) => d.id === id)!;
// The levels of abstraction, highest first: what each one lets you change. Every Build screen names its level (BuildLevel).
export const BUILD_LEVELS: [name: string, changes: string][] = [
  ['service', 'the offerings it uses and its values'],
  ['offering', 'what teams can request and how it is built'],
  ['interface', 'the fields a team fills, the same on every platform'],
  ['adapter', 'how this platform turns a request into resources'],
  ['producer and scope', 'what creates the resources and where it may act'],
];
// R18-16: the level 5 line, one plain sentence beside the button that changes it: which cloud accounts an offering may use
export const accountsLine = (list: readonly string[]) => `Cloud accounts it may use: ${list.length ? list.join(', ') : 'any (not restricted)'}`;
// R18-19: an offering's catalog badge in plain words: 'published' (a signed bundle in the catalog) and owners who disagree
export const PUB_WORD = 'published';
// an ownership conflict on a chip: the claimants are named on the owner line beside it, so the chip counts nothing
export const CLAIM_WORDS = 'teams disagree on its owner';
// The platform map's document and its one publish, in the words every page uses
export const MAP_WORDS = { doc: 'platform map', publish: 'Publish the platform map', review: 'Review and publish', retire: 'Take off every ladder' } as const;

// The lexicon (#600 M16 phase 2): the only visible vocabulary, one word per idea. Each entry is the word a person reads
// and its one plain line, which the glossary and the term's first appearance say. ladder, gate and Stage stay the
// visible words: the CLI, the CRDs, MCP and the docs use them, so the dashboard does too.
export const LEXICON = {
  todo: ['to do', 'Something a person decides, fixes or reviews. One subject and one action is one item.'],
  waiting: ['waiting', 'A delivery state only: a version stopped at a gate until it passes or a person decides.'],
  ladder: ['ladder', 'The order of environments a version moves through, such as test then prod.'],
  step: ['Step', 'One environment on a ladder.'],
  gate: ['gate', 'What a version passes before it enters the next environment. A step counts its gates; a check is only what a gate or a validation runs.'],
  // R17-18 (RC42): the decisions waiting for you are To decide on every surface, the group's one name
  toDecide: ['To decide', 'The decisions waiting for you: approve or reject each on its own page.'],
  // R17-18 (RC42): an environment is said by its declared name (prod); production is the tier an environment declares
  tier: ['production tier', 'The tier an environment declares (prod, staging, dev). An environment is always said by its own name, such as prod.'],
  stage: ['Stage', 'One service in one environment, such as payments-service in prod.'],
  approve: ['Approve', 'Let a waiting version move on, signed with your name.'],
  reject: ['Reject', 'Stop a waiting version, signed with your name.'],
  freeze: ['Freeze', 'Stop every promotion into a Stage until someone unfreezes it.'],
  unfreeze: ['Unfreeze', 'Let promotions into a frozen Stage move again.'],
  whoApproves: ['Who approves', 'A person approves every change, safe changes go on their own or everything goes on its own.'],
  pactoMode: ['Pacto mode', 'How much Pacto does on this installation, set in Settings > Advanced.'],
  foundRunning: ['Found running', 'Seen in a cluster or a catalog with no contract that describes it.'],
  notOffered: ['Not offered yet', 'Runs on the platform but no offering lets teams request it.'],
  uses: ['Uses', 'The resources and services a service depends on.'],
  usedBy: ['Used by', 'The services that use an offering.'],
  calls: ['Calls', 'The services this one sends requests to.'],
  calledBy: ['Is called by', 'The services that send requests to this one.'],
  ok: ['OK', 'Pacto checked it and it is fine.'],
  problem: ['Problem', 'Pacto checked it and something is wrong.'],
  cantTell: ["Can't tell", 'Pacto cannot see enough to judge. It never counts as OK.'],
  version: ['version', 'The software version, such as payments-service 2.2.0.'],
  revision: ['revision', 'One published edit of a block. Shown only on a result step and in History.'],
  history: ['History', "The Audit log filtered to one object, on that object's page."],
  // round 2 V38 (RC42): the terms the testers met with no explanation, each one record the screens and the glossary read
  applier: ['applier', 'The tool that applies a published change to a cluster, such as Argo CD or Flux.'],
  // R10-24 (RC42): the round 10 terms with no explanation
  promoter: ['promoter', "Pacto's part in each cluster that moves a version from one environment to the next once its gates pass. While it is paused, nothing applies and no decision counts."],
  adapter: ['adapter', 'How an offering is made on one platform, such as a Crossplane composition or a Helm chart. Teams use the offering; the platform team picks its adapter.'],
  wal: ['WAL archive', "A database's record of every change, kept in its backup bucket, so a restore can return to any moment."],
  // round 3 W29 (RC42): one name per setting and action, whatever word a person searches with
  emergencyAccess: ['Emergency access', "Time-boxed elevated access with a reason, a person's approval and an automatic revoke."],
  removeConnection: ['Remove connection', 'Take a connection between two blocks out of a service; neither block is deleted.'],
  apiserver: ['cluster API', "The Kubernetes API of a cluster, which answers whether you may change something there."],
  // R6-29 (RC42): the words Home's headings and lenses use, each defined once here
  readiness: ['readiness', 'How ready a service is for production: a score from the checks its contract declares, against its minimum.'],
  compliance: ['compliance', 'Whether what runs matches its contract: OK, a problem or Can\'t tell when Pacto cannot see enough.'],
  externalSystem: ['external system', 'A service outside your organization that yours call, such as Stripe. Nobody here owns it until a team takes ownership of it; that team is then its one owner, and it stays an external system, never one of the team\'s services.'],
  dataSource: ['data source', 'A place Pacto reads facts from, such as a cluster, Argo CD or a registry. Connect one in Data sources.'],
  // R9-28 (RC42): the words testers met on Home, the security lens, Delivery and Data sources with no definition
  expected: ['Expected', 'What a contract says should run or be called. Shown beside Observed, what Pacto found running.'],
  observed: ['Observed', 'What Pacto found running or being called, read from a data source.'],
  notCompliant: ['Not compliant', 'What runs contradicts its contract, and Pacto can show where.'],
  insufficientEvidence: ['Insufficient evidence', 'Pacto cannot read enough to judge, so it is neither OK nor a problem.'],
  advisory: ['advisory', 'A published vulnerability notice, such as a CVE, that names the packages it affects.'],
  exception: ['exception', 'A signed, time-boxed decision to accept a known problem, with a reason and an expiry.'],
  candidate: ['candidate', 'A version waiting to enter the next environment of its ladder.'],
  clusterUid: ['cluster UID', 'The identity Kubernetes gives a cluster; Pacto uses it to tell two clusters with one name apart.'],
  platformMap: ['platform map', 'The one published document that lists the environments, ladders and gates of this installation.'],
  touched: ['Touched', 'Changed by Pacto in a data source, such as a pull request it opened or a file it wrote.'],
  dataBox: ['data box', 'A database, cache or bucket a service uses, with where it runs, its backups and its restores.'],
  // R13-19 (RC42): the round 13 words with no explanation, and the scope control's own words
  showing: ['Showing', 'Which teams a page reads: your team by default, any teams you pick, or Everything for the whole organization. Home, Delivery, Metrics and the Audit log share it.'],
  temporary: ['temporary environment', 'A short-lived environment for trying a change before it moves on; it is removed when it expires.'],
  notEvaluated: ['Not evaluated', 'Nothing runs yet for Pacto to check, so there is no verdict. It never counts as OK.'],
  contractBump: ['contract bump', 'A new version of a contract, published when what it declares changes.'],
  teamMember: ['member', 'A person in a team: who may approve, own and act for that team.'],
  // R11-22 (RC42): the round 11 words with no explanation
  managed: ['managed', 'Created and kept by Pacto: a change to it goes through a plan and a person, never an edit in the cluster.'],
  hub: ['hub cluster', 'The cluster where Pacto runs and decides; it delivers to its member clusters.'],
} as const satisfies Record<string, readonly [string, string]>;

// The words people search the glossary with that are not the lexicon's own (#600 M16 phase 3): each lands on the
// lexicon entry that replaced it. A glossary row's name and its retired words' search words come from the glossary's
// names (pkg/glossary, mirrored in names.json); the rest are this lexicon's own words that name no glossary concept.
export const ALIASES: Record<string, keyof typeof LEXICON> = {
  ...(NAMES.aliases as Record<string, keyof typeof LEXICON>),
  environment: 'step', 'promotion order': 'ladder', path: 'ladder',
  blocked: 'waiting', attention: 'todo', approver: 'whoApproves',
  level: 'pactoMode', mode: 'pactoMode', inferred: 'foundRunning', unmanaged: 'foundRunning', consumer: 'usedBy', dependency: 'uses', caller: 'calledBy',
  unknown: 'cantTell', pause: 'freeze', resume: 'unfreeze',
  'argo cd': 'applier', flux: 'applier', 'write-ahead log': 'wal', 'point in time': 'wal',
  'emergency': 'emergencyAccess', detach: 'removeConnection', disconnect: 'removeConnection',
  apiserver: 'apiserver', 'api server': 'apiserver', 'advise': 'whoApproves', autonomous: 'whoApproves', 'autonomy gate': 'whoApproves',
  // R13-19 (RC42): one idea, one entry: conformance is compliance; the scope's old names find Showing; a gate's type finds
  // its one name's entry through GLOSS_AKA (kit.ts)
  conformance: 'compliance', me: 'showing', 'my teams': 'showing', fleet: 'showing', everything: 'showing', scope: 'showing',
  temporary: 'temporary', 'team member': 'teamMember',
  'managed by pacto': 'managed',
};
// R13-19: the scope control's words (Home's Showing listbox, kit/scope.ts), which the glossary's Showing entry says
export const SCOPE_WORDS = { label: 'Showing', all: 'Everything' } as const;

// The synonyms a person may search with but no screen says (W29, RC42): each is an alias of the one glossary term above,
// and glossary-copy.test.ts fails a component whose copy uses one, so one setting or action never has two names.
// The retired names among them come from the glossary's names (names.json synonyms).
export const SYNONYMS: readonly string[] = [...NAMES.synonyms, 'autonomy gate', 'detach', 'disconnect', 'apiserver'];

// The words the lexicon replaces (#600 M16 phase 2). platform-words.test.ts snapshots this list, so removing a ban shows
// up in review, and e2e/lexicon.spec.ts fails a demo route that renders one. The retired names come first, from the
// glossary's names (pkg/glossary, names.json banned: the words its copy checks hold); the rest are this lexicon's own.
export const BANNED: readonly (readonly [rule: string, re: RegExp])[] = [
  ...NAMES.banned.map((b) => [b.rule, new RegExp(b.word, b.flags)] as const),
  ['mock', /\bmock-?ups?\b/i],
  ['confirm-placement', /\bconfirm (?:placement|perf)\b/i],
  ['dri', /\bDRIs?\b/],
  ['successor', /\bsuccessors?\b/i],
  ['did-for-you', /\bwhat pacto did for you\b/i],
  ['explain-cause', /\bexplain cause\b/i],
  // R17-18 (RC42): what belongs to no domain is No domain, and a domain is never a 'domain group'
  ['domain', /\bdomain groups?\b/i],
  // R17-18 (RC42): a step's count names its gates (never 'N checks'), and the decisions waiting for you are To decide
  ['gates', /\b\d+ checks?(?:: | pass(?:es)?\b)/],
  ['to-decide', /(?<!To )\bDecide \d/],
  // R10-24 (RC42): the person's own requests are Your requests, the way every other surface addresses the reader
  ['your-requests', /\bMy requests\b/],
];
// A gate's id (pacto.errorbudget, pacto.provisionTarget): a machine string the copy names in words. pacto.yaml, pacto.lock,
// pacto.json, pacto.run and hosts such as pacto.trianalab.io or demo.pacto.local are no gate.
export const GATE_ID = /(?<![\w.\/-])pacto\.(?!(?:ya?ml|lock|json|run)\b)([a-z][a-zA-Z]*)\b(?!\.[a-z])/;
// The pacto commands a CLI line starts with (docs/cli-reference.md, vocab.test.ts keeps them in step): the cli rule
// matches 'pacto <command>', so an entity named pacto (the starter catalog's Pacto offering) followed by a word is no CLI.
export const PACTO_COMMANDS = ['agent', 'block', 'bootstrap', 'ci', 'cluster', 'completion', 'dashboard', 'delivery', 'diff', 'doc', 'evidence', 'explain', 'export', 'fleet', 'generate', 'graph',
  'impact', 'init', 'key', 'lock', 'login', 'logout', 'mcp', 'migrate', 'otel', 'pack', 'publish', 'pull', 'push', 'run', 'skills', 'stats', 'update', 'validate', 'version'];
// Machine strings: allowed only inside { } Code or a Details fold.
export const MACHINE: readonly (readonly [rule: string, re: RegExp])[] = [
  ['digest', /sha256:/],
  ['service-account', /system:serviceaccount:/],
  // a literal (PACTO_COMMANDS, vocab.test.ts checks they agree), so the list never ships in the first load
  ['cli', /\bpacto (?:agent|block|bootstrap|ci|cluster|completion|dashboard|delivery|diff|doc|evidence|explain|export|fleet|generate|graph|impact|init|key|lock|login|logout|mcp|migrate|otel|pack|publish|pull|push|run|skills|stats|update|validate|version)\b/],
  ['tool', /\bpacto_[a-z_]+/],
  ['code', /\b[A-Z][A-Z0-9]*_[A-Z0-9_]*[A-Z0-9]\b/],
  // a refusal code read as a label (flow audit B6: ParameterRequired, HostNotAllowed, ErrorBudgetLow): kit/Refusal says
  // its cause in words instead
  ['refusal-code', /\b[A-Z][a-z]+(?:[A-Z][a-z]+)*(?:Required|NotAllowed|NotFound|Taken|NotConformant|TooOld|Low|Stale|Unverified|Denied|Unreadable|OutOfRange|Mismatch)\b|\b(?:Non|Not)Compliant\b/],
  // a raw key read as a label (flow audit B6: minScore, backupBucket, pactoVersion): a form labels it by its schema title
  ['raw-key', /\b[a-z][a-z0-9]*[A-Z][a-z]+[A-Za-z0-9]*\b/],
  ['gate-id', GATE_ID],
];
// a list of three or more with a comma before its last 'and' or 'or' (no Oxford comma in UI copy)
// ponytail: list items of at most two words, so a clause between commas ('contract, pinned by digest, and goes') passes
const OXFORD = /\b[\w'’-]+, [\w'’-]+(?: [\w'’-]+)?, (?:and|or) /;

// What a page shows a person: all its visible copy, the copy outside Code and Details folds, its H1s and its first line
// (the line under the H1).
export type PageCopy = { text: string; bare: string; h1: string[]; first: string };
// lexiconLint lists the rules a page breaks, each with a short sample: a banned word anywhere, a machine string outside
// Code or Details, no H1, a first line of 15 words or more, an Oxford comma.
export function lexiconLint(c: PageCopy): { rule: string; sample: string }[] {
  const out: { rule: string; sample: string }[] = [];
  const hit = (rule: string, re: RegExp, s: string) => { const m = s.match(re); if (m) out.push({ rule, sample: s.slice(Math.max(0, m.index! - 30), m.index! + m[0].length + 30).replace(/\s+/g, ' ').trim() }); };
  for (const [rule, re] of BANNED) hit(rule, re, c.text);
  for (const [rule, re] of MACHINE) hit(rule, re, c.bare);
  hit('oxford-comma', OXFORD, c.text);
  if (!c.h1.some((h) => h.trim())) out.push({ rule: 'no-h1', sample: '' });
  const words = c.first.trim().split(/\s+/).filter(Boolean).length;
  if (words >= 15) out.push({ rule: 'first-line', sample: `${words} words: ${c.first.trim().slice(0, 80)}` });
  return out;
}
// cold test 14 C6: the one glossary phrase for backups and a return to a moment, said the same way on every surface (the
// field help, the data page, the restore dialog, the builder and the review)
export const BACKUP_GLOSSARY = 'Scheduled backups need no bucket. Point-in-time restore needs a backup bucket.';
// cold test 17 C8: said with the difference and whether one is set, never as a bare requirement; R18-53: short and plain,
// one clause a sentence can carry, said once per page
export const NO_PIT = 'without a backup bucket it restores only to a finished backup, not to any moment';
// the help of a field whose schema words contradict the glossary ("without it the database keeps no backup" beside an
// attached backup), keyed by its field name: the form says these instead
export const FIELD_HELP: Record<string, string> = {
  backupBucket: `The bucket the database records its changes in, so it can return to any moment. ${BACKUP_GLOSSARY}`,
  backupRetentionDays: 'How many days of changes and backups the database keeps in its backup bucket.',
};

// R14-21 (RC42): the one record of the Who approves levels, read by every surface (a Stage's choices, the humanizer, the
// delivery map's sentences, the glossary): its name as a choice, and what a Stage at that level does, as a sentence's verb
// ("payments in prod waits for a person to approve every change"). No other table words a level.
export const WHO_APPROVES: Record<string, { name: string; does: string }> = {
  observe: { name: 'Pacto only observes', does: 'only observes' },
  advise: { name: 'a person approves every change', does: 'waits for a person to approve every change' },
  'auto-nonbreaking': { name: 'safe changes go on their own', does: 'promotes safe changes on its own' },
  autonomous: { name: 'everything goes on its own', does: 'promotes every change on its own' },
};

// R6-02, R16-07 (RC03, RC46): the states a gate of the reader's own platform map draft is drawn in (data/api/arrives.ts
// edGraph): in the draft and not sent yet, or held by the ask already sent, waiting for team platform. Every list that
// tells the draft's gates apart from the published ones reads isDrafted, and the words a held kind gives read the state
export const GATE_DRAFT = 'draft, not published yet';
export const GATE_ASKED = 'proposed, waits for team platform';
export const isDrafted = (state: string): boolean => state === GATE_DRAFT || state === GATE_ASKED;
