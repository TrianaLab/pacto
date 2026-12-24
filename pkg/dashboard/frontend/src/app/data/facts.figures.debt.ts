// The keyless figure surfaces per component (R10 S0 d, split per lane in the round 11 S0): each lane edits only its own
// facts.figures.debt.<lane>.ts, so no two lanes touch one file. This joins them for facts.figures.test.ts, which checks
// every entry sits in its owner lane's file (laneOf) and each lane's sum never grows past facts.figures.debt.count (lowered
// only by lane sources when a round integrates, target 0).
import { FIGURE_DEBT_SOURCES } from './facts.figures.debt.sources.ts';
import { FIGURE_DEBT_SHELL } from './facts.figures.debt.shell.ts';
import { FIGURE_DEBT_BUILDER } from './facts.figures.debt.builder.ts';
import { FIGURE_DEBT_FLOWS } from './facts.figures.debt.flows.ts';
import { FIGURE_DEBT_AX } from './facts.figures.debt.ax.ts';

export type Lane = 'sources' | 'builder' | 'flows' | 'shell' | 'ax';
// The lane that owns a file (unified audit round 11 split, S0). sources: the facts lane (the count registry's figure parts:
// Fig, Num, Metrics, Spark, Waffle, Treemap, Legend and the pagers), views/ops/** but the connect forms and the Audit page,
// and the cluster page; flows: the connect and add-cluster forms, the Audit page and its parts (Timeline, the Audit rows,
// the chains, ActionConfirm), the agent entry and guard, offerings, the delivery decision, environment create, the external
// page and the flow parts of kit/; ax: views/delivery, views/changes, the target and contract pages, the agent prompts and
// the words (human, vocab, words, labels, Term, GlossTip, LearnMore, the glossary); builder: views/arrives (the builder,
// Build and the Build pages), iso/, the pending drafts strip, keep, doors and BuildLevel; shell: every other file (the
// frame, palette, Home, entity pages, map, kit/). A lane adds new selectors only under data/<lane>/, following the count
// registry's convention (data/facts.registry.ts); 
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

export const FIGURE_DEBT_BY_LANE: Record<Lane, Record<string, number>> = { sources: FIGURE_DEBT_SOURCES, shell: FIGURE_DEBT_SHELL, builder: FIGURE_DEBT_BUILDER, flows: FIGURE_DEBT_FLOWS, ax: FIGURE_DEBT_AX };
export const FIGURE_DEBT: Record<string, number> = Object.assign({}, ...Object.values(FIGURE_DEBT_BY_LANE));
