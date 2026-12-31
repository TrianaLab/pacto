// A delivery decision's page and a Stage's page (#600 M8), apart from delivery.ts so the first load carries neither: only
// the Delivery views that draw them import this module.
import { decisionKey } from '../factRows.ts';
import { checksOf, readStepOf, type StepEvaluation } from './steps.ts';
import { may as mayOn } from '../flows/perm.ts';
import { when } from '../../kit/acting.ts';
// MAY_DECIDE: why a person may decide a change its owners do not hold for themselves
const MAY_DECIDE = 'You may decide it: you did not propose it, and your cluster role lets you approve it.';
import { actorWord } from '../../../lib/format.ts';
import { gateName } from '../../kit/vocab.ts';
import { compareHref } from '../../kit/doors.ts';
import { teamSaid, teamsSaid } from './identity.ts';
import { recordedOutcome } from '../flows/outcome.ts';
import { decisionRecord, decisionSigner, whoDecides } from '../flows/decisionKind.ts';
import { dayTwo, REV_UNNAMED, nameRevisions } from '../../kit/human.ts';
import { fails, gateLabel } from '../verdict.ts';
import { statusSaid, servedStatus, type Resolved } from '../status.ts';
import { opHeld, opConcluded } from '../write.ts';
import { is, toneOf, wordOf } from '../states.ts';
import { approvalLine, teamsOf } from '../approvalRule.ts';
import { refusalWord } from '../refusalWords.svelte.ts';
import { readEnvironments } from './fleet.ts';
import { api, type DeliveryEnvironments, type DeliveryInbox, type DeliveryHistory, type DeliveryOperation, type DeliveryBlame, type DeliveryLifecycle, type DeliveryCaller, type DeliveryTrust, type DeliveryProgress } from '../../../lib/api.ts';
import { W } from '../../kit/words.ts';
import { ask, cached } from '../core.ts';
import { factNow, type Fact } from '../fact.svelte.ts';
import { prereqsAt, waitingIn, waitingSaid } from './databox.ts';
import { openSaid } from '../prereq.ts';
import { actor } from '../../../lib/session.svelte.ts';
import { localStamp, plural, decisionHref } from '../../kit/kit.ts';
import { T, LEVELS, nsOf, envOfHeld, signerOf, ladderId, digestOf, remember, callerNow, heldNow, budgetText, consumerWords, readCaller, readModel, isRaise, outcomeOf, dlvDone, sendingSaid, stageFile, toYaml, type DecisionM, type DlvModel, type Promo, type Refused, type StageM, type StageTarget, type Station } from './delivery.ts';

type Env = DeliveryEnvironments;
type Held = NonNullable<DeliveryInbox['held']>[number];

