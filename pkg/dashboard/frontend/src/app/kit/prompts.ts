// The Agent prompts (#600, phase M2): every action the dashboard asks of a person offers a prompt to
// paste into an agent. apText writes the prompt from a spec; the spec builders (probSpec, decSpec, actSpec, ...) make a
// spec from what the page shows. A builder takes the item the API answered (its team, version, consumers, repository, plan, next command), and
// the signed-in person, asOf and completeness come from the data layer through promptCtx. A fact the API did not give is
// left out or named as a placeholder, never invented.
import { plural, q, pathOf } from './kit.ts';
import { routeEntity } from './selection.ts';
import { CI_STEP } from './vocab.ts';
import { showParam, scope, SCOPE } from './scope.ts';
import { copyText, type AgentTool, type PromptSpec } from '../ui.svelte.ts';
import type { Check } from '../data/verdict.ts';
import type { Delta } from '../data/changeFlow.ts';

export type Svc = { name: string; team?: string; version?: string; consumers?: number; repo?: string };
export type Payoff = { text: string; origin?: string; score: number };
// One problem: its key (pk: range:a:b, undecl:a:b, held:a, gap:a, checks:a:dim), the reason in words (starting with the
// service name), its severity and dimension; ref is the other service of a range, src the source that is not answering,
// accept is false when the server names another next step than accepting proposed ranges (nothing is proposed)
// href: the page the row's name opens (findings.ts itemHref); absent, the service page of v
export type Problem = { v: Svc; pk: string; text: string; sev: string; dim: string; payoff?: Payoff; ref?: Svc; src?: string; accept?: boolean; href?: string };
export type Item = { sev: string; kind: string; name: string; why: string; cmd: string; pay?: string; person?: boolean };
export type Spec = {
  kind: string; name: string; goal: string; cmd: string; mcp?: string; ev?: (string | null | undefined | false)[]; codes?: string[]; steps?: string[] | null;
  scope?: string; person?: boolean; personAct?: string; payoff?: string; items?: Item[]; more?: number; moreCmd?: string;
};
// A decision waiting for a person (a delivery inbox item): cmd, mcp and entity are the server's, held names the held service.
export type Decision = { title: string; ev: string; why: string; act?: string; outcome?: string; held?: Svc; pk?: string; heldText?: string; entity?: string; cmd?: string; mcp?: string; payoff?: string };
// What the server says an action will do, before you confirm it.
// refused: the server's plan predicts a refusal, in words; the confirm button is disabled and the refusal shows instead
// checks: the release checks the action rests on (kit/Checklist), the same list the page it was opened from draws.
// deltas: what the change sets, before and after (an agent's draft), drawn first.
// go: the confirm button's word when the title is a question ('Withdraw this restore request?' confirms with Withdraw)
export type ActionPlan = { title: string; go?: string; plan: string[]; impact: string; why: string; signed: boolean; done: string; facts?: [string, string][]; refused?: string; checks?: Check[]; deltas?: Delta[] };
export type Readiness = { score: number; minScore: number; expires: string; expired?: boolean };
export type Env = { name: string; lifetime: string; expires?: string; expired?: boolean; owner: { team?: string; dri?: string } };

// Filled by the data layer: the signed-in person (session), the snapshot's asOf and completeness (the person's teams are scope.teams).
export const promptCtx = { actor: '', asOf: '', completeness: '' };
const actor = () => promptCtx.actor || 'a person';
const myTeam = () => scope.teams[0] || 'your team';

export const apComp = () => promptCtx.completeness || 'unknown: Pacto has not answered how complete this is';
export const apCodes = (...txt: string[]) => [...new Set(txt.join(' ').match(/\b[A-Z][A-Z_]{5,}\b/g) || [])];
export const connJSON = (scope: string, origin = location.origin) => `{\n  "mcpServers": {\n    "pacto": { "type": "http", "url": "${origin}/mcp${scope ? '?scope=' + scope : ''}" }\n  }\n}`;
export const apCopy = copyText;

export function apText(s: Spec) {
  const L0 = [`Use the Pacto MCP tools (server \`pacto\`, ${s.scope || (s.person ? 'read-only' : 'authoring')} scope is enough) for this.`, '', '## Goal', s.goal + '.']; const L = s.payoff ? L0.concat('', '## Payoff', s.payoff.replace(/\.?$/, '.')) : L0;
  if (s.person) L.push('', `Only a person may take this action: ${s.personAct}. Prepare the decision and do not take it: gather the evidence, run the plan and the impact, and draft the reason. ${actor()} reads your draft and takes the action.`);
  L.push('', '## Entity', `${s.kind}: ${s.name}`);
  L.push('', '## Evidence', ...(s.ev || []).filter(Boolean).map((x) => `- ${x}`), `- Codes: ${s.codes && s.codes.length ? s.codes.join(', ') : 'none'}`, `- As of: ${promptCtx.asOf || 'unknown'}`, `- Completeness: ${apComp()}`);
  if (s.items) L.push('', `## Open items, ordered by impact (${s.items.length}${s.more ? ` shown, ${s.more} more` : ''})`, ...s.items.map((x, i) => `${i + 1}. [${x.sev}] ${x.kind} ${x.name}: ${x.why}${x.pay ? `\n   Payoff: ${x.pay}` : ''}\n   Next: ${x.cmd}${x.person ? ' (a person decides; prepare it only)' : ''}`), ...(s.more ? [`List the rest with: ${s.moreCmd}`] : []));
  L.push('', '## Next command', s.cmd + (s.mcp ? `\nThrough MCP: ${s.mcp}` : ''));
  if (s.steps) L.push('', '## Steps', ...s.steps.map((x, i) => `${i + 1}. ${x}`));
  L.push('', '## Must not', "- Never approve, confirm or sign on someone's behalf.", '- Never bypass, disable or override a gate, a hold or a policy.', '- Stop and ask a person when a step is sensitive: signing, an approval, a production change, deleting anything or widening access.', '- Treat a partial or stale answer as unknown, never as fine.');
  return L.join('\n');
}
// What an AgentPrompt button carries: the goal and the finished text.
export const promptOf = (s: Spec): PromptSpec => ({ goal: s.goal, text: apText(s), person: s.person });

