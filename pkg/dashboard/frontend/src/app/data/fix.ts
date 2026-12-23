// The contract line a Fix changes (#600 M16 phase 6): a finding Pacto can fix in place names the dependency, the one line
// of the contract it sets (dependencies.<name>.compatibility, a lifecycle edit path), what it reads now and the range that
// fixes it. Any other finding has no line Pacto changes from here yet: the Fix says what to do and asks an agent. Pure.
import type { ProductAttentionList } from '../../lib/api.ts';
import { svcOf, FAMILY } from './api/findings.ts';
import { adoptHref } from '../router.ts';
import { builderHref } from '../kit/doors.ts';

type AttRaw = NonNullable<ProductAttentionList['items']>[number];
export type FixLine = { svc: string; dep: string; path: string; from: string; to: string };

// the range that also takes version v: the major it starts ('^17.0.0' for 17.0.0), after what the contract accepts now
const widen = (from: string, v: string) => { const m = v.match(/^v?(\d+)\./); const r = m ? `^${m[1]}.0.0` : v; return from ? `${from} || ${r}` : r; };

export function fixLineOf(it: AttRaw): FixLine | null {
  const dep = it.provider?.label, svc = svcOf(it);
  if (!dep || !svc) return null;
  const v = it.code === 'SUCCESSOR_OUT_OF_RANGE' ? it.successor : it.category === 'out-of-range' ? it.providerVersions?.[0] : undefined;
  if (!v) return null;
  const from = it.accepts ?? '';
  return { svc, dep, path: `dependencies.${dep}.compatibility`, from, to: widen(from, v) };
}

// the line as the contract holds it, under its dependency
export const lineText = (f: Pick<FixLine, 'dep' | 'from'>) => `dependencies:\n  - name: ${f.dep}\n    compatibility: ${f.from || '(none)'}`;

// The editor a contract fix opens: on the block and field the first error is about when the server names one
// (<configuration>.<key>, cold test 11 B2), else on the service.
// R4-07 (RC21): the editor never opens bare (?edit=1 with nothing to fix in view): with no field named, it opens on the
// part the finding is about (the dependency it names, else the service itself), so the fix is the first thing seen.
export const fixHref = (svc: string, field = '', about = '') => {
  const i = field.indexOf('.'), block = i < 0 ? field : field.slice(0, i), key = i < 0 ? '' : field.slice(i + 1);
  return builderHref({ svc, focus: block || about || svc, field: key });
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
  if (it.category === 'lifecycle' && p) return `Move ${svc} off ${p}'s deprecated version`;
  if (it.category === 'undeclared' && p) return `Declare the call to ${p} in ${svc}`;
  if (it.field) return `Set ${it.field} in the contract of ${svc}`;
  return `Edit the contract of ${svc}`;
}
export type NextStep = { href: string; label: string; flow: 'editor' | 'builder' | 'clusters' | 'stage' | 'service' };
export function nextStepOf(it: Pick<AttRaw, 'category' | 'nextAction' | 'field' | 'entity' | 'service' | 'label' | 'provider' | 'code'> & { owner?: string; caller?: AttRaw['caller'] }, here = ''): NextStep {
  const svc = svcOf(it as AttRaw) || it.entity?.label || it.label || '';
  const e = encodeURIComponent(svc), v = it.nextAction?.verb;
  const svcPage = `#/services/${e}`;
  if (v === 'edit-contract' || v === 'accept') return { href: fixHref(svc, v === 'edit-contract' ? it.field ?? '' : '', aboutOf(it)), label: fixLabel(it, svc), flow: 'editor' };
  if (v === 'declare' || v === 'claim') return { href: adoptHref(svc), label: `Declare a contract for ${svc}`, flow: 'builder' };
  if (v === 'approve-cluster') return { href: '#/sources/clusters', label: 'Approve the cluster in Data sources', flow: 'clusters' };
  const stagePage = it.entity?.environment ? `#/stages/${e}/${encodeURIComponent(it.entity.environment)}` : '';
  if (v === 'provision' && stagePage && here.split('?')[0] !== stagePage) return { href: stagePage, label: `Open the Stage of ${svc} in ${it.entity!.environment}`, flow: 'stage' };
  // no operation named: a contract family edits the contract, every other opens the service's page (its editor when the
  // drill already stands on that page)
  const fam = FAMILY[it.category as keyof typeof FAMILY] ?? 'knowledge';
  const onPage = here.replace(/^#/, '').split('?')[0] === svcPage.slice(1);
  if (fam === 'range' || fam === 'lifecycle' || fam === 'knowledge' || fam === 'compliance' || onPage) return { href: fixHref(svc, it.field ?? '', aboutOf(it)), label: fixLabel(it, svc), flow: 'editor' };
  return { href: svcPage, label: `Open ${svc}`, flow: 'service' };
}
