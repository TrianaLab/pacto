// One signature vocabulary for every page (code-quality D5): only a verified signature is fine. Unsigned is unknown, a
// signer nobody trusts is a warning, and a dangling referrer or a signature that does not match is an error.
export type Sig = [tone: string, word: string];
export const SIG: Record<string, Sig> = {
  verified: ['ok', 'signature verified'], signed: ['ok', 'signed'],
  untrusted: ['warn', 'signed, but the signer is not a trusted publisher'],
  unverified: ['err', 'signature not verified'], invalid: ['err', 'invalid: the signature does not match the content'],
  dangling: ['err', 'dangling: the subject is not in its repository'],
  unsigned: ['unknown', 'unsigned'], 'not-checked': ['unknown', 'signature not checked'],
  unknown: ['unknown', 'unknown: Pacto could not check the signature'],
};
// sigOf reads a verdict, or an event whose dangling flag outranks its verdict; a verdict it does not know reads unknown.
export const sigOf = (e?: string | { verdict?: string; dangling?: boolean } | null): Sig => SIG[(typeof e === 'string' ? e : e?.dangling ? 'dangling' : e?.verdict) ?? ''] ?? SIG.unknown;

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
// A draft is an unsigned proposal a person accepts with their own signature; what a form holds before it is planned is
// unsaved changes. Every "saved as a draft" names where it is recorded.
export const draftSaid = (ref: string) => `Saved ${ref} as a draft: a person accepts it with their own signature. The Audit log records it.`;
export const DRAFT_HREF = '#/audit';
export const UNSAVED = 'Unsaved changes';
// The CI step a repository needs: one instruction for the repository page, Home and every agent prompt.
export const CI_STEP = 'run pacto ci init in the repository to write the CI step';
// One entry per gate type on every surface (#600 M15l): keyed by the type a step draws, and the gate block types that draw
// as one of them (approval as person, vulnerability as vuln, progressive as waves). short is the chip a step shows; name
// is the gate's name in the Create a gate form, on the Build map and its list, in the gate panel, on a Stage and a service.
export const GATE_WORDS: Record<string, { short: string; name: string }> = {
  check: { short: 'check', name: 'Contract check' }, impact: { short: 'impact', name: 'Impact check' },
  readiness: { short: 'readiness', name: 'Readiness minimum' }, person: { short: 'approval', name: 'Approval' },
  vuln: { short: 'vulnerabilities', name: 'Vulnerability check' },
  waves: { short: 'waves', name: 'Progressive rollout: waves and error budget' }, budget: { short: 'budget', name: 'Progressive rollout: waves and error budget' },
  verify: { short: 'verify', name: 'Verification' }, soak: { short: 'soak', name: 'Soak time' },
  policy: { short: 'policy', name: 'Policy' }, window: { short: 'window', name: 'Change window' },
  external: { short: 'external', name: 'External check' }, runtime: { short: 'runtime', name: 'Runtime match' },
};
// the type a step draws for a gate block type (policy.schema.json): the same table the server's gateBlockTypes holds
export const DRAWN_AS: Record<string, string> = { approval: 'person', vulnerability: 'vuln', vulnerabilities: 'vuln', progressive: 'waves' };
export const gateName = (t: string) => GATE_WORDS[DRAWN_AS[t] ?? t]?.name ?? t;
// New ladder, the one action every page offers (#600 M15l): Build › Environments adds a ladder to the shared draft and
// opens its card there, so the Build map, the Create menu, the chooser and the palette all link here
export const NEW_LADDER = '#/build/environments?new=ladder';
// The platform map's document and its one publish, in the words every page uses
export const MAP_WORDS = { doc: 'platform map', publish: 'Publish the platform map', review: 'Review and publish', retire: 'Take off every ladder' } as const;
