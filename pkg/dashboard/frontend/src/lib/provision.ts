/**
 * The resource changes a provision plan lists, as the plan panels show them:
 * deletes and destructive changes first, and a kind only where the provider's
 * adapter reported one (a create before any report has none, never a guess).
 */
import type { components } from './generated/schema.ts';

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
  /** question is what a person decides on a destructive change, else ''. */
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
    question: c.destructive ? `A person decides: ${c.action} of a stateful resource (deletionPolicy ${c.deletionPolicy}).` : '',
  }));
}
