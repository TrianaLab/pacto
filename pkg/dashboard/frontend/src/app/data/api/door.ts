// Home's first-run state (#706 4.1, 5.2): the C.1 starting points (GET /api/door: Laptop, Free cloud and Credits, each with
// its estimate and its one command) under the installation's spending budget (the newest settings version's
// budget.monthly), and the first-run steps of the one task registry (pkg/tasks, tasks.json rows marked home: first-run).
// A read that fails is unknown (null), never an empty list.
import { api } from '../../../lib/api.ts';
import type { components } from '../../../lib/generated/schema';
import TASKS from '../../../lib/generated/tasks.json' with { type: 'json' };
import { cached, soft } from '../core.ts';

export type DoorAnswer = components['schemas']['Door.Answer'];
export type FirstRunStep = { name: string; page?: string; cli?: string };

// the steps Home lists for an empty or small fleet, in the registry's order
export const FIRST_RUN: readonly FirstRunStep[] = (TASKS as (FirstRunStep & { home?: string })[]).filter((t) => t.home === 'first-run').map(({ name, page, cli }) => ({ name, page, cli }));

// the spending budget: the newest settings version's budget.monthly; null when no version sets it or it cannot be read
export const readBudget = (): Promise<number | null> => cached('settings:budget', async () => {
  const l = await soft(api.blockList({ kind: 'settings', pageSize: 1 }));
  const m = ((l?.blocks?.[0]?.values as { budget?: { monthly?: unknown } } | undefined)?.budget)?.monthly;
  return typeof m === 'number' ? m : null;
});

// the starting points under that budget (0 when none is set, as pacto bootstrap reads it); null when the read fails
export const readDoors = (budget: number | null): Promise<DoorAnswer[] | null> => cached(`door:${budget ?? 0}`, () => soft(api.door({ budget: budget ?? 0 }).then((a) => a ?? [])));
