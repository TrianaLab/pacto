// The contract line a Fix changes (#600 M16 phase 6): a finding Pacto can fix in place names the dependency, the one line
// of the contract it sets (dependencies.<name>.compatibility, a lifecycle edit path), what it reads now and the range that
// fixes it. Any other finding has no line Pacto changes from here yet: the Fix says what to do and asks an agent. Pure.
import { possessive } from '../kit/words.ts';
import type { ProductAttentionList } from '../../lib/api.ts';
import { svcOf, familyOf } from './api/findings.ts';
import { adoptHref, hrefFor } from '../router.ts';
import { builderHref } from '../kit/doors.ts';
import { actor, PLATFORM } from '../../lib/session.svelte.ts';
import { sameOwner } from '../../lib/team.ts';
import { teamHref, teamSaid } from './api/identity.ts';
import { isViewOnly } from '../kit/acting.ts';

type AttRaw = NonNullable<ProductAttentionList['items']>[number];
export type FixLine = { svc: string; dep: string; path: string; from: string; to: string };

// R15-fields: the range is the one the server serves on the item (fixRange, pkg/semver Widen: the accepted range widened to
// the provider's newest version or its successor), what the CLI and MCP name too; the client builds no range.
export function fixLineOf(it: AttRaw): FixLine | null {
  const dep = it.provider?.label, svc = svcOf(it);
  if (!dep || !svc || !it.fixRange) return null;
  return { svc, dep, path: `dependencies.${dep}.compatibility`, from: it.accepts ?? '', to: it.fixRange };
}

// R10-05 (RC21): the ONE fix action a finding's cause offers, so a drill never shows two Fix controls with no stated
// difference ("Fix" beside "Fix the range of postgresql"): an Accept range where the server names one, else the in-place
// fix of its contract line (FixFlow, which says what it changes), else the editor on the field the finding is about, else
// none (the next step and Ask an agent say what to do). onEntity: a drill on something that is no service fixes nothing here.
export type FixAction = 'accept' | 'line' | 'editor' | '';
export function fixActionOf(it: AttRaw, o: { verb?: string; pk?: string; fixTo?: string; onEntity?: boolean }): FixAction {
  if (o.verb === 'accept' && (o.pk ?? '').startsWith('range')) return 'accept';
  if (!o.onEntity && fixLineOf(it)) return 'line';
  return o.fixTo ? 'editor' : '';
}

// the line as the contract holds it, under its dependency
export const lineText = (f: Pick<FixLine, 'dep' | 'from'>) => `dependencies:\n  - name: ${f.dep}\n    compatibility: ${f.from || '(none)'}`;

// The editor a contract fix opens: on the block and field the first error is about when the server names one
// (<configuration>.<key>, cold test 11 B2), else on the service.
// R4-07 (RC21): the editor never opens bare (?edit=1 with nothing to fix in view): with no field named, it opens on the
// part the finding is about (the dependency it names, else the service itself), so the fix is the first thing seen.
// R17-09 (RC21): the editor opens in the environment the finding is about (env), so a problem in prod is fixed looking at prod
export const fixHref = (svc: string, field = '', about = '', env = '') => {
  const i = field.indexOf('.'), block = i < 0 ? field : field.slice(0, i), key = i < 0 ? '' : field.slice(i + 1);
  return builderHref({ svc, focus: block || about || svc, field: key, env });
};
// the part of the contract a finding is about, for the editor to open on: the provider or caller it names
const aboutOf = (it: Pick<AttRaw, 'provider' | 'caller'>) => it.provider?.label || it.caller?.label || '';