// refusedOn: the refused events about the change's service since the change was asked, who and when, newest first as the
// Audit log answers them; null when it does not answer
export async function refusedOn(op: NonNullable<DeliveryOperation['operation']>, svc: string): Promise<Refused[] | null> {
  if (!svc) return [];
  const since = op.metadata?.creationTimestamp;
  const p = await api.audit({ object: [svc], action: ['refused'], ...(since ? { since } : {}), limit: 20 }).catch(() => null);
  return p ? (p.events ?? []).map((e) => ({ who: e.actor || 'someone unnamed', at: e.time, code: e.code ?? '' })) : null;
}
// why a held change offers this person no decision, in the server's words for its code (GET /api/refusal-words,
// R15-fields: never a table kept here): the cause, then the step the person takes; the code stays in the fact
const refusalWhy = (code: string) => { const w = refusalWord(code); return w ? `${w.cause} ${w.step}.` : ''; };
// where to find an operation named by the address: an inbox row, a moving change or a Stage held on it ("ns/name" as is)
export function locate(id: string, env: Env, inbox: DeliveryInbox | null): { ns: string; name: string } | null {
  const k = id.indexOf('/');
  if (k > 0) return { ns: id.slice(0, k), name: id.slice(k + 1) };
  const h = inbox?.held?.find((x) => x.name === id) ?? env.moving?.find((x) => x.name === id) ?? env.environments?.find((x) => x.heldOperation === id);
  return h ? { ns: h.namespace, name: id } : null;
}
// which source judges a signer, in words (the read's ruleSource)
// (pkg/facts States trust.ruleSource, RC06)
export function decisionOf(A: DeliveryOperation, M: DlvModel, env: Env, blame: DeliveryBlame | null, more: { caller?: DeliveryCaller | null; trust?: DeliveryTrust | null; item?: Pick<Held, 'consumers'> | null; team?: string; step?: StepEvaluation | null } = {}): DecisionM {
  const op = A.operation!;
  const ns = op.metadata.namespace ?? '', name = op.metadata.name ?? '', s = op.status, plan = s.plan;
  const row = env.environments?.find((r) => r.namespace === ns && r.stage === op.spec.stage);
  const mv = env.moving?.find((m) => m.namespace === ns && m.name === name);
  // an environment operation runs on no Stage (its environment names it)
  const stage = op.spec.stage ?? '';
  const svc = row?.service || mv?.service || stage, where0 = A.environment || row?.environment || mv?.environment || stage;
  // a concluded change keeps its version (r4 M7): the plan's, the moving change's, the version of the digest it moved to,
  // else the one this page read while it waited
  const ver = plan?.toVersion || mv?.version || A.versions?.[plan?.to || s.pointer?.after || op.spec.params?.to || ''] || heldNow().find((h) => h.namespace === ns && h.name === name)?.toVersion || '';
  const what = `${svc}${ver ? ' ' + ver : ''}`;
  const may = new Set(A.actions ?? []);
  const waiting = opHeld(s) && !s.outcome;
  // cold test 10 B3: a withdrawn request concludes Cancelled and keeps its record, read as Withdrawn
  const gone = is('operation.outcome', s.outcome, 'withdrawn');
  const st = (waiting ? 'waiting' : wordOf('operation.outcome', s.outcome, 'moving')) as DecisionM['st'];
  const accept = may.has('accept-unknown') && !may.has('approve');
  const type = op.spec.type, raise = isRaise(type);
  // a day-2 operation (a restart, a freeze, a scale) is its own record: no promotion title, gates or Roll back (U12, RC11)
  const d2 = dayTwo(type);
  // a digest in the server's prose reads as the version it names (the full digest stays in the facts and the Code view)
  const prose = (t: string) => t.replace(/sha256:[0-9a-f]{6,}/g, ver || 'this artifact');
  // R10-12 (RC82): the kind's one record (data/flows/decisionKind.ts) titles the page and its confirm step alike
  const rec = decisionRecord({ type, svc, ver, env: where0, signer: op.spec.params?.publisher });
  const title = rec.title;
  // R18-04 (RC02): whether the reader decides is the served step evaluation's one answer (approve: a person's decision is
  // asked, nothing holds the step and this reader's decision would count), read by the status line and the Approve offer
  // alike: ladder-perf said "Waiting for you" beside an Approve disabled because no owner is known. With no step read
  // (a decision that moves no version), the operation's own may.
  const approves = more.step ? !!more.step.approve : may.has('approve');
  const mayDecide = approves || may.has('accept-unknown');
  // cold test 16 C3: the ONE delivery-state record the headline, the attribution and the main action read: who approved it
  // (the person, never the promoter that proposed it), and while it moves "Moving test to 1.9.0, approved by Alice"
  // who approved, as the server's step evaluation records it (its person gate passed or accepted, by whom); the change's own
  // approvals only when no step is read (a decision that moves no version)
  const approver = [...new Set((more.step ? (more.step.gates ?? []).filter((g) => is('gate.result', g.result, 'passed') && g.by).map((g) => g.by!) : (s.approvals ?? []).filter((a) => a.decision === 'approve' || a.decision === 'accept-unknown').map((a) => a.by)).map(actorWord))].join(', ');
  const movingSaid = `Moving ${where0} to ${ver || svc}${approver ? `, approved by ${approver}` : ''}`;
  const status = waiting ? (mayDecide ? 'Waiting for you.' : 'Waiting for a person.')
    : st === 'done' && d2 ? `Done${s.times?.finished ? ' at ' + localStamp(s.times.finished) : ''}: ${actorWord(op.spec.actor.user)} ${d2.past} ${svc} in ${where0}.`
    : st === 'done' ? `Done${s.times?.finished ? ' at ' + localStamp(s.times.finished) : ''}: ${what} moved into ${where0}${s.verification ? ', ' + s.verification.toLowerCase() : ''}.`
      : gone ? `Withdrawn${s.times?.finished ? ' at ' + localStamp(s.times.finished) : ''}: nothing changed on the Stage.`
      : st === 'failed' && recordedOutcome(s.approvals)?.decision === 'reject' ? recordedOutcome(s.approvals)!.text
      : st === 'failed' ? `${s.outcome}: ${s.message || s.reason || 'nothing changed on the Stage'}.` : `${movingSaid}.`;
  const lad = M.ladders.find((l) => l.id === mv?.ladder) ?? M.ladders.find((l) => l.path.includes(where0));
  const path = lad ? lad.path : [where0];
  const ri = path.indexOf(where0);
  // inside the undo window the page reads as the reader decided it (the Approve result, cold test 4 C2)
  const key = decisionKey(ns, name);
  const dd = waiting ? dlvDone(key) : '';
  // where it is, in plain words: the step it waits at (or the Approve just given), the steps it passed, and a step still
  // ahead pending, never a green check (cold test 4, C2)
  // RC10: with the step read, where it is reads the server's step sentence (StepEvaluation.next), never a word made here
  const here = dd ? (dd === 'approved' ? 'your approval is on its way' : 'your rejection is on its way') : more.step ? more.step.next : st === 'done' ? 'runs here' : gone ? 'withdrawn' : st === 'failed' ? (s.outcome || 'failed').toLowerCase() : dd ? (dd === 'approved' ? 'your approval is on its way' : 'your rejection is on its way') : waiting ? (mayDecide ? 'waits for your approval' : 'waits for a person to approve') : (s.phase || 'moving').toLowerCase();
  // cold test 10 C10: a one-off operation (a restore, a backup, a restart) moves no version along a ladder: it has no
  // "Where is it now?" and its impact is its own target, never a promotion's
  const oneOff = !raise && !/\/(promote|rollback|override)$/.test(type);
  const target = op.spec.params?.restore?.configuration || op.spec.params?.claim || '';
  const where = oneOff ? [] : path.map((r, k): Station => ({ name: r, sub: r === where0 ? here : k === ri + 1 ? 'next, after its gate' : '', state: r === where0 ? (gone ? 'pending' : toneOf('station.state', st) as Station['state']) : k < ri ? 'ok' : 'pending' }));
  // RC10: who it reaches is the server's one set, the step evaluation's (or, unread, the inbox item's, the same set)
  const consumers = (more.step ? more.step.consumers : more.item?.consumers) ?? null;
  const cw = consumerWords(raise, consumers);
  // the figure answers in the map's words; the operation's own message is the first fact. cold test 17 C4: the server's
  // one-line summary ('delivery.pacto.trianalab.io/promote on Stage x, sha256:a -> sha256:b') is the API's, kept in the
  // Code view, never a fact a person reads
  const long = prose(s.message || '');
  const facts: [string, string][] = [...(long ? [['Why', long] as [string, string]] : []), ['Consumers', cw.fact]];
  const q = s.question || plan?.question || '';
  // RC10: the step this change is judged on, as the server evaluated it (GET /api/delivery/steps?operation=): the gates
  // and results the Stage page lists too. A decision that moves no version (a trust, an adopt, a restore) waits at no
  // step: no step's gates apply to it (R10-12)
  const checks = d2 || (!rec.moves && !raise) ? [] : checksOf(more.step);
  // RC10: how many of the teams asked approved is the person gate's own reason on the server's step (1 of 2 teams; who is left)
  const personGate = (more.step?.gates ?? []).find((g) => g.type === 'person');
  if (plan?.floor?.owners?.length && personGate) facts.push(['Approvals', personGate.reason || personGate.rule]);
  // the promoter's own proposal reads as Pacto's, after the step before passed
  facts.push([d2 ? 'Asked by' : 'Proposed by', s.actorClass === 'controller' || /:pacto-operator-delivery$/.test(op.spec.actor.user) ? (rec.kind === 'trust' ? 'Pacto, when a version arrived signed by an identity no publisher rule covers' : !rec.moves && !raise ? 'Pacto' : ((prev) => (prev ? `Pacto, once ${prev} passed its gates` : 'Pacto, when the version was published'))(lad?.path[(lad?.path.indexOf(where0) ?? 0) - 1])) : actorWord(`${op.spec.actor.user}${op.spec.onBehalfOf ? ' on behalf of ' + op.spec.onBehalfOf.user : ''}`)]);
  // what runs there by its version, and who put it there in words (r4 M12); the digest stays in Details and the Code view
  // cold test 16 C3: put there by the person who approved the change that put it there, else by who proposed it; while this
  // change still moves, what runs is not settled, so the fact says it arrives (the page's line leaves it out)
  const blamedBy = (() => { const c = blame?.change; const ap = [...new Set((c?.approvals ?? []).filter((a) => a.decision === 'approve').map((a) => actorWord(a.by)))].join(', '); return ap ? `approved by ${ap}` : c?.actor ? `put there by ${actorWord(c.actor)}` : ''; })();
  // W9 cold approver M3: with no version the Stage's own record names, what runs is the served base (changeBase), the
  // read the service's Changes page says "running in" from, so the two pages never tell different stories
  if (blame) facts.push(['Running now', st === 'moving' ? `${ver || 'this version'} is arriving, ${approver ? `approved by ${approver}` : 'not verified yet'}` : `${row?.version || A.versions?.[blame.digest] || (blame.digest ? REV_UNNAMED : '') || runningSaid(A.base) || wordOf('blame.completeness', blame.completeness, 'nothing yet')}${blamedBy ? ', ' + blamedBy : ''}`]);
  // W9 cold approver: exactly what a decision signs for, its digest, beside the version (Details and the confirm step)
  const digest = plan?.to || op.spec.params?.to || '';
  const refusal = waiting && !may.has('approve') && !may.has('accept-unknown') ? A.decisionRefusal || '' : '';
  // R5-22/R5-31: why you may not decide is said once, in words (whyYou below), never again as a fact holding its code
  // W9: who a decision offered here is signed as is the served signAs, drawn by the primary action (one fact, one place)
  if (waiting && !A.signAs) facts.push(rec.subject ? decisionSigner(signerOf(more.caller ?? null)) : signerOf(more.caller ?? null));
  // the subject a kind acts on comes first (the signer a trust decision trusts)
  if (rec.subject) facts.unshift(rec.subject);
  // which source judges the artifact's signer: the installation's rule, the signed policy or only a person's pin
  if (more.trust) { const w = wordOf('trust.ruleSource', more.trust.ruleSource, more.trust.ruleSource); facts.push(['Who may publish it', `${w[0].toUpperCase()}${w.slice(1)}${(more.trust.ruleSource === 'none' || more.trust.ruleSource === 'unknown') && more.trust.noRule ? '. ' + more.trust.noRule : ''}`]); }
  // a decision that stopped waiting is offered to nobody (U44): it says who was asked, never that you are offered it
  const whyYou = !waiting && opConcluded(op.status) && !(op.status.approvals ?? []).length ? `Nobody decides it any more: it ${String(op.status.outcome ?? 'ended').toLowerCase()}${plan?.floor?.owners?.length ? ` while it waited for ${plan.floor.owners.join(', ')}` : ''}.`
    : refusal ? refusalWhy(refusal) || `Pacto offers you no decision: ${refusal}.`
    : waiting && more.caller?.class === 'agent' ? refusalWhy('AgentsMayNotApprove')
    : plan?.floor?.owners?.length ? `${whoDecides(plan.floor.owners)}. You are offered the decision because you may answer for ${plan.floor.owners.length === 1 ? 'it' : 'one of them'}.` : !more.team ? MAY_DECIDE
    // RC85: while who owns it is read, the reason says what Pacto reads, never that you may decide it or that its owners do
    : when(mayOn({ owner: more.team, verb: 'edit' }), { loading: (m) => m.why, allowed: MAY_DECIDE, refused: `${teamSaid(more.team).replace(/^t/, 'T')} owns ${stage || 'this Stage'}: your cluster role lets you decide it, but its owners decide it unless they ask you to.` });
  // what holds this change: a failing check of its own (a low error budget its own Stage planned too, said in the record's
  // words with its remedy: cold test 9 B1), never a step's state that another Stage on the step holds
  const fail = checks.find((c) => c.tri === 'Problem' && !c.step);
  const owners = plan?.floor?.owners ?? [];
  // cold test 10 B5: who approves, from the approval rule itself (the teams asked, never the person who asked)
  const teams = teamsOf(owners), agentAsked = s.actorClass === 'agent' || !!op.spec.onBehalfOf;
  const rule = approvalLine(teams, { agent: agentAsked, asker: refusal === 'OwnChange' ? 'you' : actorWord(op.spec.actor.user) });
  // R10-03, R11-03: what it waits for is the server's step sentence, the one the Stage page says (a hold first, then a failing
  // gate, then the person asked); the change's own words only when it waits at no step (a trust, an adopt, a restore)
  const waits = !waiting ? '' : more.step ? more.step.next
    : fail ? `Waiting because a gate does not pass. ${fail.text}.${fail.remedy ? ` ${fail.remedy}.` : ''}`
    : mayDecide ? `Waiting for you because ${/did not raise|\bagent\b/i.test(q) ? 'an agent raised it and ' : ''}${where0} needs a person${owners.length ? ` from ${teamsSaid(owners)}` : ''} to approve.`
    : `Waiting until ${rule}.`;
  // inside the undo window no second decision is offered
  // to and from are the digests it moves between (cold test 16 C2: the environment's name here sent the confirm step's change
  // summary to nothing); the environment is envOfHeld's
  if (waiting) remember({ namespace: ns, name, service: svc, stage, toVersion: ver, fromVersion: (plan?.from && A.versions?.[plan.from]) || undefined, to: plan?.to || op.spec.params?.to, from: plan?.from || op.spec.params?.from, question: s.question || plan?.question, reason: s.reason, consumers, owners: plan?.floor?.owners, type });
  const acts: [string, string][] = [];
  // home: decide (R17-12: Approve and Reject are offered on the decision page only; every other place links here)
  if (waiting && approves) acts.push([`approve:${key}`, 'Approve']);
  // W9 cold approver m2: Approve already asks for every unknown to be accepted, so Accept the unknowns is offered only
  // where Approve is not (one way to decide one thing), named in the plural when it accepts more than one
  if (waiting && may.has('accept-unknown') && !approves) acts.push([`accept:${key}`, acceptWord((A.accepts ?? []).length)]);
  // R11-16 (RC02): Reject is offered with the decision it answers, never alone to a person who may not approve or accept it
  if (waiting && may.has('reject') && acts.length) acts.push([`hold:${key}`, 'Reject']);
  // a change that is done can be undone: the server plans the rollback (delivery-undo), proposed after the window
  if (st === 'done' && !A.undoneBy && !d2) acts.push([`undo:${key}`, W.rollBack]);
  const from = plan?.from && A.versions?.[plan.from];
  if (dd === 'approved' || dd === 'rejected') { acts.length = 0; }
  return {
    ns, name, title, svc, ver, env: where0, asOf: env.asOf, stageHref: (row?.service || mv?.service) && (A.environment || row?.environment || mv?.environment) ? `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(where0)}` : '', st, status: dd ? `${sendingSaid(({ approved: 'approve', rejected: 'hold', withdrawn: 'withdraw' } as Record<string, string>)[dd])}.` : status, waits: dd ? '' : waits, why: dd ? `${what}: ${sendingSaid(({ approved: 'approve', rejected: 'hold', withdrawn: 'withdraw' } as Record<string, string>)[dd]).replace(/^Y/, 'y')}` : waiting ? `${what} waits for ${mayDecide ? 'your approval' : 'a person to approve it'} to move into ${where0}` : st === 'done' && d2 ? `${svc} ${d2.past.replace(/ of$/, '')} in ${where0}` : st === 'done' ? `${ver || svc} runs in ${where0}` : gone ? `${what} was withdrawn: it stays out of ${where0}` : st === 'failed' ? `${what}: ${(s.outcome || 'failed').toLowerCase()} in ${where0}` : movingSaid, where,
    plan: !waiting ? [] : [...(more.step?.hold ? [more.step.next.replace(/\.$/, '')] : []), raise ? `${svc} promotes into ${where0} with no person once its gates pass` : oneOff ? `${title} runs once ${rule}` : `${what} moves into ${where0} once ${plan?.floor?.owners?.length ? 'a person in every team asked approves' : 'a person approves'}${checks.some((c) => c.accept) ? ', accepting each unknown the gates list' : ''}`, ...(raise && q ? [prose(q)] : []), ...(s.times?.approvalDeadline ? [`If nobody decides by ${localStamp(s.times.approvalDeadline)}, it concludes Expired and nothing changes on the Stage`] : [])],
    impact: raise ? `Future ${where0} promotions of ${svc} run without a person after verification.` : oneOff ? `${title}${target ? ` acts on ${target}` : ''}; no version moves, so its consumers keep calling the version that runs.` : cw.impact,
    facts, checks, whyYou, refusal, acts, deciders: teams, withdraw: may.has('cancel') ? `withdraw:${key}` : '', withdrawn: gone, phase: waiting ? s.phase : s.outcome || 'Running' || '', by: s.actorClass === 'controller' || /:pacto-operator-delivery$/.test(op.spec.actor.user) ? 'pacto' : '', op, ...(waiting && !mayDecide && !raise ? { asked: { teams, line: rule, me: refusal === 'OwnChange' ? op.spec.actor.user : '' } } : {}),
    ...(/\/promote$/.test(type) ? { move: { namespace: ns, name, service: svc, stage, to: plan?.to || s.pointer?.after || op.spec.params?.to, from: plan?.from || s.pointer?.before || op.spec.params?.from, toVersion: ver, fromVersion: from || undefined } } : {}),
    warnings: A.warnings ?? [], ...(waiting && A.signAs && !dd ? { signAs: A.signAs } : {}),
    ...(digest && /\/promote$/.test(type) ? { signsFor: { version: ver, digest } } : {}),
    after: waiting && !d2 ? afterSaid(more.step, where0) : '', change: d2 ? null : changeSaid(op, A.versions, svc, where0, A.base),
  };
}
// handoverOf: a done step hands over to the next one (cold test 4 C2): the waiting decision of the same service and version
// in another environment, in words from the data ("Test is done; prod now needs your approval"). Cold test 15 C3: an approved
// step that is still moving hands over too, so the page after Approve always says what comes next: the next decision when
// one waits, else where it goes next with no action (cold test 16 C3: an action shows only once it can be taken). null when
// nothing comes next.
export function handoverOf(D: Pick<DecisionM, 'st' | 'svc' | 'ver' | 'env' | 'ns' | 'name'> & { where?: readonly Pick<Station, 'name'>[] }, inbox: Pick<DeliveryInbox, 'held'> | null, envOf: (h: Held) => string): { text: string; href: string; env: string; sub: string; label: 'Open the next decision' | '' } | null {
  if ((D.st !== 'done' && D.st !== 'moving') || !D.ver) return null;
  const Env = `${D.env.charAt(0).toUpperCase()}${D.env.slice(1)} ${D.st === 'done' ? 'is done' : `is moving to ${D.ver}`}`;
  const hs = (inbox?.held ?? []).filter((h) => h.service === D.svc && h.toVersion === D.ver && !(h.namespace === D.ns && h.name === D.name));
  const h = hs.find((x) => !x.readOnly) ?? hs[0];
  if (h) return { text: `${Env}; ${envOf(h)} now needs ${h.readOnly ? 'a person\'s approval' : 'your approval'}`, href: decisionHref(h.namespace, h.name), env: envOf(h), sub: h.readOnly ? 'waits for a person to approve' : 'waits for your approval', label: 'Open the next decision' };
  const w = D.where ?? [], i = w.findIndex((s) => s.name === D.env), nx = i >= 0 ? w[i + 1]?.name : '';
  if (D.st !== 'moving' || !nx) return null;
  // cold test 16 C3: nothing can be done in the next environment yet, so no action is offered: the next action appears once
  // it is actionable, and it always reads Open the next decision
  return { text: `${Env}; ${nx} comes next, after its gate`, href: '', env: nx, sub: 'next, after its gate', label: '' };
}
// withHandover: the next environment's box reads the same state as the heading above it (cold test 12 M1: never "next, after
// its gate" under "prod now needs your approval")
export const withHandover = (where: Station[], next: { env: string; sub: string } | null): Station[] =>
  next ? where.map((s) => (s.name === next.env ? { ...s, sub: next.sub, state: next.sub.startsWith('waits') ? 'wait' : s.state } : s)) : where;
