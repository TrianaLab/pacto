// P6 (R4-31, R5-04, RC50): every publish, accept, declare and ask a view starts opens ChangeFlow, whose review and done state
// are projected from the planned change. The publishing operations are read from the one write path's registry
// (data/write.ts WRITE): each is named below as publishing or not, so a new operation fails here until it is classified.
// A file that writes or sends a publishing operation, or builds a block flow, renders <ChangeFlow>, or is a data-layer
// mechanism, or is named below as a view still to move, with the lane that owns it (each entry is an open R5-04 instance,
// so the list only shrinks and a new publish path fails here).
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((n) => { const p = join(d, n); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(n) && !/\.test\.ts$/.test(n) ? [p] : []; });
const src = (r: string) => readFileSync(join(APP, r), 'utf8');
// every operation of the write registry, publishing (it makes or asks for a signed revision a person reviews) or not
const OPS: Record<string, 'publish' | string> = {
  blockPublish: 'publish', blockPublishSet: 'publish', blockDraftPublish: 'publish', blockDraftAsk: 'publish',
  fleetAcceptExecute: 'publish', fleetDeclareAccept: 'publish', fleetCreateServiceAccept: 'publish',
  blockPreview: 'a temporary environment, discarded or extended from its own panel', blockPreviewDiscard: 'removes a temporary environment',
  blockPreviewExtend: 'extends a temporary environment', blockDraftWithdraw: 'withdraws a draft the person asked for',
  deliveryPropose: 'proposes a promotion a Stage carries', deliveryDecide: 'a decision on a held promotion (Approve, Reject)',
  deliveryCancel: 'cancels a promotion', deliveryLadderConfirm: 'confirms the installation ladder', fleetClusterApprove: 'approves a member cluster',
};
const REGISTRY = [...src('data/write.ts').slice(src('data/write.ts').indexOf('export const WRITE = {')).split('export const READ_ONLY')[0].matchAll(/^ {2}(\w+): \{/gm)].map((m) => m[1]);
const PUB = Object.keys(OPS).filter((k) => OPS[k] === 'publish');
const PUBLISHES = new RegExp(`(write|send)\\('(${PUB.join('|')})'|create(Block|Declare)Flow\\(`);
// a flow built only to check a draft as it is typed (Build > Advanced's code view: the unsaved changes bar publishes it)
// is no publish site: it never calls publish and draws no review of its own
const publishes = (t: string) => PUBLISHES.test(t) && (/(write|send)\('/.test(t) || /\.publish\(|<ChangeFlow/.test(t));
// the mechanisms themselves: the one write path, the flow, the ordered publish, the proposal and the action registry's
// plans. A mechanism is a module: only a component renders, so the rule that a publish renders ChangeFlow is a component's
const isMechanism = (r: string) => r.endsWith('.ts');
// views that still publish through a flow of their own (open R5-04 instances), each with the lane that moves it onto
// ChangeFlow against this test: drop the entry once it renders <ChangeFlow>
const TO_MOVE: Record<string, string> = {
  'kit/DelMenu.svelte': 'sources (removals)',
  'views/arrives/ImplEdit.svelte': 'builder', 'views/arrives/Bundled.svelte': 'builder', 'views/ops/Producers.svelte': 'sources',
};

describe('P6: every publish opens ChangeFlow (RC50)', () => {
  const hits = files(APP).filter((f) => publishes(readFileSync(f, 'utf8'))).map((f) => relative(APP, f).split('\\').join('/'));
  it('every operation of the write registry is classified as publishing or not, with why', () => {
    expect(REGISTRY.length).toBeGreaterThan(10);
    expect(REGISTRY.filter((k) => !(k in OPS)), 'classify the new operation in OPS: a publishing one opens ChangeFlow').toEqual([]);
    expect(Object.keys(OPS).filter((k) => !REGISTRY.includes(k)), 'an operation the registry no longer holds').toEqual([]);
  });
  it('no publishing view outside ChangeFlow but the ones named to move', () => {
    const bad = hits.filter((r) => !isMechanism(r) && !(r in TO_MOVE) && !src(r).includes('<ChangeFlow'));
    expect(bad, 'render the publish through kit/ChangeFlow.svelte').toEqual([]);
  });
  it('the list of views to move only names views that still need it', () => {
    expect(Object.keys(TO_MOVE).filter((r) => !hits.includes(r) || src(r).includes('<ChangeFlow'))).toEqual([]);
  });
  // one Review and publish: a view that renders ChangeFlow never draws a publish button of its own beside it
  // a publish ChangeFlow's own button runs for a second thing chosen inside the same review: the function holding the
  // view's publishSigned is handed to ChangeFlow as a From's publish (publish: fn), so ChangeFlow's button runs it
  const viaFrom = (t: string) => [...t.matchAll(/publishSigned\(/g)].every((m) => {
    const fn = [...t.slice(0, m.index).matchAll(/function\s+(\w+)\s*\(/g)].at(-1)?.[1];
    return !!fn && new RegExp(`\\bpublish:\\s*${fn}\\b`).test(t);
  });
  it('a view that renders ChangeFlow publishes only through it (one drawer, one verb set)', () => {
    const own = hits.filter((r) => { const t = src(r).replace(/\/\/.*$/gm, ''); return t.includes('<ChangeFlow') && (/\bflow\.publish\(|data-cfpublish/.test(t) || (/publishSigned\(/.test(t) && !viaFrom(t))); });
    expect(own, 'the publish button is ChangeFlow\'s (data-cf-publish), never the page\'s').toEqual([]);
  });
  // a fresh sign-in signs every publish: the flow asks it (blockFlow publish), and a direct write of a publishing operation
  // outside the mechanisms names it in the same file
  it('every direct write of a publishing operation asks for a fresh sign-in', () => {
    const direct = files(APP).map((f) => relative(APP, f).split('\\').join('/')).filter((r) => !isMechanism(r) && new RegExp(`(write|send)\\('(${PUB.join('|')})'`).test(src(r)));
    expect(direct.filter((r) => !/freshSignIn|publishSigned|part of the Review and publish that just asked for the fresh sign-in/.test(src(r)))).toEqual([]);
  });
  // the result names exactly the object the change planned: ChangeFlow reads the name from the planned change at the
  // moment Publish is pressed, never from the page after it reads again (R5-04: an exception's result named the next service)
  it('ChangeFlow names its result from the planned change', () => {
    const cf = src('kit/ChangeFlow.svelte');
    expect(cf).toMatch(/const press = \(\) => \{ at = \{ name: \(flow\.plans\[0\]\?\.c/);
    expect(cf).toMatch(/Open \{rName\}/);
    expect(cf).not.toMatch(/Open \{name\}/);
  });
  // R6-12 (RC50), the property: each publishing operation of the registry, one by one, is written only by a mechanism (the
  // one write path's flows) or by a view that renders ChangeFlow; and each flow publishes exactly the change it planned
  // (every planned field, a declaration's owner, version and accepted fields included), never the fields read again after
  it.each(PUB)('%s is written only through a ChangeFlow flow', (op) => {
    const sites = files(APP).map((f) => relative(APP, f).split('\\').join('/')).filter((r) => new RegExp(`(write|send)\\('${op}'`).test(src(r)));
    expect(sites.filter((r) => !isMechanism(r) && !(r in TO_MOVE) && !src(r).includes('<ChangeFlow')), `${op}: write it through kit/ChangeFlow.svelte`).toEqual([]);
  });
  // R6-25 (RC09), the property: every declare door (Accept, Describe it in a contract, an XRD's accept, the palette) opens
  // one declare flow: a service's goes to the builder's declare mode through the one door (kit/doors.ts declareDoor), any
  // other kind to kit/Declare.svelte, which plans and publishes through data/flows/declareFlow; no page plans or writes a
  // declaration itself (reads of the proposed contract only: data/api/entity.ts and data/api/build.ts)
  it('every declare door opens the one declare flow', () => {
    const all = files(APP).map((f) => relative(APP, f).split('\\').join('/')).filter((r) => !/\.test\.ts$/.test(r));
    // a declaration is planned by a read (api.fleetDeclare) in a selector module and written (fleetDeclareAccept) by one
    // flow, the one that plans the body it writes; a table that names the operation (permissions, status parts) calls neither
    const plans = all.filter((r) => /\bapi\.fleetDeclare\(/.test(src(r)));
    const writes = all.filter((r) => /\b(write|send)\('fleetDeclareAccept'/.test(src(r)));
    expect(plans.filter((r) => !r.startsWith('data/')), 'plan a declaration through a data/ selector, never in a page').toEqual([]);
    expect(writes.length, 'one flow writes a declaration').toBe(1);
    expect(plans).toContain(writes[0]);
    // the builder's declare mode is opened by the one door: only the module that exports declareDoor builds its link
    const door = all.filter((r) => /export const declareDoor\b/.test(src(r)));
    expect(door.length).toBe(1);
    expect(all.filter((r) => /declare: '1'/.test(src(r))), 'open declare mode through declareDoor').toEqual(door);
    expect(src('kit/Declare.svelte')).toMatch(/kind === 'service' && !fromDraft && !supersedes\) \{ location\.hash = declareDoor\(name\)/);
  });
  it('each flow publishes the body it planned', () => {
    expect(src('data/flows/declareFlow.svelte.ts')).toMatch(/write\('fleetDeclareAccept', \{ \.\.\.planned, intentDigest, mode \}\)/);
    expect(src('data/blockFlow.svelte.ts')).toMatch(/write\('blockPublish', \{ \.\.\.p\.c, intentDigest: p\.plan!\.intentDigest! \}\)/);
    // a declare door draws its fields inside ChangeFlow: no modal, verb or done state of its own
    expect(src('kit/Declare.svelte')).toMatch(/<ChangeFlow \{flow\}/);
    expect(src('kit/Declare.svelte')).not.toMatch(/data-declare-go|data-declare-done|runSignedWrite/);
  });
  // R7-07 (RC50), the property over every decision verb: a decision (Approve, Reject, accept, Withdraw) is planned and
  // confirmed through the one confirm step (kit/ActionConfirm.svelte, the actions registry), the only place a Reject's
  // reason is typed; the one decide write sends that reason; the ended decision, its person gate and the feed say the
  // recorded outcome (data/flows/outcome.ts), so no surface keeps a reason input, a doubled verb or a "nobody approved"
  it.each(['approve', 'hold', 'accept', 'withdraw'])('a %s decision passes through the one confirm step', (verb) => {
    expect(src('data/api/delivery.ts')).toMatch(/actions\.confirm = async \(i\) => \{[^\n]*parse\(id\) \? confirmOf\(id\)/);
    expect(src('data/api/delivery.ts')).toContain(verb === 'hold' ? "hold: 'rejected'" : verb === 'withdraw' ? "withdraw: 'withdrawn'" : `${verb}: 'approved'`);
  });
  it('a Reject\'s reason is typed only in the confirm step, written with the decision and said from the record', () => {
    const all = files(APP).map((f) => relative(APP, f).split('\\').join('/'));
    const notes = all.filter((r) => src(r).includes('data-reject-note'));
    expect(notes.length, 'one confirm step types a reason').toBe(1);
    expect(src(notes[0])).toMatch(/actions|confirm/i);
    expect(all.filter((r) => /(write|send)\('deliveryDecide'/.test(src(r))).length, 'one decide write').toBe(1);
    expect(src('data/api/delivery.ts')).toMatch(/send\('deliveryDecide', ns, name, d, d === 'reject' \? rejectNotes\.get/);
    // the gate a rejection fails reads the server's step evaluation ("Rejected by …: why", GET /api/delivery/steps, RC10)
    expect(src('data/api/decision.ts')).toMatch(/recordedOutcome\(/);
    expect(src('views/delivery/DlvDecision.svelte')).toMatch(/recordedOutcome\(/);
  });
  // one wording: every fresh sign-in of a publish signs "this revision"; only a removal (no publish, R18-37) says so
  it('every fresh sign-in of a publish says one wording', () => {
    const said = files(APP).filter((f) => !/\.test\.ts$/.test(f)).flatMap((f) => [...readFileSync(f, 'utf8').matchAll(/(freshSignIn|publishSigned)\([^;]*?'(this [a-z]+)'/g)].map((m) => m[2]));
    expect([...new Set(said)].filter((w) => w !== 'this revision' && w !== 'this removal' && w !== 'this change')).toEqual([]);
  });
});
