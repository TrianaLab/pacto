// The builder's state words (unified audit round 7, lane builder; R7-05, RC06): what a publish step, a temporary
// environment's box, a backup run, a preview phase or a prerequisite is, read here once from the word the server or the
// one preview phase answered, so no builder view infers one state from another (facts.arch.test.ts 'derive').
import type { Fact } from '../factRegistry.ts';
import { is } from '../states.ts';

type Step = { status?: string; name?: string; ref?: string };
// a publish set's step that published (with the name it published) or failed
export const stepDone = (x: Step): boolean => is('publishStep.status', x.status, 'published');
export const stepPublished = (x: Step): boolean => stepDone(x) && !!x.name;
export const stepFailed = (x: Step): boolean => x.status === 'failed';
// published: every step that published, by name, with its reference
export const publishedRefs = (steps: readonly Step[] | null | undefined): [string, string][] => (steps ?? []).filter((x) => stepPublished(x) && !!x.ref).map((x) => [x.name!, x.ref!]);
// a temporary environment's box as the drawing marks it: ready, failed or still unknown
export type Tone = 'ok' | 'breaking' | 'unknown';
export const boxTone = (b: { state?: string }): Tone => (b.state === 'ready' ? 'ok' : b.state === 'failed' ? 'breaking' : 'unknown');
// a backup run kept, or not
// runOk: a backup or restore run that succeeded; runArrives: a run still on its way (every run list reads these here)
export const runOk = (r: { status?: string }) => r.status === 'succeeded';
export const runArrives = (r: { phase?: string }) => r.phase === 'arrives';
export const backupKept = runOk;
// the preview phase has published what it ran (its hint is said once, in the row's callout)
export const phaseDone = (p: { state?: string } | null | undefined): boolean => p?.state === 'published';
// a run of a data box that is past arriving (its words describe where it runs)
export const runArrived = (r: { phase?: string } | null | undefined): boolean => !!r && r.phase !== 'arrives';
// a prerequisite this change resolves
export const prereqResolved = (p: { state?: string }): boolean => p.state === 'resolved';
// a preview status that is not ready yet keeps its status and logs open
export const previewReady = (s: { state?: string } | null | undefined): boolean => s?.state === 'ready';
// a gate record or dependency that breaks its consumer
export const breaks = (n: { state?: string }, d: { rangeStatus?: string }): boolean => n.state === 'breaking' || d.rangeStatus === 'out-of-range';

export const FACT: Fact = { id: 'builder-states', kind: 'status', selector: 'data/builder/states.ts#boxTone', read: 'blockPreviewState', surfaces: ['data-cb-pvst'] };
// a temporary environment's resource as its row marks it: the tone class and the glyph
export const resMark = (state?: string): { g: 'ok' | 'err' | 'unknown'; glyph: string } => (state === 'ready' ? { g: 'ok', glyph: '✓' } : state === 'failed' ? { g: 'err', glyph: '✕' } : { g: 'unknown', glyph: '⧗' });

// R12-16 (RC67): the one editor read of what a golden path leaves open: a slot (its requirement's reference) is open while
// the current draft holds no block the service uses that fills it (by name, offering or policy reference, compared by
// their last path segment). Every hint, button and panel that asks for a slot reads it from (schema slots, draft), never
// from the list the start read once, so a database the draft already holds closes its slot at once.
type SlotDraft = { nodes: readonly { id: string; name: string; offering?: string; policy?: string }[]; edges: readonly { from: string; to: string }[] };
const last = (x: string | undefined) => (x ?? '').replace(/[@:][^/]*$/, '').split('/').filter(Boolean).at(-1) ?? '';
export function openSlots(open: readonly string[], draft: SlotDraft, svc: string): string[] {
  const used = new Set(draft.edges.filter((e) => e.from === svc).map((e) => e.to));
  const held = new Set(draft.nodes.filter((n) => used.has(n.id)).flatMap((n) => [n.name, n.offering, last(n.policy)].filter(Boolean) as string[]));
  return open.filter((r) => !held.has(last(r)) && !held.has(r));
}