// ponytail: History pages of 200 Stages, at most 10 (2000 Stages); a decision past them reads as not found
// gone: the operation as its history entry recorded it, for a cluster that deleted the object once it concluded (a
// withdrawn request's finalizer concludes it Cancelled, then the apiserver deletes it): its decision page still reads it
type Found = { ns: string; name: string; gone?: DeliveryOperation };
async function inHistory(ref: string): Promise<Found | null> {
  // a decision's address names its namespace (prod/payments-reconciler-promote-…, as a To decide row links it): the
  // history names the operation alone, in that namespace
  const k = ref.indexOf('/'), at = k > 0 ? ref.slice(0, k) : '', id = ref.slice(k + 1);
  const seen = new Set<string>();
  for (let offset = 0, i = 0; i < 10; i++) {
    const h = await api.deliveryHistory('', '', { limit: 200, offset }).catch(() => null);
    const sh = h?.histories?.find((x) => (!at || x.namespace === at) && x.entries?.some((e) => e.operation === id));
    const e = sh?.entries?.find((x) => x.operation === id);
    if (sh && e) return { ns: sh.namespace, name: id, gone: { operation: { metadata: { namespace: sh.namespace, name: id }, spec: { type: e.type, stage: sh.stage, actor: { user: e.actor } },
      status: { phase: e.phase || 'Concluded', outcome: e.outcome, reason: e.reason, times: { finished: e.finished }, approvals: e.approvals } }, actions: [], versions: h?.versions } as unknown as DeliveryOperation };
    for (const x of h?.histories ?? []) if (!at || x.namespace === at) seen.add(x.namespace);
    if (!h?.page?.nextOffset) break;
    offset = h.page.nextOffset;
  }
  // the unfiltered history names only each Stage's newest change: an older one (a rollback's promote, an incident's first
  // step) is asked for by name in each namespace the history lists
  for (const ns of seen) {
    const A = await api.deliveryOperation(ns, id).catch(() => null);
    nameRevisions(A?.versions);
    if (A?.operation) return { ns, name: id };
  }
  return null;
}
export function ladderDecision(l: NonNullable<DeliveryInbox['ladder']>, c: DeliveryCaller | null): DecisionM {
  const P = l.proposal ?? []; const names = P.map((r) => r.name).join(', '); const from = P.map((r) => r.source).join('; ');
  const may = !!l.canConfirm && !l.unread;
  return {
    ns: '', name: ladderId(l), title: `Add the ${names} environment`, svc: '', ver: '', env: names, asOf: l.asOf, st: 'waiting',
    status: may ? 'Waiting for you.' : 'Waiting for a person.', why: `proposed from ${from}: confirm it`,
    where: [...new Set(P.map((r) => r.upstream).filter((u): u is string => !!u))].map((u) => ({ name: u, sub: 'it promotes from here', state: 'ok' })).concat(P.map((r) => ({ name: r.name, sub: `proposed from ${r.source}: confirm it`, state: 'unknown' }))),
    plan: [...P.map((r) => `Add ${r.name}${r.upstream ? ` after ${r.upstream}` : ' beside the ladder'}, from ${r.source}`), 'Services can promote into it through the gates its Stages declare'],
    impact: `No service moves now; ${names} becomes an environment that Stages can promote to.`,
    facts: [['Consumers', 'none: nothing promotes until a service opts in'], ...(l.unread ? [['Ladder records', `read in part: ${l.unread}`] as [string, string]] : []), signerOf(c)],
    whyYou: may ? 'You may approve the installation ladder; the apiserver checks the signed confirmation when it is applied.' : l.unread ? `Nothing can be confirmed until the ladder records are read: ${l.unread}.` : 'The apiserver does not allow you to approve the installation ladder.',
    refusal: '', acts: may ? [[`ladder:${l.proposalDigest}`, 'Approve']] : [], withdraw: '', withdrawn: false, op: null,
    code: { title: `Ladder proposal ${names}`, ref: `environmentladder/${l.proposalDigest}`, cmd: l.command, mcp: 'pacto_delivery_inbox', files: [{ name: 'ladder-proposal.yaml', kind: 'Ladder proposal', text: toYaml({ proposal: P, proposalDigest: l.proposalDigest, asOf: l.asOf, completeness: l.completeness }).trimStart(), nodiff: true }] },
    cmd: 'pacto delivery inbox',
  };
}
export async function readDecision(id: string): Promise<DecisionM | null> {
  const { model, inbox, env: env0 } = await readModel();
  let env = env0;
  if (id.startsWith('ladder-')) { const l = inbox?.ladder; if (!l?.proposal?.length || ladderId(l) !== id) return null; await readCaller(); return ladderDecision(l, callerNow()); }
  // a concluded change leaves the inbox and the map: the namespace it was last read in, else the History page that lists it
  let at: Found | null = locate(id, env, inbox) ?? (nsOf.has(id) ? { ns: nsOf.get(id)!, name: id } : await inHistory(id));
  if (!at) return null;
  let A = await api.deliveryOperation(at.ns, at.name).catch((e: { status?: number }) => { if (e.status === 404) return null; throw e; });
  nameRevisions(A?.versions);
  // deleted once it concluded: its history entry is its record (a request withdrawn on a cluster)
  if (!A?.operation && !at.gone) at = await inHistory(id);
  if (!A?.operation) A = at?.gone ?? null;
  if (!at) return null;
  if (!A?.operation) return null;
  // cold test 16 M6 (15 C8): every read the page needs once it has the operation runs at once, never one after another
  const item = inbox?.held?.find((x) => x.namespace === at.ns && x.name === at.name) ?? null;
  const op = A.operation, st0 = op.spec.stage, mine = (r: { namespace?: string; stage?: string }) => r.namespace === at.ns && r.stage === st0;
  const svc0 = item?.service || env.environments?.find(mine)?.service || env.moving?.find((m) => m.namespace === at.ns && m.name === at.name)?.service || st0 || '';
  const sp = op.status, to = sp.plan?.to || sp.pointer?.after || op.spec.params?.to;
  const [blame, trust, , own, step, refused, pre, waits] = await Promise.all([
    (st0 ? api.deliveryBlame(at.ns, st0) : Promise.resolve(null)).catch(() => null),
    cached('dlv:trust', () => api.deliveryTrust({ limit: 1 })).catch(() => null),
    readCaller(),
    // the change's own Stage row, for its error budget: the first page of environments may not hold it
    env.environments?.find(mine) ?? (st0 ? api.deliveryEnvironments({ service: item?.service || st0, environment: A.environment || undefined }).then((x) => x?.environments?.find(mine), () => undefined) : Promise.resolve(undefined)),
    readStepOf(at.ns, at.name).catch(() => null),
    refusedOn(op, svc0),
    // cold test 15 C1: a delivered change says what it still needs outside Pacto beside "verified", from the one rule
    is('operation.outcome', sp.outcome, 'done') ? prereqsAt(svc0, to, [A.environment || env.environments?.find(mine)?.environment || at.ns], true).catch(() => []) : Promise.resolve([]),
    // cold test 17 C2: what it created that has not reported Ready there yet, so "verified" waits for it
    is('operation.outcome', sp.outcome, 'done') && /\/(promote|override)$/.test(op.spec.type ?? '') ? waitingIn(svc0, A.environment || env.environments?.find(mine)?.environment || '').catch(() => []) : Promise.resolve([]),
  ]);
  if (own && !env.environments?.some(mine)) env = { ...env, environments: [...(env.environments ?? []), own] };
  const D = decisionOf(A, model, env, blame, { caller: callerNow(), trust, item, step });
  const next = D && handoverOf(D, inbox, envOfHeld);
  const open = D?.st === 'done' ? openSaid(pre) : '';
  const status = D?.st === 'done' ? deliveredStatus(D.status, waitingSaid(waits)) : D?.status ?? '';
  return D && { ...D, status: open ? status.replace(/\.$/, `, ${open}.`) : status, refused, next, where: withHandover(D.where, next) };
}
// cold test 17 C2: a done delivery reads "verified" only once everything it creates reports ready; until then its status
// says what it waits on in place of the verification word ("Done: … moved into prod, delivered, waiting for postgresql to
// report (no report yet).")
// cold test 18 R18-26b: "Done" never sits beside "waiting": until everything reports, the line starts "Delivered" and says
// what it waits on ("Delivered at 13:09: … moved into prod; waiting for cache to report (no report yet).")
export function deliveredStatus(status: string, waiting: string): string {
  return waiting ? status.replace(/^Done\b/, 'Delivered').replace(/(, (verified|unverified))?\.$/i, `; ${waiting.replace(/^delivered, /, '')}.`) : status;
}
// The running artifact's lifecycle on one Stage in words: when it arrived, whether it verified here, its newest re-check,
// whether it was offered downstream and whether it is signed. An answer Pacto could not read stays out.
export function lifeOf(L: DeliveryLifecycle | null, ns: string, stage: string): string {
  const st = L?.stages?.find((x) => x.namespace === ns && x.stage === stage);
  if (!L || !st) return '';
  const arrived = st.events?.find((e) => e.role === 'arrived');
  const at = (t?: string) => localStamp(t);
  const out = [arrived ? `arrived ${at(arrived.finished || arrived.applied || arrived.since)}` : '', st.verified ? `verification ${st.verified.toLowerCase()}` : '', st.lastCheck ? 're-checked since' : '', st.offered ? 'offered downstream' : '', L.signature ? L.signature : ''].filter(Boolean);
  return `${L.version || REV_UNNAMED}: ${out.join(', ')}${st.completeness && st.completeness !== 'complete' ? ' (Pacto read only part of its history)' : ''}`;
}
// The Stage's served evaluation (pkg/facts step.evaluation and stage.targets, object <service>/<environment>): whether a
// Stage delivers the environment, its tone and the target that sets it, the freeze and its reason, the pause, the versions
// it runs and each target's tone and why, all computed by the server; stageOf only words them.
type Served = Fact | null | undefined;
const evalOf = (f: Served) => { const r = f?.state === 'known' ? f.rows[0] : undefined; if (!r) return null; const v = new URLSearchParams(r); return { found: v.get('found') === 'true', tone: v.get('tone') || 'unknown', bad: v.get('bad') ?? '', frozen: v.get('frozen') === 'true', running: v.get('running') }; };
// null when Pacto cannot tell the Stage's targets (the read failed or is unknown): never no target
const targetRows = (f: Served) => (f?.state === 'known' ? f.rows : null)?.map((r) => Object.fromEntries(new URLSearchParams(r)) as Record<'ns' | 'stage' | 'cluster' | 'tone' | 'why' | 'state' | 'version' | 'level', string>);
// more.status: the served resolved record of this environment (pkg/facts status.perEnv), the one every view words;
// more.ev and more.tg: its served evaluation and targets
export function stageOf(svc: string, envName: string, env: Env, H: DeliveryHistory | null, more: { life?: DeliveryLifecycle | null; progress?: DeliveryProgress | null; status?: Resolved | null; ev?: Served; tg?: Served } = {}): StageM {
  const rows = (env.environments ?? []).filter((r) => r.service === svc && r.environment === envName);
  const ev = evalOf(more.ev);
  // what runs here: step.evaluation's running, which the server takes from the steps, else from the read status.perEnv
  // names (R17-02); absent is unknown, drawn as such, never a second fact picked here
  const running = ev?.running ?? null;
  const targets = targetRows(more.tg)?.map((r): StageTarget => {
    const i = LEVELS.indexOf(r.level ?? '');
    return { label: `${r.cluster || r.ns} · ${r.stage}`, sub: r.why || (more.status ? statusSaid(more.status, r.version || '') : `${r.version || 'a version Pacto cannot name'}: its status is still read`), tone: r.tone, ns: r.ns, stage: r.stage, level: i >= 0 ? r.level : '' };
  }) ?? null;
  const bad = ev?.bad ? targets?.find((t) => `${t.ns}/${t.stage}` === ev.bad) : undefined;
  const found = !!ev?.found;
  const up = rows.find((r) => r.upstream)?.upstream;
  const from = !up ? null : up.kind === 'stage' && up.environment ? { label: up.environment, sub: `the Stage ${up.namespace}/${up.stage}`, href: `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(up.environment)}` } : { label: 'artifact feed', sub: up.repository || 'its source repository' };
  const hist: Promo[] = [];
  for (const sh of H?.histories ?? []) for (const e of sh.entries ?? []) {
    if (e.type && !/promote|rollback|override/.test(e.type)) continue;
    hist.push({ op: e.operation || '', ver: (e.to && H?.versions?.[e.to]) || (e.to ? REV_UNNAMED : ''), rollback: /rollback/.test(e.type || ''), outcome: outcomeOf(e), by: e.actorClass === 'controller' ? 'automatic' : e.actor || 'unknown', date: (e.finished || e.applied || e.since || '').slice(0, 10) });
  }
  hist.sort((a, b) => b.date.localeCompare(a.date));
  return {
    svc, env: envName, asOf: env.asOf, completeness: env.completeness, running, found, frozen: found ? !!ev?.frozen : null,
    life: rows[0] ? lifeOf(more.life ?? null, rows[0].namespace, rows[0].stage) : '', progress: more.progress?.summary || '',
    tone: ev?.tone ?? 'unknown', from, targets, hist, status: more.status ?? null,
    values: rows[0]?.applier?.values ?? '', pointer: rows[0]?.pointer ?? '',
    code: rows.length ? { title: `${svc} → ${envName}`, ref: `stage/${svc}/${envName}`, digest: digestOf(rows[0].contractRef || rows[0].revision), cmd: `pacto delivery status --service ${svc}`, mcp: 'pacto_delivery_environments', files: rows.map((r) => stageFile(svc, r)) } : null,
    headline: !found ? `Pacto sees no Stage of ${svc} in ${envName}: unknown, not absent.` : bad ? `${bad.label}: ${bad.sub}` : `Running ${running ?? 'a version Pacto cannot name'}, verified in every placed target`,
  };
}
export async function readStage(svc: string, envName: string): Promise<StageM> {
  const env = await readEnvironments({ service: svc });
  const rows = (env.environments ?? []).filter((r) => r.service === svc && r.environment === envName);
  const r0 = rows[0], ver = r0?.version;
  const at = { object: `${svc}/${envName}` };
  const [ev, tg] = await Promise.all([factNow('step.evaluation', at), factNow('stage.targets', at)]);
  const [H, life, progress, st] = r0 ? await Promise.all([
    ask('deliveryHistory', r0.namespace, r0.stage).catch(() => null),
    ver ? api.deliveryLifecycle({ service: svc, version: ver }).catch(() => null) : null,
    api.deliveryProgress(r0.namespace, r0.stage).catch(() => null),
    // the resolved status record of this version here: the server's (pkg/facts status.perEnv), never assembled here
    factNow('status.perEnv', { object: ver ? `${svc}@${ver}` : svc }),
  ]) : [null, null, null, null];
  const budget = rows.find((r) => r.errorBudget)?.errorBudget;
  return { ...stageOf(svc, envName, env, H, { life, progress, status: servedStatus(st, envName), ev, tg }), ...(budget ? { budget: budgetText(budget) } : {}) };
}