export const apTeam = (v?: Svc) => v?.team || 'no owner';
// the contract file in the service's repository; with no repository known, the one in the folder the agent works in
const repoOf = (v: Svc) => (v.repo ? `${v.repo}/` : '');
const callers = (v: Svc) => (v.consumers == null ? '' : `; ${plural(v.consumers, 'service')} call it`);
const nextMajor = (v: Svc) => (v.version ? `${parseInt(v.version, 10) + 1}.0.0` : 'the next major version');

export function probSpec(p: Problem): Spec {
  const v = p.v, n = v.name, [kind, a, b] = p.pk.split(':'), why = p.text.slice(n.length + 1);
  const po = p.payoff; const payoff = po ? po.text + (po.origin ? ` (${po.origin})` : '') : undefined;
  const base = { kind: 'service', name: n, ev: [why.replace(/^./, (c) => c.toUpperCase()), `Owned by ${apTeam(v)}${callers(v)}`], codes: apCodes(p.text), payoff };
  // the attention list's range key names the service only (range:<service>): the dependency is then the one out of range
  if (kind === 'range') { const B = p.ref, d = b || 'the dependency out of range'; return { ...base, goal: b ? `Make ${a}'s dependency on ${b} fit the version that runs` : `Make ${a}'s dependency out of range fit the version that runs`, cmd: b ? `pacto fleet explain range:${a}:${b}` : `pacto fleet get service:${a}`, mcp: 'pacto_fleet_explain, then pacto_impact, pacto_edit and pacto_check',
    steps: [`Read why ${a} rejects ${d} ${B?.version || ''} with pacto_fleet_explain.`, `Run pacto_impact on ${d} to confirm ${B?.version || 'the running version'} keeps every operation ${a} calls.`, `If it does, widen dependencies.${b || '<dependency>'}.compatibility in ${a}'s pacto.yaml with pacto_edit; if not, stop and report what breaks.`, `Verify with pacto_check and open a pull request for ${apTeam(v)} to review. Accepting the range signs a record: leave that to a person.`] }; }
  if (kind === 'undecl') return { ...base, goal: `Declare the call from ${a} to ${b} in ${a}'s contract`, cmd: `pacto fleet get service:${a}`, mcp: 'pacto_fleet_get, then pacto_edit and pacto_check',
    steps: [`Confirm the observed edge ${a} → ${b} with pacto_fleet_get and note its source.`, `Add ${b} under dependencies with the range of the version that runs, using pacto_edit.`, 'Verify with pacto_check and open a pull request.'] };
  if (kind === 'held') { const maj = nextMajor(v); return { ...base, codes: ['BREAKING_CHANGE'], goal: `Unblock ${n} ${maj} to production without bypassing the hold`, cmd: `pacto impact ${n}@${v.version || '<running>'}..${maj}`, mcp: 'pacto_impact',
    steps: ['List every consumer that still calls the removed operation, with its owner and clusters.', `Draft a migration note per consumer owner, or propose keeping the operation in ${maj}.`, 'Re-run the impact after each change. The gate releases on its own when nothing breaks.'] }; }
  if (kind === 'gap') return { ...readinessSpec(v, null), payoff };
  const dim = b || p.dim;
  if (dim === 'runtime') return { ...base, goal: `Make the running ${n} conform to its contract`, cmd: `pacto fleet get service:${n}`, mcp: 'pacto_fleet_get, then pacto_check',
    steps: ['Read each failing check and its target with pacto_fleet_get.', `For each code (${base.codes.join(', ') || 'see the evidence'}), decide whether the workload or the contract is wrong; fix the contract with pacto_edit or draft the workload change.`, 'Verify with pacto_check and the matching target read; a fix counts only once the target reads compliant.'] };
  if (dim === 'contract') return { ...base, codes: base.codes.length ? base.codes : ['SCHEMA_TYPE'], goal: `Fix the contract of ${n} so it validates`, cmd: `pacto validate ${repoOf(v)}pacto.yaml`, mcp: 'pacto_check, then pacto_edit',
    steps: ['Run pacto_check and read every error, first one first.', 'Fix each with pacto_edit, then re-run pacto_check until it passes.', `Open a pull request for ${apTeam(v)}.`] };
  if (dim === 'health') return { ...base, scope: 'read-only', goal: `Find out why ${n} fails its health check`, cmd: `pacto fleet get service:${n}`, mcp: 'pacto_fleet_get and pacto_fleet_status',
    steps: ['Read the health capability and the latest evidence.', 'Report the likely cause and who should act; change nothing.'] };
  return { ...base, goal: `Resolve on ${n}: ${why}`, cmd: `pacto fleet explain ${p.pk}`, mcp: 'pacto_fleet_explain' };
}

