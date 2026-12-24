// The keyless figure surfaces per component (R10 S0 d, split per lane in the round 11 S0): each lane edits only its own
// facts.figures.debt.<lane>.ts, so no two lanes touch one file. This joins them for facts.figures.test.ts, which checks
// every entry sits in its owner lane's file (laneOf) and each lane's sum never grows past facts.figures.debt.count (lowered
// only by lane sources when a round integrates, target 0).
import type { Lane } from '../facts.allow.ts';
import { FIGURE_DEBT_SOURCES } from './facts.figures.debt.sources.ts';
import { FIGURE_DEBT_SHELL } from './facts.figures.debt.shell.ts';
import { FIGURE_DEBT_BUILDER } from './facts.figures.debt.builder.ts';
import { FIGURE_DEBT_FLOWS } from './facts.figures.debt.flows.ts';
import { FIGURE_DEBT_AX } from './facts.figures.debt.ax.ts';

export const FIGURE_DEBT_BY_LANE: Record<Lane, Record<string, number>> = { sources: FIGURE_DEBT_SOURCES, shell: FIGURE_DEBT_SHELL, builder: FIGURE_DEBT_BUILDER, flows: FIGURE_DEBT_FLOWS, ax: FIGURE_DEBT_AX };
export const FIGURE_DEBT: Record<string, number> = Object.assign({}, ...Object.values(FIGURE_DEBT_BY_LANE));