// W9 cold approver B1: the gates the step judges only once the version runs (each gate's after, served by the one rule
// delivery.StepGateAfterRelease: the contract check, verification, soak), said beside a decision so an Approve never reads
// as skipping a check that has not run: '' when the step judges none after release or every one is listed on the way in
export const afterSaid = (s: StepEvaluation | null | undefined, env: string): string => {
  const names = (s?.gates ?? []).filter((g) => g.after && !g.in).map((g) => (g.name ? gateLabel(g.name) : gateName(g.type)));
  if (!names.length) return '';
  const list = names.length === 1 ? names[0] : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
  return `Checked once it runs in ${env}: ${list}. Approving does not skip ${names.length === 1 ? 'it' : 'them'}: if one fails, Pacto marks the change failed`;
};

// W9 cold approver M5: what a promote changes, in the promoter's own diff words (the plan's pacto.diff verdict), and where
// to compare it: "payments-webhooks 1.7.0 → 1.8.0: Non-breaking: 1 contract change" with the change page that reads who
// breaks, or that nothing Pacto reads runs there to compare it with. versions: the operation's served digest names. null
// for an operation that moves no version
// W9 cold approver M2, M3, M1: the version a promote is compared with is the served base (changeBase: what the plan
// replaces, else what Pacto reads running there, else the last promotion the Audit log records), and the compare link is
// offered only when the catalog holds both versions; otherwise the sentence says why Pacto cannot show what it changes
type Base = DeliveryOperation['base'];
export const runningSaid = (b: Base): string => (!b ? '' : b.source === 'running' ? b.version : b.source === 'recorded' ? `nothing Pacto reads; the Audit log last records ${b.version} promoted here, ${localStamp(b.at)}` : '');
export const acceptWord = (n: number) => (n > 1 ? 'Accept the unknowns' : 'Accept the unknown');
export function changeSaid(op: DeliveryOperation['operation'] | null | undefined, versions: Record<string, string> | null | undefined, svc: string, env: string, base?: Base): { said: string; href: string } | null {
  if (!op || !/\/promote$/.test(op.spec.type)) return null;
  const plan = op.status.plan;
  const to = plan?.toVersion || (plan?.to && versions?.[plan.to]) || '';
  if (!to) return null;
  const from = base?.version ?? '';
  if (!from || from === to) return { said: `${svc} ${to} would be the first version Pacto reads running in ${env}, so there is no running version to compare it with: the impact check judges it against who calls it instead`, href: '' };
  // the promoter's diff words only when they compare the same two versions (a plan that replaces nothing says first version)
  const diff = base?.source === 'plan' ? ((plan?.verdicts ?? []).find((v) => v.gate === 'pacto.diff')?.message ?? '').replace(/sha256:[0-9a-f]{6,}…?/g, to) : '';
  const how = base?.source === 'running' ? `: ${from} runs in ${env} now` : base?.source === 'recorded' ? `: Pacto reads nothing running in ${env}, so this compares with ${from}, the last version the Audit log records as promoted there (${localStamp(base.at)})` : diff ? `: ${diff}` : '';
  const missing = base?.comparable ? '' : `. Pacto cannot show what it changes yet: the contract catalog holds no contract of ${base?.missing || to}, so the versions cannot be compared until it is published there`;
  return { said: `${svc} ${from} → ${to}${how}${missing}`, href: base?.comparable ? compareHref(svc, from, to) : '' };
}