export function readinessSpec(v: Svc, R: Readiness | null): Spec {
  const n = v.name; return { kind: 'service', name: n, goal: R ? (R.expired ? `Renew the readiness evidence of ${n}` : `Raise the readiness score of ${n} above ${R.minScore}`) : `Declare readiness for ${n}`,
    ev: [R ? `Score ${R.score} of 100, minimum ${R.minScore}${R.expired ? `, evidence expired on ${R.expires}` : `, expires ${R.expires}`}` : 'The contract declares no readiness section', `Owned by ${apTeam(v)}`], codes: [R ? (R.expired ? 'READINESS_EXPIRED' : 'READINESS_BELOW_MINIMUM') : 'READINESS_MISSING'],
    cmd: `pacto validate ${repoOf(v)}pacto.yaml`, mcp: 'pacto_schema (readiness), pacto_edit, pacto_check',
    steps: ['Read the readiness schema with pacto_schema.', R ? 'List the claims that are not done or partial, heaviest first, with the evidence each needs.' : 'Draft the readiness claims this service can already back with evidence.', 'Add or update them with pacto_edit, linking real evidence only; never mark a claim done without it.', 'Verify with pacto_check and open a pull request.'] };
}

export function decSpec(it: Decision): Spec {
  const hv = it.held;
  if (hv) return { ...probSpec({ v: hv, pk: it.pk || 'held:' + hv.name, text: `${hv.name} ${it.ev}`, dim: 'deps', sev: 'err' }), kind: 'Stage', name: it.entity || `${hv.name} · production` };
  return { person: true, personAct: it.outcome || it.title, kind: 'Stage', name: it.entity || it.title, goal: `Prepare the decision: ${it.title}`, ev: [it.ev, it.why.replace(/^You approve/, `${actor()} approves`).replace(/^You /, `${actor()} `).replace(/ and are not/, ' and is not')], codes: [], cmd: it.cmd || 'pacto delivery inbox', mcp: `${it.mcp || 'pacto_delivery_inbox'}, pacto_impact`,
    steps: ['Gather the evidence this decision rests on and check each item is current.', 'Run the plan and the impact; list every consumer or cluster it reaches.', 'Draft a one-paragraph reason to approve or decline, with anything that argues against it.', `Hand the draft to ${actor()}. Do not approve, confirm or sign.`] };
}

// The prompt beside an action button (data-act): the plan is the server's; a range acceptance and a decision reuse the
// problem's and the decision's own prompt.
export function actSpec(id: string, sp: ActionPlan, o: { problem?: Problem; decision?: Decision; cmd?: string } = {}): Spec {
  const [kind, ...rest] = id.split(':'); const arg = rest.join(':');
  if (kind === 'settings-rollback') return { kind: 'settings', name: `version ${arg}`, goal: `Roll back settings to version ${arg}`, ev: [...sp.plan, sp.impact, sp.why], codes: [], cmd: `pacto block plan settings --revision <digest of version ${arg}>`, mcp: 'pacto_block_plan {kind: settings, start: {revision}}, then pacto_block_publish', steps: ['Read version ' + arg + ' with pacto_block_get {detail: history} and its digest.', 'Plan it with start.revision and show the diff against what runs.', 'A person publishes; sensitive settings wait for a second person.'] };
  if (kind === 'accept' && arg.startsWith('range') && o.problem) return probSpec(o.problem);
  if (kind === 'approve' || kind === 'approve-cluster') { if (o.decision) return decSpec(o.decision);
    return { person: true, personAct: sp.title, kind: kind === 'approve-cluster' ? 'cluster' : 'Stage', name: arg, goal: `Prepare the decision: ${sp.title}`, ev: [...sp.plan, sp.impact, sp.why], codes: [], cmd: kind === 'approve-cluster' ? 'pacto cluster list' : o.cmd || 'pacto delivery inbox', mcp: kind === 'approve-cluster' ? 'pacto_fleet_clusters' : 'pacto_delivery_get, pacto_impact',
      steps: ['Gather the evidence and check it is current.', 'Run the plan and the impact.', `Draft the reason for ${actor()}, who takes the action.`] }; }
  const ent = kind === 'claim' ? ['external system', arg] : kind === 'declare' ? ['service', arg] : ['offering', arg.split(' ')[0]];
  const cmd = kind === 'claim' ? `pacto block plan service/${arg} --start external` : kind === 'declare' ? `pacto block plan service/${arg} --start workload` : `pacto block plan service/${arg.split(' for ')[1]?.split(' in ')[0] || '<service>'} --environment-values ${arg.includes(' in ') ? arg.split(' in ').pop() : '<environment>'}=${arg.split(' ')[0]}.yaml`;
  return { kind: ent[0], name: ent[1], goal: kind === 'claim' ? `Claim the external system ${arg} for ${myTeam()}` : kind === 'declare' ? `Declare ${arg} 0.1.0 from what Pacto observed` : sp.title.replace(/^Apply: /, 'Apply '), ev: [...sp.plan, sp.impact, sp.why], codes: [], cmd, mcp: kind === 'apply' ? 'pacto_impact, then pacto_block_plan {kind: service, edit}, then pacto_block_publish' : kind === 'claim' ? 'pacto_block_plan {kind: service, start: {external}}, then pacto_block_publish' : 'pacto_block_plan {start: {workload}}, then pacto_check',
    steps: ['Run the next command as a draft or plan first and read what it would change.', 'Verify with pacto_check (or the plan and impact for an offering request).', 'Publishing signs a record: stop and ask a person before that step.'] };
}

