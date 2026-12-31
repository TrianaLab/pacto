<script lang="ts">
  // R12-29 (RC32): every environment fact here reads the page's one Showing state (the address's show=)
  import { homeScope as shownSc } from '../../data/shell/home.ts';
  import { fact, factSaid } from '../../data/facts.registry.ts';
  // envDots(): an environment's targets as dots grouped by the org's label; more than 4 groups fold into
  // "+n groups". A change rolling out marks the targets that have it.
  import { envSummary, targetGroups } from './delivery.ts';
  import { placesOf } from '../../data/factRows.ts';
  import type { Rung, Tok, Target } from '../../data/api/delivery.ts';
  let { r, lead }: { r: Rung; lead?: Tok } = $props();
  // dlv-large (one figure, one place): the label's figure, the dots and the state words are one population, the served
  // delivery.targets places (placesOf), never the fact beside the target read (EnvDots.test.ts)
  const f = $derived(fact('delivery.targets', { ...shownSc(), object: r.id }));
  const ts = $derived(placesOf(f, r.envs || []) ?? []);
  const gs = $derived.by(() => { let gs = targetGroups(ts); if (gs.length > 4) { gs.sort((a, b) => b[1].length - a[1].length); gs = gs.slice(0, 3).concat([[`+${gs.length - 3} groups`, gs.slice(3).flatMap((x) => x[1])]]); } return gs; });
  // the dot of each target in order: the first `got` of the current ones have the rolling change
  const dots = $derived.by(() => { const got = lead ? lead.prog!.done : -1; let n = 0; return new Map(gs.map(([g, l]) => [g, l.map((e: Target) => { let c: string = e.st; if (got >= 0 && (c === 'current' || c === 'rolling')) { c = n < got ? 'got' : c === 'rolling' ? 'rolling' : 'pending'; n++; } return c; })])); });
  const lbl = (g: string) => g.replace(/^(region|cluster|tenant|role|namespace) /, '');
</script>

<div class="lm-dots" role="img" aria-label="{factSaid(f)}{ts.length ? `: ${envSummary(ts)}` : ''}{lead ? `, ${lead.svc} on ${lead.prog!.done}` : ''}">{#each gs as [g] (g)}<span class="lm-dg">{#if gs.length > 1}<span class="lm-dgl">{lbl(g)}</span>{/if}<span class="lm-ds">{#each dots.get(g) ?? [] as c, i (i)}<i class="lmd lmd-{c}"></i>{/each}</span></span>{/each}</div>