// nextStepOf (round 3 W13, RC21): the one next step of a finding, for every finding code and attention category: the
// control it opens (an editor on the field, the builder's adopt door, a cluster's approval, the Stage that runs the
// operation), never a "Fix below" the dialog does not draw and never a link back to the page it is on. The drill, the to-do
// row and every status card that opens a drill read it; cause.test.ts iterates every code in pkg/finding and every category.
// here: the address the drill opens over, so a step that would land on the same page opens the service's editor instead.
// the step's words name the fix, never only the editor: "Fix the range of postgresql in orders", "Declare the call to
// fraud-service in orders", else "Edit the contract of orders"
function fixLabel(it: Pick<AttRaw, 'category' | 'provider' | 'caller' | 'field'>, svc: string): string {
  const p = aboutOf(it);
  if (it.category === 'out-of-range' && p) return `Fix the range of ${p} in ${svc}`;
  if (it.category === 'lifecycle' && p) return `Move ${svc} off ${possessive(p)} deprecated version`;
  if (it.category === 'undeclared' && p) return `Declare the call to ${p} in ${svc}`;
  if (it.field) return `Set ${it.field} in the contract of ${svc}`;
  return `Edit the contract of ${svc}`;
}
export type NextStep = { href: string; label: string; flow: 'editor' | 'builder' | 'clusters' | 'stage' | 'service' | 'drill' | 'claim' };
function nextStepOf0(it: Pick<AttRaw, 'category' | 'nextAction' | 'field' | 'entity' | 'service' | 'label' | 'provider' | 'code' | 'fixKey' | 'check'> & { owner?: string; caller?: AttRaw['caller'] }, here = ''): NextStep {
  const svc = svcOf(it as AttRaw) || it.entity?.label || it.label || '';
  const e = encodeURIComponent(svc), v = it.nextAction?.verb;
  const svcPage = `#/services/${e}`;
  // R17-09 (RC21): a readiness check's evidence is a claim of the contract the repository publishes through pacto ci: the
  // step lands on that claim on the contract page, never on the editor opened on the service with nothing of it in view
  if (it.category === 'readiness' && it.check) return { href: hrefFor(`/services/${e}/contract`, { focus: it.check }), label: `Add evidence for the ${it.check} check in the contract of ${svc}, then run pacto ci`, flow: 'service' };
  if (v === 'edit-contract' || v === 'accept') return { href: fixHref(svc, v === 'edit-contract' ? it.field ?? '' : '', aboutOf(it), it.entity?.environment ?? ''), label: fixLabel(it, svc), flow: 'editor' };
  // R8-12 (RC21): an external system nobody owns is claimed on its own page (Take ownership, opened by ?accept=1), the
  // page's own control, never a declare of a service or a CLI line with <team> to fill in
  if ((v === 'declare' || v === 'claim') && it.entity?.kind === 'external') return { href: hrefFor(`/externals/${e}`, { accept: 1 }), label: `Take ownership of ${svc}`, flow: 'claim' };
  if (v === 'declare' || v === 'claim') return { href: adoptHref(svc), label: `Declare a contract for ${svc}`, flow: 'builder' };
  if (v === 'approve-cluster') return { href: '#/build/path/clusters', label: 'Approve the cluster in Data sources', flow: 'clusters' };
  const stagePage = it.entity?.environment ? `#/stages/${e}/${encodeURIComponent(it.entity.environment)}` : '';
  if (v === 'provision' && stagePage && here.split('?')[0] !== stagePage) return { href: stagePage, label: `Open the Stage of ${svc} in ${it.entity!.environment}`, flow: 'stage' };
  // R5-15: a target's confirmed drift is the parent of its conformance checks: its step opens them (each names its own fix,
  // checkStepOf), never the service's editor with nothing in view
  if (it.category === 'non-compliant') return { href: `${here.split('?')[0] || '#/'}?${new URLSearchParams({ drill: it.fixKey, dp: 'fleet,svc' })}`, label: `Open the conformance checks that fail on ${svc}`, flow: 'drill' };
  // no operation named: a contract family edits the contract, every other opens the service's page (its editor when the
  // drill already stands on that page)
  const fam = familyOf(it.category);
  const onPage = here.replace(/^#/, '').split('?')[0] === svcPage.slice(1);
  if (fam === 'range' || fam === 'lifecycle' || fam === 'knowledge' || fam === 'compliance' || onPage) return { href: fixHref(svc, it.field ?? '', aboutOf(it), it.entity?.environment ?? ''), label: fixLabel(it, svc), flow: 'editor' };
  return { href: svcPage, label: `Open ${svc}`, flow: 'service' };
}

// R5-15 (RC21): a conformance check (a finding a target reports: INTERFACE_ABSENT, DEPENDENCY_UNDECLARED, …) has its own
// fix, never the generic "Open the findings for this operational target" its target's attention item carries. Each runtime
// code pkg/finding registers (Family 1, the runtime drift and the evidence family) names the object the check is about
// (its subject), the concrete fix in pkg/finding's words with that object named, and where the step opens: the editor on
// the declaration it is about, the Stage the workload runs on (the fix is in what runs, outside the contract), or Data
// sources (an evidence gap). cause.registry.test.ts fails a runtime code in codes.go that has no row here.
export type CheckFinding = { code: string; env: string; path?: string; subject?: { kind?: string; name?: string } };
type Where = 'editor' | 'stage' | 'sources';
const CHECK: Record<string, (o: string, svc: string) => [fix: string, where: Where]> = {
  WORKLOAD_MISMATCH: (_o, s) => [`Deliver the workload the contract of ${s} declares, or change the contract to what runs`, 'editor'],
  PERSISTENCE_MISMATCH: (_o, s) => [`Deliver the storage the contract of ${s} declares, or change the contract to what runs`, 'editor'],
  DEPENDENCY_UNREACHABLE: (o, s) => [`Check that ${o || 'the dependency'} runs and the network lets ${s} call it`, 'stage'],
  CAPABILITY_ABSENT: (o, s) => [`Deliver the ${o || 'declared'} capability from ${s}, or remove it from the contract`, 'editor'],
  INTERFACE_ABSENT: (o, s) => [`Serve the ${o || 'declared'} interface from ${s} (nothing listens on it), or remove it from the contract`, 'editor'],
  CONFIGURATION_ABSENT: (o, s) => [`Deliver the ${o || 'declared'} configuration to ${s}, or remove it from the contract`, 'editor'],
  CONFIGURATION_MISMATCH: (o, s) => [`Deliver the declared values of ${o || 'the configuration'} to ${s}, or change the contract to what runs`, 'editor'],
  INTERFACE_PROTOCOL_MISMATCH: (o, s) => [`Serve the protocol the ${o ? o + ' ' : ''}interface of ${s} declares, or change its type in the contract`, 'editor'],
  INTERFACE_VISIBILITY_MISMATCH: (o, s) => [`Stop exposing the ${o ? o + ' ' : ''}interface of ${s} outside the cluster, or declare it public`, 'editor'],
  DEPENDENCY_VERSION_MISMATCH: (o, s) => [`Deliver a version of ${o || 'the provider'} inside the range ${s} accepts, or widen the range`, 'editor'],
  DEPENDENCY_UNDECLARED: (o, s) => [`Declare the call to ${o || 'the service it calls'} in the contract of ${s}, or stop the call`, 'editor'],
  HEALTH_FAILING: (_o, s) => [`Open the logs of ${s} and fix what its health check reports`, 'stage'],
  EVIDENCE_MISSING: (_o, s) => [`Install or fix the collector that observes ${s}`, 'sources'],
  OBSERVATION_UNSUPPORTED: (_o, s) => [`Add a collector that observes this part of ${s}, or leave it unknown`, 'sources'],
  COLLECTION_FAILED: (_o, s) => [`Check the logs and permissions of the collector that observes ${s}`, 'sources'],
  EVIDENCE_STALE: (_o, s) => [`Check that the collector observing ${s} still reports`, 'sources'],
  EVIDENCE_INSUFFICIENT: (_o, s) => [`Add a collector that observes ${s} fully`, 'sources'],
};
export const CHECK_CODES = Object.keys(CHECK);
// text diet (2026-12-29): a row draws a step's first clause; the alternative (", or …") sits in its title, one hover away
export const stepFirst = (label: string): string => label.split(/, or /)[0];
function checkStepOf0(f: CheckFinding, svc: string): NextStep {
  const o = f.subject?.name ?? '', row = CHECK[f.code];
  const stage = f.env ? `#/stages/${encodeURIComponent(svc)}/${encodeURIComponent(f.env)}` : `#/services/${encodeURIComponent(svc)}`;
  if (!row) return { href: fixHref(svc, '', o, f.env), label: `Edit the contract of ${svc}`, flow: 'editor' };
  const [label, where] = row(o, svc);
  if (where === 'stage') return { href: stage, label, flow: 'stage' };
  // R17-09 (RC21): a collector is the platform's (Data sources): a person on team platform adds it there; anyone else is
  // told who does and reaches them through their page, never sent to a page where every control is refused to them
  if (where === 'sources') return actor().teams.some((t) => sameOwner(t, PLATFORM)) ? { href: '#/build/path/sources', label, flow: 'service' } : { href: teamHref(PLATFORM), label: `Ask ${teamSaid(PLATFORM)}: ${label[0].toLowerCase()}${label.slice(1)}`, flow: 'service' };
  // an undeclared call opens the builder with the call to declare searched in its Add list (the call is no block yet, so
  // nothing to focus); every other edit on the declaration the check names
  if (f.code === 'DEPENDENCY_UNDECLARED' && o) return { href: builderHref({ svc, find: o, env: f.env }), label, flow: 'editor' };
  return { href: fixHref(svc, '', o, f.env), label, flow: 'editor' };
}

// R17-09 (RC21): a step lands at the reader's level: a reader who may change nothing is never sent into an editor where every
// control is refused to them; the step says who changes it and opens their page (the service's, which names its owners)
const lower = (t: string) => t[0].toLowerCase() + t.slice(1);
const atLevel = (n: NextStep, svc: string): NextStep => (n.flow === 'editor' && isViewOnly() ? { href: `#/services/${encodeURIComponent(svc)}`, label: `Ask the owners of ${svc} to ${lower(n.label)}`, flow: 'service' } : n);
// stepActs: a step that opens an operation where it lands (the editor, the builder, the clusters' approval, a claim, a
// Stage's actions), never a page to read: what a next-step control draws as data-next-role (rule 7 landing)
export const stepActs = (n: NextStep): boolean => n.flow !== 'service' && n.flow !== 'drill';
export const nextStepOf = (...a: Parameters<typeof nextStepOf0>): NextStep => atLevel(nextStepOf0(...a), svcOf(a[0] as AttRaw) || a[0].entity?.label || a[0].label || '');
export const checkStepOf = (f: CheckFinding, svc: string): NextStep => atLevel(checkStepOf0(f, svc), svc);
