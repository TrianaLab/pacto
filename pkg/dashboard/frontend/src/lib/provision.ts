/**
 * The resource changes a provision plan lists, as the plan panels show them:
 * deletes and destructive changes first, and a kind only where the provider's
 * adapter reported one (a create before any report has none, never a guess).
 */
import type { components } from './generated/schema.ts';
import { formatCount } from './format.ts';

type ProvisionPlan = components['schemas']['Delivery.ProvisionPlan'];
type ProvisionChange = components['schemas']['Delivery.ProvisionChange'];

export interface ProvisionRow extends Omit<ProvisionChange, 'fields'> {
  /** kind is the reported kind, or who sets it before the first report. */
  kind: string;
  /** reported says the provider's adapter reported the kind. */
  reported: boolean;
  /** where is namespace/name. */
  where: string;
  /** fields are the changed value paths, comma separated. */
  fields: string;
  /** question is what a person weighs on this row: a destructive change, or the switch that hands a wrapped workload to the adapter; else ''. */
  question: string;
}

// Deletes and destructive changes lead; the rest keep the plan's order.
const rank = (c: ProvisionChange) => (c.destructive ? 0 : c.action === 'delete' ? 1 : 2);

/** provisionRows lists a plan's resource changes, the ones a person must weigh first. */
export function provisionRows(plan: { provision?: ProvisionPlan } | null | undefined): ProvisionRow[] {
  return [...(plan?.provision?.changes ?? [])].sort((a, b) => rank(a) - rank(b)).map((c) => ({
    ...c,
    kind: c.kind || "set by the provider's adapter",
    reported: !!c.kind,
    where: `${c.namespace}/${c.name}`,
    fields: (c.fields ?? []).join(', '),
    question: question(c),
  }));
}

// kept is what a delete keeps, or a delete-data deletes: the objects the plan lists, else every one the resource composed.
const kept = (c: ProvisionChange) => (c.kept?.length ? c.kept.join(', ') : `every object ${c.name} composed`);

// question is what a person weighs on one change: what a delete-data deletes, what a destructive change does and
// what a delete keeps on purpose, or the switch that hands a wrapped workload to the adapter.
function question(c: ProvisionChange): string {
  if (c.action === 'delete-data') return `A person decides: deletes what the retire kept, ${kept(c)}. It cannot be undone.`;
  const keeps = c.action === 'delete' && c.deletionPolicy === 'Orphan'
    ? `Keeps its data on purpose: ${kept(c)}. A delete-data operation a person approves deletes it.` : '';
  if (c.destructive) return `A person decides: ${c.action} of a stateful resource (deletionPolicy ${c.deletionPolicy}). ${keeps}`.trim();
  if (c.wrap === 'manage') return 'Starts managing a wrapped workload that runs now: its render matches what runs, and a later delete leaves the workload running.';
  return keeps;
}

/**
 * provisionSummary counts a plan's resource changes, and never as the whole when the plan says
 * some are not known: unknown is never a definite count.
 */
export function provisionSummary(rows: number, unknown: number): string {
  const n = `${formatCount(rows)} resource change${rows === 1 ? '' : 's'}`;
  if (!unknown) return n;
  return rows ? `${n} known, more may follow` : 'resource changes not known';
}