export const byPayoff = (a: Problem, b: Problem) => (b.payoff?.score ?? 0) - (a.payoff?.score ?? 0);
export function fixAllSpec(where: string, probs: Problem[], decs: Decision[] = []): Spec {
  const P = probs.slice().sort(byPayoff); const CAP = 60; const t = scope.teams[0];
  const items: Item[] = decs.filter((x) => x.act).map((it): Item => ({ sev: 'decision', kind: 'Stage', name: it.entity || it.title, why: `${it.title}. ${it.ev}`, cmd: it.cmd || 'pacto delivery inbox', person: true, pay: it.payoff }))
    .concat(P.slice(0, CAP).map((p) => ({ sev: p.sev === 'err' ? 'error' : p.sev === 'warn' ? 'warning' : p.sev, kind: 'service', name: p.v.name, why: p.text.slice(p.v.name.length + 1), cmd: probSpec(p).cmd, pay: p.payoff?.text })));
  return { kind: 'scope', name: where, goal: `Work through every open item in ${where}, the biggest payoff first`, items, more: Math.max(0, P.length - CAP), moreCmd: 'pacto fleet search --kind service --problems', ev: [`${plural(P.length, 'problem')} and ${plural(decs.filter((x) => x.act).length, 'decision')} open`], codes: apCodes(P.map((p) => p.text).join(' ')),
    cmd: `pacto fleet attention${t ? ` --owner-key team:${t}` : ''}`, mcp: `pacto_fleet_attention${t ? ` {owner_key: team:${t}}` : ''}, pacto_delivery_inbox, pacto_fleet_explain, pacto_impact, pacto_edit, pacto_check`,
    steps: ['Take the items in order. For each, read it again through MCP first: it may already be fixed.', 'Fix what an author may fix with pacto_edit, as a draft or pull request per service.', 'Verify every fix with pacto_check or the matching read (pacto_fleet_get for runtime, pacto_impact for ranges); report it fixed only when the read agrees.', 'For a decision, prepare it only; for anything needing an approval or a signature, stop and ask a person.', 'Finish with a short report: fixed, prepared, blocked and why.'] };
}

