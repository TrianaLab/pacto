// Home's first-run state (#706 4.1, 5.2): the C.1 starting points (GET /api/door: Laptop, Free cloud and Credits, each with
// its estimate and its one command) under the installation's spending budget (the newest settings version's
// budget.monthly), and the first-run steps of the one task registry (pkg/tasks, tasks.json rows marked home: first-run).
// A read that fails is unknown (null), never an empty list.
import { api } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import TASKS from '../../../lib/generated/tasks.json' with { type: 'json' };
import NAMES from '../../../lib/generated/names.json' with { type: 'json' };
import { cached, soft } from '../core.ts';

export type DoorAnswer = components['schemas']['Door.Answer'];
export type FirstRunStep = { name: string; page?: string; cli?: string };

// the steps Home lists for an empty or small fleet, in the registry's order; NEXT_STEP is the one Home offers past its first
// run when nothing waits (the registry row marked home: next)
const ROWS = TASKS as (FirstRunStep & { home?: string })[];
export const FIRST_RUN: readonly FirstRunStep[] = ROWS.filter((t) => t.home === 'first-run').map(({ name, page, cli }) => ({ name, page, cli }));
export const NEXT_STEP: FirstRunStep = ROWS.find((t) => t.home === 'next')!;

// a starting point's label is the glossary's (pkg/glossary starting-point: Laptop, Free cloud, Credits), the one whose
// words are its door key (free-cloud is Free cloud); a key no label names reads as itself
export const startLabel = (where: string): string => NAMES.labels.find((l) => l.toLowerCase().replace(/\s+/g, '-') === where) ?? where;

// the spending budget: the newest settings version's budget.monthly and budget.currency, each null when no version sets
// it (the starting points' currency then names it); null when the settings cannot be read (unknown, never not set)
export type Budget = { monthly: number | null; currency: string | null };
export const readBudget = (): Promise<Budget | null> => cached('settings:budget', async () => {
  const l = await soft(api.blockList({ kind: 'settings', pageSize: 1 }));
  if (!l) return null;
  const b = (l.blocks?.[0]?.values as { budget?: { monthly?: unknown; currency?: unknown } } | undefined)?.budget;
  return { monthly: typeof b?.monthly === 'number' ? b.monthly : null, currency: typeof b?.currency === 'string' ? b.currency : null };
});

// the starting points under that budget (left out when none is set or it is unknown, which the server reads as pacto
// bootstrap does with no --budget); null when the read fails
export const readDoors = (b: Budget | null): Promise<DoorAnswer[] | null> => {
  const q = typeof b?.monthly === 'number' ? { budget: b.monthly } : {};
  return cached(`door:${JSON.stringify(q)}`, () => soft(api.door(q).then((a) => a ?? [])));
};
