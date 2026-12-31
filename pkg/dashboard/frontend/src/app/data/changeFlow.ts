// The change flow's words (#600 M16 phase 5): edit, plan, Review and publish, result. One verb per outcome, the change
// as before and after, and what the result says, so every page that changes something says it the same way.
import type { BlockChangeBody, BlockPlan, BlockPublished } from '../../lib/api.ts';
import { publishedSaid } from '../kit/vocab.ts';
import { missingSaid as andList } from './core.ts';
import { labelOf, inSentence } from '../kit/labels.ts';
import { toYaml } from './flows/yaml.ts';
import { teamSaid } from './api/identity.ts';
import { readiness, type Readiness, type Step } from '../kit/readiness.ts';
import { fromServer, type Finding, type Said } from './served.ts';
import { wordOf } from './states.ts';

// madeKind (R5-02, RC08): the kind of object a change makes. The kernel plans a new service from a golden path as kind
// golden-path with start golden_path, but it makes a service: who publishes it (blockFlow's decision) and how every surface
// names it read this one rule, never the planned kind
export const madeKind = (c: Pick<BlockChangeBody, 'kind' | 'start'>) => (c.kind === 'golden-path' && c.start ? 'service' : c.kind);

// One field the change sets: its dotted key, what it was and what it becomes ('' before: the field is new; '' after: removed).
export type Delta = { key: string; from: string; to: string; weakens?: string };
// planDeltas is every field plan p changes against the revision it was planned on (cold test 15 B2): the server's one
// field diff (plan.changes, pkg/block FieldChanges), worked out from the same head the plan read, its files included (an
// offering's producers file, where its adapter and accounts live). The plain plan, the ask preview, a draft's card and its
// review all read it, so no surface parses YAML or reads another revision of its own.
export const planDeltas = (p: Pick<BlockPlan, 'changes'>): Delta[] => p.changes ?? [];
// planCode is the YAML behind a change's words, what every surface keeps behind its Code toggle: an offering's producers
// file (its adapters and accounts), else the declarations
export const planCode = (p: Pick<BlockPlan, 'files' | 'declarations'>): string => p.files?.['producers.yaml'] ?? p.declarations ?? '';
// planFiles is every file a plan publishes as one YAML text: the declarations, then each other file under its path (R5-03,
// RC64: an offering's adapter lives in producers.yaml, so a review that showed the declarations alone dropped it)
// R8-22 (RC58): a declaration the server answers as JSON text is shown as the YAML it is, never one line of JSON
const asYaml = (t: string): string => { if (!/^\s*[[{]/.test(t)) return t; try { return toYaml(JSON.parse(t)).replace(/^\n/, ''); } catch { return t; } };
export const planFiles = (p: Pick<BlockPlan, 'files' | 'declarations'>): string =>
  [asYaml(p.declarations ?? ''), ...Object.entries(p.files ?? {}).filter(([, t]) => t).map(([f, t]) => `# ${f}\n${asYaml(t)}`)].filter(Boolean).join('\n---\n');

// The one verb a change ends with: Request for what someone else provides, Approve and publish for a draft someone else
// planned, Send for approval when an agent plans what only a person changes (the plan's needsPerson codes and
// personKeys), else Publish. A person publishes those themselves: only the publish result says when a second signature
// is needed (resultOf).
export type Verb = 'Publish' | 'Send for approval' | 'Request' | 'Approve and publish';
export function verbOf(o: { request?: boolean; review?: boolean; agent?: boolean; plan?: Pick<BlockPlan, 'needsPerson' | 'personKeys'> | null }): Verb {
  if (o.request) return 'Request';
  if (o.review) return 'Approve and publish';
  return o.agent && (o.plan?.needsPerson?.length || o.plan?.personKeys?.length) ? 'Send for approval' : 'Publish';
}
// Who publishes, in words: the plan's keys only a person changes are named; its codes (SettingNeedsPerson) never are.
// gateways: another team's shared gateways the change routes through: the kernel pins the gateway's published version and
// asks its owner nothing (pkg/block/gateway.go), so the words say why that team does not sign (cold test 5, C4)
// V03 (RC02): what a view-only person reads beside a publish they may not make, the one sentence every publish surface says
export const VIEW_ONLY_WHY = 'You have view-only access, so you cannot publish: a person on the owning team publishes it. Ask them from its owner line.';
export function whoPublishes(o: { agent?: boolean; view?: boolean; plan?: Pick<BlockPlan, 'needsPerson' | 'personKeys'> | null; gateways?: readonly { name: string; owner: string }[] }): string {
  if (o.view) return 'Not you: a person on the owning team publishes it, since you have view-only access.';
  const keys = [...new Set((o.plan?.personKeys ?? []).filter((k) => !/^[A-Z][A-Za-z]+$/.test(k)))];
  const gw = (o.gateways ?? []).filter((g) => g.owner).map((g) => ` ${routeSign(g)}.`).join('');
  if (!o.agent || (!keys.length && !o.plan?.needsPerson?.length)) return `You. No second person needed.${gw}`;
  // R16-14 (RC22): a key reads by its field's label (the time zone, never timezone), the one label rule every form uses
  return (keys.length ? `A person publishes it: only a person changes ${andList([...new Set(keys.map((k) => `the ${inSentence(labelOf(k))}`))])}.` : 'A person publishes it: only a person makes this change.') + gw;
}
// why the owner of a shared gateway does not sign a route through it, the one wording the review and the route's notes use
// (R10-10, RC38) one display name per team: the identity record's teamSaid
export const teamWords = (owner: string) => teamSaid(owner);
// cold test 13 C15: a route is the service's own (the gateway sends traffic to it); the gateway's team keeps the gateway
export const routeSign = (g: { name: string; owner: string }) => `${g.name} belongs to ${teamWords(g.owner)}, who do not need to sign: a route is owned by the service the gateway sends traffic to, and ${teamWords(g.owner)} keeps the shared gateway running for every service that routes through it`;
// cold test 13 C15 and M3, the one publish label: the verb with the version it makes (Publish payments-webhooks 1.9.0),
// else with what it adds (Request database), else with how many changes it holds, so no button reads a bare Publish
// here and Publish 2 changes elsewhere
// R11-26 (RC50): one change names the object it changes (Publish pay), never "Publish 1 change"
// one: the flow makes one object its sentences describe (a wizard's Review and publish, steps off): the button names it,
// never "Publish 5 changes" counting the sentences of one connection or grant
// whatSaid: the one naming of what a change flow reviews, on its publish button and its empty review alike: a kind followed
// by a name equal to it is said once ("adapter adapter", an import named after its kind, reads "adapter")
export const whatSaid = (what: string) => what.trim().replace(/\s+/g, ' ').replace(/(^|\s)([\p{L}\p{N}][\p{L}\p{N}._-]*)(?:\s\2)+(?=\s|$)/gu, '$1$2');
export const publishLabel = (verb: string, o: { n: number; what?: string; name?: string; ver?: string; one?: boolean }) =>
  o.ver && o.name ? `${verb} ${o.name} ${o.ver}` : o.what ? `${verb} ${whatSaid(o.what)}` : (o.one || o.n === 1) && o.name ? `${verb} ${o.name}` : `${verb} ${o.n} ${o.n === 1 ? 'change' : 'changes'}`;

// What the result says once the write answered: a draft waiting for a second signature is never Published.
// digest: the published artifact's, when the reference names it: the Audit log event the result links to
// Not confirmed (unified audit round 1, U03): the write answered but the store every view reads did not serve it back in
// time, so the result never says Published: it says what Pacto knows and where the change shows once it is served.
// R10-09 (RC33): every result names the exact object and the digest the write answered, so "See in Audit log" opens the
// record the server wrote for it (objectAuditHref(object, digest), the one event store), never a free-text search
export type Result = { state: 'Published' | 'Needs a second signature' | 'Not confirmed'; text: string; ref: string; digest: string; object: string };
export function resultOf(p: Pick<BlockPublished, 'ref' | 'draft'>, unconfirmed = false): Result {
  const rev = p.ref.replace(/^oci:\/\//, '').replace(/@sha256:.*$/, '');
  const digest = p.ref.match(/sha256:[0-9a-f]+$/)?.[0] ?? '';
  const object = (rev.split('/').pop() ?? rev).split(':')[0];
  if (p.draft) return { state: 'Needs a second signature', text: `Saved ${rev} as a draft: a second person signs it before it changes anything.`, ref: rev, digest, object };
  if (unconfirmed) return { state: 'Not confirmed', text: `Pacto sent ${rev}, but does not read it back yet, so it may not have published. Open its page in a moment: if the change is not there, publish it again.`, ref: rev, digest, object };
  return { state: 'Published', text: publishedSaid(rev), ref: rev, digest, object };
}


// R7-08 (RC03): a publish's outcome, the only source of the word a live region, a heading or a toast says: published
// only when the store served every reference back and nothing went to a team or became a draft. writtenSaid is the same
// rule over a flow (blockFlow's outcomeSaid getter, CfView's live region and ViewSettings read it)
export type FlowOutcome = '' | 'published' | 'proposed' | 'draft' | 'unconfirmed';
export const flowOutcome = (published: readonly { draft?: boolean }[], proposedTo: string, unconfirmed: readonly string[]): FlowOutcome =>
  !published.length ? '' : proposedTo ? 'proposed' : published.some((p) => p.draft) ? 'draft' : unconfirmed.length ? 'unconfirmed' : 'published';
export const outcomeSaid = (o: FlowOutcome, team = ''): string =>
  o === 'published' ? 'Published' : o === 'proposed' ? `Proposed, not published yet: it waits for ${teamWords(team)} to accept it` : o === 'draft' ? 'Saved as a draft, not published yet: a person accepts it with their own signature' : o === 'unconfirmed' ? 'Sent, not read back yet: Pacto does not show it as published' : '';
export const writtenSaid = (f: { published: readonly Pick<BlockPublished, 'ref' | 'draft'>[]; unconfirmed: readonly string[]; proposed: string }): string =>
  outcomeSaid(flowOutcome(f.published, f.proposed, f.unconfirmed), f.proposed);
// waitsFor: the pill a value pending in a change that waits for a team carries, instead of a bare "changed"
export const waitsFor = (who: string) => `waits for ${teamWords(who)}`;

// R13-14 (RC64), the one Review verdict every flow's review says (kit/ChangeFlow for the builder, the offer and golden path
// wizards, a golden path's publish drawer, Connect, a declaration; the offer wizard's Checks rail reads unreadOf). It reads
// the whole plan: the findings the host was served, and every plan note the server marks a warning (R15-fields: its
// served flag, pkg/refusal WarningNote; a proof Pacto could not read is the server's ConformanceUnknown, never a match of
// the note's words), so nothing the plan warns of reads "found no problem"; and the viewer's outcome: a change that goes to
// the owning team for review (sends) is ready to send for review, never ready to publish. kit/ChangeFlow.verdict.property.test.ts drives
// every flow, role and note.
export type PlanNote = Said & { warning?: boolean };
export const CONFORMANCE_UNKNOWN = 'ConformanceUnknown';
// the notes a plan could not prove, as the server coded them (the offer wizard's Checks rail)
export const unreadOf = (notes: readonly PlanNote[]): PlanNote[] => notes.filter((n) => n.code === CONFORMANCE_UNKNOWN);
export function verdictOf(o: { findings?: readonly Finding[]; planNotes?: readonly PlanNote[]; next?: readonly Step[]; sends?: boolean; refused?: boolean }): Readiness {
  const r = readiness([...(o.findings ?? []), ...(o.planNotes ?? []).filter((n) => n.warning).map((n) => fromServer(n))], !!o.refused, o.next ?? []);
  if (!o.sends) return r;
  return { ...r, text: wordOf('readiness.sends', r.state) };
}

// R11-26 (RC50): the one stepper every change and every operation draws (ChangeFlow, a Stage or data box operation's
// dialog): Edit, then Review and publish, then Result; a change a person commits in Git ends at Review.
// changeFlow.steps.test.ts fails a flow that draws another set of step words.
export const flowSteps = (commit = false): string[] => (commit ? ['Edit', 'Review'] : ['Edit', 'Review and publish', 'Result']);
