// The facts allowlist, split per lane (unified audit round 8, M1): each lane edits only its own facts.allow.<lane>.ts, so
// no two lanes touch one file. This module joins them for facts.arch.test.ts and checks the ratchet: the union never
// holds more entries than facts.allow.count (lowered only by lane sources when a round integrates, target 0).
import { ALLOW_SOURCES } from './facts.allow.sources.ts';
import { ALLOW_SHELL } from './facts.allow.shell.ts';
import { ALLOW_BUILDER } from './facts.allow.builder.ts';
import { ALLOW_FLOWS } from './facts.allow.flows.ts';
import { ALLOW_AX } from './facts.allow.ax.ts';

export type Lane = 'sources' | 'builder' | 'flows' | 'shell' | 'ax';
export type Rule = 'raw' | 'perm' | 'draft' | 'tally' | 'count' | 'derive' | 'await' | 'empty' | 'helper' | 'auditq';
// [owner lane, reason, rules].
export type AllowEntry = [lane: Lane, why: string, rules: Rule[]];

export const ALLOW_BY_LANE: Record<Lane, Record<string, AllowEntry>> = { sources: ALLOW_SOURCES, shell: ALLOW_SHELL, builder: ALLOW_BUILDER, flows: ALLOW_FLOWS, ax: ALLOW_AX };