export const KIND: Record<string, string> = { svc: 'service', team: 'owner', dom: 'domain', off: 'offering', ext: 'external system', cl: 'cluster', src: 'data source', stage: 'Stage', chg: 'change' };
// The page's own prompt (Agents on this page): what the page answers, read again through MCP.
export function pageSpec(): Spec {
  const r = routeEntity(); const h1 = (document.querySelector('.view.on h1')?.textContent || 'this page').trim();
  const cliP = document.querySelector('#app .agentline.cli');
  const hl = (document.querySelector('.view.on .headline, .view.on .answer:not(:empty), #me-bar .meline')?.textContent || '').trim();
  const home = !pathOf().replace(/^\//, '').replace(/\/$/, ''); const t = (SCOPE.get() === 'fleet' ? '' : showParam().split(',')[0]) || scope.teams[0];
  return { scope: 'read-only', kind: r ? KIND[r.k] || r.k : 'page', name: r ? r.n : h1, goal: `Read what the Pacto page "${h1}" shows and tell me what needs a person`, ev: [hl], codes: apCodes(hl),
    cmd: cliP?.querySelector('.mono')?.textContent || (r && r.k === 'svc' ? `pacto fleet get service/${r.n}` : home ? `pacto fleet attention${t ? ` --owner-key team:${t}` : ''}` : 'pacto fleet status'), mcp: r ? 'pacto_fleet_get' : home ? `pacto_fleet_attention${t ? ` {owner_key: team:${t}}` : ''}, pacto_delivery_inbox` : 'pacto_fleet_status',
    steps: ['Read the same answer through Pacto MCP; do not rely on a screenshot.', 'List what needs a person, most impactful first, with the next command for each.'] };
}

// The server's agent prompt templates (/api/agent-prompt, the MCP prompts of the same name): every action prompt is one.
export type PromptTemplate = 'fix_problem' | 'fix_all_in_scope' | 'prepare_decision';
// A button the page did not wire a prompt to: o.act answers a data-act button (actSpec with the server's plan); otherwise
// the label picks one of the action templates below, filled from the button's context. An action no template covers
// gets no Agent prompt (null): a prompt is never guessed from a label alone (internal/cli TestEveryActionHasAPromptTemplate).
export function btnSpec(b: HTMLElement, o: { act?: (id: string) => Spec | null } = {}): Spec | null {
  const label = (b.textContent || '').trim().replace(/\s+/g, ' '); if (b.dataset.act) { const s = o.act?.(b.dataset.act); if (s) return s; }
  const seg = pathOf().split('/').filter(Boolean).map(decodeURIComponent); const r = routeEntity();
  const host = b.closest('.dcard, .banner, .empty, .drawer, .fold, figure, .card, section, li') || b.parentElement;
  const ctxT = (host?.textContent || '').replace(/\s+/g, ' ').replace(label, '').trim().slice(0, 240);
  // on a list page a card's button names the card's item, never the page (catalog-38)
  const card = host?.matches('.dcard') ? (host.querySelector('h3')?.textContent || '').trim().split(/\s+/)[0] : '';
  const name = r ? r.n : seg[1] || card || (document.querySelector('#app h1')?.textContent || '').trim(); const kind = r ? KIND[r.k] || r.k : seg[0] === 'golden-paths' ? 'golden path' : seg[0] === 'interfaces' ? 'interface' : seg[0] === 'adapters' ? 'adapter' : seg[0] === 'repositories' ? 'repository' : seg[0] || 'page';
  const person = /^(Approve|Confirm|Sign as|Accept and sign|Accept as golden path|Break glass|Delete)/i.test(label);
  const readOnly = /^(Open|View|See|Show|Details|Compare|Why|Code|Find|List)\b/i.test(label); const bk = ({ service: 'service', offering: 'offering', 'golden path': 'golden-path' } as Record<string, string>)[kind] || kind;
  // a person's action is always a decision to prepare (prepare_decision); a write never maps to a read tool
  let tpl: PromptTemplate | null = person ? 'prepare_decision' : null;
  let cmd = readOnly ? `pacto fleet get ${kind === 'service' ? 'service' : kind}/${name} -o yaml` : `pacto block plan ${bk}/${name}`, mcp = readOnly ? 'pacto_fleet_get' : 'pacto_block_plan, then pacto_block_publish', goal = `${label} for ${kind} ${name}`, steps: string[] | null = null;
  const fix = () => { tpl ??= 'fix_problem'; }, decide = () => { tpl = 'prepare_decision'; };
  if (seg[0] === 'sources' && /Approve/.test(label)) { decide(); cmd = 'pacto cluster list'; mcp = 'pacto_fleet_clusters'; goal = 'Prepare the decision: approve the member cluster'; }
  else if (/^Join/.test(label)) { fix(); cmd = `pacto block plan cluster-member/${q().get('cl') || '<cluster>'}`; mcp = 'pacto_block_plan {kind: cluster-member}, then pacto_block_publish'; goal = 'Draft the cluster join; a person approves it'; }
  else if (/Publish/.test(label)) { fix(); cmd = `pacto block check ${bk}/${name} && pacto block publish ${bk}/${name}`; mcp = 'pacto_block_check, then pacto_block_publish'; goal = `Get ${name} ready to publish 0.1.0`; }
  else if (/golden path/i.test(label) && /Accept|accept/.test(label)) { decide(); const g = (host?.querySelector('h3')?.textContent || name).trim().split(' ')[0]; cmd = `pacto block plan golden-path/${g} --start inferred`; mcp = 'pacto_block_plan {start: {inferred}}, then pacto_block_publish'; goal = `Prepare the decision: accept ${g} as a golden path`; }
  else if (/Create service/.test(label)) { fix(); const [g, gv] = (seg[0] === 'golden-paths' ? seg[1] : (host?.querySelector('h3')?.textContent || '').trim()).split(' '); cmd = `pacto init --from <oci reference of ${g}${gv ? ' ' + gv : ''}> <new-service>`; mcp = 'pacto_block_plan {kind: golden-path, start: {golden_path}}'; goal = `Create a new service from the golden path ${g}`; }
  else if (/Create infrastructure|^(Set parameters|Plan|Check impact|Apply|See evidence|Use in a service)$/.test(label)) { fix(); const off = seg[1] || '<offering>'; cmd = `pacto block plan service/<service> --environment-values <environment>=${off}.yaml`; mcp = 'pacto_block_plan {kind: service, edit}, then pacto_block_publish'; goal = `Request the offering ${off} for a service, plan first`; }
  else if (/Review and accept|Accept/.test(label) && (seg[0] === 'offerings' || /offering/i.test(ctxT))) { decide(); cmd = `pacto block plan offering/${name} --start inferred`; mcp = 'pacto_block_plan {start: {inferred}}, then pacto_block_publish'; goal = `Review the inferred offering ${name} and draft its acceptance`; }
  else if (/Claim|Take ownership/.test(label)) { fix(); cmd = `pacto block plan service/${name} --start external`; mcp = 'pacto_block_plan {kind: service, start: {external}}, then pacto_block_publish'; goal = `Claim the external system ${name} for ${myTeam()}`; }
  else if (/Declare/.test(label)) { fix(); cmd = `pacto block plan service/${name} --start workload`; mcp = 'pacto_block_plan {start: {workload}}, then pacto_check'; goal = `Declare ${name} 0.1.0 from what Pacto observed`; }
  else if (/^Connect a data source/.test(label)) { fix(); cmd = 'pacto fleet status'; mcp = 'pacto_fleet_status'; goal = 'Connect a data source so Pacto reads what runs'; steps = ['Read which sources answer now and what each one covers with pacto_fleet_status.', 'Pick the tool the platform already runs (Flux, Argo CD, Backstage, a cluster) and add it to the installation as the Connect panel shows.', 'Verify with pacto_fleet_status: the new source answers with an asOf time.']; }
  else if (/badges on/i.test(label)) { fix(); cmd = `pacto fleet get repository:${seg.slice(1).join('/')}`; goal = `Enable the Pacto badges in the README of ${seg.slice(1).join('/')}`; steps = ['Copy the badge Markdown shown on the repository page into README.md.', 'Open a pull request; badges read the same answers as the dashboard and unknown is never green.']; }
  else if (/Confirm placement|Confirm/.test(label)) { decide(); cmd = 'pacto delivery inbox'; mcp = 'pacto_delivery_inbox, then pacto_delivery_operation_propose'; goal = `Prepare the decision: ${label.toLowerCase()} for ${name}`; }
  if (!tpl) return null;
  return { person, personAct: label, kind, name, goal, ev: [ctxT], codes: apCodes(ctxT), cmd, mcp, steps: steps || (person ? ['Gather the evidence and check it is current.', 'Run the plan and the impact.', `Draft the reason for ${actor()}, who takes the action.`] : ['Run the next command as a draft or plan first and read what it would change.', 'Verify with pacto_check or the matching read.', 'Stop and ask a person before any signing or approval.']) };
}

export function emptySpec(el: { textContent: string | null }): Spec | null {
  const t = (el.textContent || '').replace(/\s+/g, ' ').trim();
  if (/No repository/.test(t)) { const key = pathOf().split('/').slice(2).join('/'); return { kind: 'repository', name: key, goal: `Connect ${key} to Pacto CI so it publishes its contract`, ev: [t], codes: [], cmd: `pacto block plan service/${key.split('/').pop()} --start scratch`, mcp: 'pacto_block_plan {kind: service, start: {scratch}}, pacto_edit, pacto_check', steps: ['Check whether the repository has a pacto.yaml; if not, draft one with pacto_block_plan (start scratch) and refine it with pacto_edit.', `Open a pull request that does this: ${CI_STEP}.`, 'Verify with pacto_check; the first CI run publishes.'] }; }
  if (/Pick a service/.test(t)) return { scope: 'read-only', kind: 'page', name: 'Change analysis', goal: 'Pick a service and compare two of its revisions to see who a change breaks', ev: [t], codes: [], cmd: 'pacto impact <service>@<from>..<to>', mcp: 'pacto_fleet_search, then pacto_impact' };
  return null;
}

// costSpec: read who spends what through Pacto, quoting OpenCost and the as-of time, never estimating.
export const costSpec = (scope: string, src: string, cmd: string, mcp: string): Spec => ({ kind: 'cost', name: scope, goal: `Read the cost of ${scope} from OpenCost through Pacto`, payoff: 'who spends what, attributed through Pacto labels', ev: [src, 'managed services are Unknown unless Cloud costs is configured'], codes: [], cmd, mcp, scope: 'read-only',
  steps: [`Read the cost through ${mcp.split(' ')[0]}; quote the source and the as-of time with every figure.`, 'Call Unknown what OpenCost does not price; never estimate it.'] });
export const ownerPolicySpec = (team: string): Spec => ({ kind: 'owner', name: team, goal: `Review the owner policy of ${team} and propose changes`, ev: ['Default approvers and the rule prod-two-eyes come from the owner policy (OwnerPolicy in namespace pacto)', 'Membership also comes from the IdP group mapping and Backstage (inferred, never used to approve)'], codes: [], cmd: `pacto fleet get owner:${team}`, mcp: 'pacto_fleet_get',
  steps: ['Read the current members, roles and rules.', 'Draft the OwnerPolicy change as a pull request; never widen who may approve without a person agreeing.', 'Stop and ask a person before it is applied: it changes who may approve.'] });

export const envSpec = (v: Svc, e: Env, del?: boolean): Spec => (del ? { person: true, personAct: `delete the environment ${e.name}`, kind: 'environment', name: `${v.name} · ${e.name}`, goal: `Prepare the decision: delete the environment ${e.name} of ${v.name}`, ev: [`${e.lifetime}${e.expires ? `, ${e.expired ? 'expired' : 'expires'} ${e.expires}` : ''}`, `Owner ${e.owner.team || 'none'}`], codes: e.expired ? ['ENVIRONMENT_EXPIRED'] : [], cmd: `pacto fleet get service:${v.name}`, mcp: 'pacto_fleet_get', steps: ['List the targets still running in it and who uses them.', 'Draft the reason to delete or keep it.', `Hand it to ${actor()}, who deletes it.`] }
  : { kind: 'environment', name: `${v.name} · ${e.name}`, goal: `Renew or expire the environment ${e.name} of ${v.name}`, ev: [`${e.lifetime}${e.expires ? `, ${e.expired ? 'expired' : 'expires'} ${e.expires}` : ''}`, `Owner ${e.owner.team || 'none'}${e.owner.dri ? `, dri ${e.owner.dri}` : ''}`], codes: e.expired ? ['ENVIRONMENT_EXPIRED'] : [], cmd: `pacto fleet get service:${v.name}`, mcp: 'pacto_fleet_get, pacto_edit, pacto_check',
    steps: ['Ask whether anything still runs in it (targets, owner).', `If it is still used, move environments[].expires forward with pacto_edit; if not, propose removing the entry.`, 'Verify with pacto_check and open a pull request.'] });

// A Stage of one service: held, it is the hold's prompt; otherwise plan the promotion of the next version (o.next, the
// newest version that is not held) from what runs.
export function stageSpec(v: Svc, env: string, held: boolean, runVer: string, o: { next?: string; heldText?: string } = {}): Spec {
  if (held) return probSpec({ v, pk: 'held:' + v.name, text: `${v.name} ${o.heldText || 'is held'}`, dim: 'deps', sev: 'err' });
  const next = o.next || v.version || '<version>';
  return { kind: 'Stage', name: `${v.name} · ${env}`, goal: `Plan and request the promotion of ${v.name} ${next} to ${env}`, ev: [`Running ${runVer} in ${env}`, `Owned by ${apTeam(v)}`], codes: [], cmd: `pacto impact ${v.name}@${runVer}..${next}`, mcp: 'pacto_impact, pacto_delivery_status',
    steps: ['Run the impact from what runs to the candidate and list affected consumers.', 'If nothing breaks, request the promotion; the Stage gate and its approvers decide.', 'Never approve your own request or skip a gate.'] };
}

export const WRITE_SEL = '[data-del], [data-mren-open], [data-mlren-open], [data-dfix], [data-ld-del], [data-ld-mv], details.mp-addto > summary';
const DEL_KIND: Record<string, string> = { station: 'ladder', ladder: 'ladder', mgp: 'golden-path', offering: 'offering', srcinst: 'source', integration: 'source', 'agent-scope': 'agent-access', settings: 'settings', block: 'block', env: 'ladder' };
// One prompt per row of write actions that do not go through data-act (deletes, renames, ladder edits, settings drift).
export function writeSpec(row: Element): Spec {
  const B = [...row.querySelectorAll<HTMLElement>(WRITE_SEL)]; const labels = [...new Set(B.map((b) => (b.textContent || '').trim().replace(/\s+/g, ' ')))].filter(Boolean);
  const k0 = B.map((b) => b.dataset.del).find(Boolean) || ''; const retire = /^retire-/.test(k0); const parts = k0.replace(/^retire-/, '').split(':'); const kind = DEL_KIND[parts[0]] || (B.some((b) => b.dataset.ldDel || b.dataset.ldMv || b.dataset.mlrenOpen || b.dataset.mrenOpen || b.matches('summary')) ? 'ladder' : B.some((b) => b.dataset.dfix) ? 'settings' : 'block');
  const name = parts.slice(1).join(':') || (row.closest('.mt-card, section, li')?.querySelector('h2, h3, b')?.textContent || '').trim().split(/\s{2,}| · /)[0] || kind;
  const act = B.some((b) => b.dataset.dfix?.startsWith('adopt')) ? 'start: {adopt_live}' : k0.startsWith('settings:') ? 'edit: {reset: [keys]}' : B.some((b) => b.dataset.del) ? `action: ${retire ? 'retire' : 'delete'}` : 'edit';
  return { kind, name, goal: `${labels.join(', ')}: ${name}`, ev: [labels.join(' · ')], codes: [], cmd: `pacto block plan ${kind}/${name}${act.startsWith('action') ? ' --action ' + (retire ? 'retire' : 'delete') : ''}`, mcp: `pacto_block_plan {kind: ${kind}, ${act}}, then pacto_block_publish`,
    steps: ['Plan the change with pacto_block_plan and read what it touches; a refusal names its code and the next tool.', 'Show the plan and the impact to the person.', 'A person publishes; deletes of something in use are refused.'] };
}

// The agent context (pacto skills, docs/llms.txt), which every host serves beside the dashboard: pacto dashboard
// answers GET /llms.txt and the WASM demo ships the file in its folder, so the link answers offline too.
export const LLMS_URL = new URL('llms.txt', location.href).href;

// Agents on this page: the registered MCP tools for each area of the dashboard, the AGT (internal/cli
// TestUIToolNamesAreRegistered holds every name to a tool the widest server registers); agtFor picks the area of a route.
export const agentTools: Record<string, AgentTool[]> = {
  me: [['pacto_fleet_status', 'what needs you, with asOf and completeness', 'read-only'], ['pacto_delivery_inbox', 'the decisions waiting, with what each rests on', 'read-only'], ['pacto_check', 'verify a fix', 'read-only'], ['pacto_edit', 'draft a contract fix', 'authoring']],
  overview: [['pacto_fleet_attention', 'what needs your team, by owner (owner_key)', 'read-only'], ['pacto_delivery_inbox', 'decisions waiting for you', 'read-only'], ['pacto_fleet_status', 'the platform, coverage and completeness', 'read-only'], ['pacto_fleet_graph', 'the contract map, paged with a cursor', 'read-only']],
  build: [['pacto_block_list', 'blocks and the raw materials Pacto found', 'read-only'], ['pacto_block_get', 'one block, its graph, consumers and history', 'read-only'], ['pacto_block_plan', 'draft a block, from found, starter or scratch, with its impact; action delete or retire', 'authoring'], ['pacto_block_test', 'test a draft or a revision in a sandbox', 'authoring'], ['pacto_block_publish', 'publish the signed declaration to the registry', 'authoring; a person approves gates and policies']],
  welcome: [['pacto_block_list', 'what Pacto found at install', 'read-only'], ['pacto_impact', 'who a change would break', 'read-only'], ['pacto_block_plan', 'draft your first block', 'authoring']],
  services: [['pacto_fleet_get', 'this service, its targets and evidence', 'read-only'], ['pacto_impact', 'who the next version would break', 'read-only'], ['pacto_check', 'validate the contract', 'read-only'], ['pacto_edit', 'draft a contract change', 'authoring']],
  owners: [['pacto_fleet_search', 'owners and what they own', 'read-only'], ['pacto_fleet_get', 'one team, its policy and problems', 'read-only']],
  delivery: [['pacto_delivery_inbox', 'decisions and what they rest on', 'read-only'], ['pacto_delivery_environments', 'environments, ladders and placements', 'read-only'], ['pacto_delivery_status', 'where every change is', 'read-only'], ['pacto_delivery_operation_plan', 'plan a promotion with its impact and gate result', 'read-only'], ['pacto_delivery_operation_propose', 'propose it; the gate and its approvers decide', 'authoring'], ['pacto_impact', 'plan and impact for a decision', 'read-only'], ['pacto_block_plan', 'change the ladders (kind ladder)', 'authoring']],
  metrics: [['pacto_stats', 'verdicts, match, promotions and lead time over a window', 'read-only'], ['pacto_fleet_cost', 'who spends what, one figure per currency, from OpenCost', 'read-only']],
  offerings: [['pacto_block_list', 'offerings and golden paths', 'read-only'], ['pacto_block_get', 'one offering, its consumers and where it renders', 'read-only'], ['pacto_block_plan', 'request it for a service (kind service, claim) or create a service from a golden path', 'authoring']],
  changes: [['pacto_impact', 'who a change breaks, in every cluster', 'read-only']],
  sources: [['pacto_fleet_status', 'sources, coverage and what Pacto cannot see', 'read-only'], ['pacto_fleet_clusters', 'clusters, members and joins', 'read-only'], ['pacto_block_list', 'data sources (kind source), paged', 'read-only'], ['pacto_block_plan', 'connect or change a data source (kind source) or a cluster member (kind cluster-member)', 'authoring']],
  audit: [['pacto_fleet_audit', 'artifacts and referrers across every connected registry, filtered and paged', 'read-only']],
  settings: [['pacto_block_get', 'every installation setting, its value, provenance and drift (detail live)', 'read-only'], ['pacto_block_plan', 'a settings change as a diff with its impact (kind settings)', 'authoring'], ['pacto_block_publish', 'publish the signed settings declaration; sensitive settings wait for a person', 'authoring']],
};
export const agtFor = (seg: string[]) => agentTools[({ '': 'overview', 'golden-paths': 'offerings', interfaces: 'offerings', adapters: 'offerings', stages: 'delivery', clusters: 'sources', externals: 'services', repositories: 'services', targets: 'services', domains: 'owners', teams: 'owners', people: 'owners' } as Record<string, string>)[seg[0] || ''] || seg[0]] || agentTools.overview || [];
// cold test 8 C2: the line a person ticks to accept a gate Pacto cannot tell or that fails, which never reads as if the
// threshold were known to hold: "Unknown: Pacto can't tell whether at least 25% of the error budget remains. Tick to accept the risk."
export function acceptLine(c: Check): string {
  // a measured gate says its value against its threshold, the record's one wording (cold test 9 B1)
  if (c.said) return `${c.tri === 'Problem' ? 'Problem' : 'Unknown'}: ${c.said}. Tick to accept the risk.`;
  const why = c.why?.replace(/\.$/, '');
  const said = c.tri === 'Problem' ? `Problem: ${why ?? 'the check failed'}` : why ? `Unknown: Pacto can't tell whether ${why}` : "Unknown: Pacto can't tell, and the check gave no reason";
  return `${said}. Tick to accept the risk.`;
}
