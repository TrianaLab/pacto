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

// The lane that owns a file (unified audit round 11 split, S0). sources: the facts lane (the count registry's figure parts:
// Fig, Num, Metrics, Spark, Waffle, Treemap, Legend and the pagers), views/ops/** but the connect forms and the Audit page,
// and the cluster page; flows: the connect and add-cluster forms, the Audit page and its parts (Timeline, the Audit rows,
// the chains, ActionConfirm), the agent entry and guard, offerings, the delivery decision, environment create, the external
// page and the flow parts of kit/; ax: views/delivery, views/changes, the target and contract pages, the agent prompts and
// the words (human, vocab, words, labels, Term, GlossTip, LearnMore, the glossary); builder: views/arrives (the builder,
// Build and the Build pages), iso/, the pending drafts strip, keep, doors and BuildLevel; shell: every other file (the
// frame, palette, Home, entity pages, map, kit/). A lane adds new selectors only under data/<lane>/, following the count
// registry's convention (data/facts.registry.ts); data/ itself is outside the facts check.
export const LANES: readonly Lane[] = ['sources', 'shell', 'builder', 'flows', 'ax'];
const SOURCES_KIT = /^kit\/(Fig|Num|Metrics|homeFigs|Spark|Waffle|Treemap|PagedList|Pager|CursorPager|Legend)\./;
const FLOWS_OPS = /^views\/ops\/(ViewAddCluster|ViewConnect|SrcSetup|ViewAudit|AudCard|AudChain|AudSaved|AudStrip)\./;
const FLOWS_KIT = /^kit\/(ChangeFlow|ChangeSum|post|Declare|FixFlow|SetupPanel|propose|declareFlow|Timeline|TimelineFilters|AuditSection|AudRow|ChainOne|ActionConfirm|agentEntry|agentGuard)\./;
const FLOWS_ONE = new Set(['views/delivery/DlvDecision.svelte', 'views/delivery/EnvCreate.svelte', 'views/entity/ViewExternal.svelte', 'kit/validation.ts', 'AgentsDialog.svelte']);
const AX_KIT = /^kit\/(human|vocab|words|labels|Term|GlossTip|LearnMore)\./;
const AX_ONE = new Set(['views/entity/ViewTarget.svelte', 'views/entity/ViewContract.svelte', 'kit/prompts.ts', 'kit/LogView.svelte', 'GlossaryDialog.svelte', 'AgentPrompt.svelte']);
const BUILDER_KIT = /^kit\/(PendingDrafts|keep|doors|BuildLevel)\./;
export function laneOf(f: string): Lane {
  if (FLOWS_OPS.test(f) || FLOWS_KIT.test(f) || FLOWS_ONE.has(f) || f.startsWith('views/offerings/')) return 'flows';
  if (SOURCES_KIT.test(f) || f.startsWith('views/ops/') || f === 'views/entity/ViewCluster.svelte') return 'sources';
  if (AX_KIT.test(f) || AX_ONE.has(f) || f.startsWith('views/delivery/') || f.startsWith('views/changes/')) return 'ax';
  if (BUILDER_KIT.test(f) || f.startsWith('views/arrives/') || f.startsWith('iso/')) return 'builder';
  return 'shell';
}
