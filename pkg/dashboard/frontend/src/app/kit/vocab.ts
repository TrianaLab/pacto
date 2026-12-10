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
