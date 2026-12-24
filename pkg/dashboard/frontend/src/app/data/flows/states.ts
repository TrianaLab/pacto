// The flows' state words (unified audit round 7, R6-03 RC06): a state a flow page says (a registry read or not, an
// offering's availability, a golden path's newest signature, a cluster waiting for approval, a publish result) is read here
// from the model's own state word, once, so no view infers one state from another (facts.arch.test.ts 'derive').
import type { Result } from '../changeFlow.ts';
import { listOf, type RowsOf } from '../facts.registry.ts';

// a registry Pacto read whole is the source of truth; one it could not read is unknown
export const registryState = (r: { state?: string }) => (r.state === 'read' ? { sub: 'source of truth', tone: 'ok' } : { sub: 'unknown: Pacto could not read every repository', tone: 'unknown' });
// an offering's availability in an environment, said only when it is not available
export const availNote = (state: string, sep = ' · ') => (state === 'available' ? '' : `${sep}${state}`);
// the newest Audit log event's signature, as the golden path's signature reads it when the template names none
export const eventSignature = (e?: { verdict?: string; dangling?: boolean } | null) => (!e || e.dangling ? undefined : e.verdict === 'verified' || e.verdict === 'unsigned' ? e.verdict : undefined);
// a member cluster waiting for a person to approve it
export const clusterPending = (c?: { state?: string } | null) => c?.state === 'pending';
// the add-a-cluster stepper: 1 name it, 2 approve it, 3 it reports, 4 available
export const clusterStep = (m: { state?: string; status?: string } | null | undefined, named: boolean) => (!m ? (named ? 1 : 0) : m.state === 'pending' ? 2 : m.status === 'available' ? 4 : 3);
// a publish result's mark: published reads ok, anything else (a draft, not confirmed) waits
export const resultMark = (r: Pick<Result, 'state'>) => (r.state === 'Published' ? { cls: 'ok', glyph: '✓', published: true } : { cls: 'warn', glyph: '⧗', published: false });
// the checks of a form ([label, ok, ...]) that do not pass, with their count
export const failing = <T extends readonly [unknown, boolean, ...unknown[]]>(checks: readonly T[]): RowsOf<T> => listOf(checks.filter((c) => !c[1]));
// an environment's edge: drawn solid where the offering is available, dashed where it is not (yet)
export const availStyle = (state: string): 'solid' | 'dash' => (state === 'available' ? 'solid' : 'dash');
// R7-21 (RC58): one agent identity, however it is written: agent:claude@acme.com and claude@acme.com are the same agent,
// compared by idKey and shown by idSaid (the form Settings › Agents lists), never two spellings on two screens
export const idKey = (id: string) => id.trim().replace(/^agent:/, '').toLowerCase();
export const idSaid = (id: string) => id.trim().replace(/^agent:/, '');
// a readiness that blocks the publish (ChangeFlow's stop): the one reading of a plan's blocked state
export const isBlocked = (r: { state: string }) => r.state === 'blocked';
// an agent access mode: one that drafts and proposes changes, or one that only reads
export const agentProposes = (d: { mode?: string }) => d.mode === 'propose';
export const agentReadsOnly = (d: { mode?: string }) => d.mode === 'read';
// a registry Pacto read whole
export const registryRead = (r: { state?: string }) => r.state === 'read';
// the tone of something Pacto read or could not read
export const readTone = (read?: boolean | null) => (read ? 'ok' : 'unknown');
// a golden path's signature: its own when Pacto read one, else its newest event's
export const gpSignature = (t: { signature?: { status?: string } | null } | null | undefined, newest?: { verdict?: string; dangling?: boolean } | null) => (t?.signature?.status && t.signature.status !== 'unknown' ? t.signature.status : eventSignature(newest));
