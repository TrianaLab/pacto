<script lang="ts">
  // Home's first-run state (#706 4.1, 5.2): an empty or small fleet lists the first-run steps of the one task registry
  // (pkg/tasks rows marked home: first-run, so CLI help, MCP and docs say the same words) and the three starting points of
  // GET /api/door, each with its monthly estimate and its one command, under the spending budget. A step with a page shows
  // its command in the link's title (one line a row); one with none shows the command. primary: the first step is Home's
  // one next action, when To decide holds nothing.
  import { FIRST_RUN, readBudget, readDoors, type DoorAnswer } from '../../data/shell/home.ts';
  import Waiting from '../../kit/Waiting.svelte';
  let { primary = false }: { primary?: boolean } = $props();
  // undefined while reading, null when it cannot be read: unknown, never an empty list
  let budget = $state<number | null | undefined>(undefined);
  let doors = $state<DoorAnswer[] | null | undefined>(undefined);
  $effect(() => { let on = true; void readBudget().then((b) => { if (!on) return; budget = b; return readDoors(b); }).then((d) => { if (on && d !== undefined) doors = d; }); return () => { on = false; }; });
  // the starting points by the glossary's labels (pkg/glossary starting-point)
  const START: Record<string, string> = { laptop: 'Laptop', 'free-cloud': 'Free cloud', credits: 'Credits' };
  const money = (n: number, cur: string) => `${n} ${cur}/month`;
  // the step that sets the spending budget carries the budget as its chip (one line plus one chip a row)
  const BUDGET_STEP = 'Set a spending budget';
  const cost = (e: DoorAnswer['doors'] extends (infer D)[] | null ? D : never) => (e.estimate.unknown?.length ? 'cost unknown' : money(e.estimate.monthly, e.estimate.currency));
</script>

<section class="card first-run" id="first-run" data-home-block="first-run" aria-labelledby="fr-h">
  <h2 id="fr-h" class="h4">Start</h2>
  <ol class="rows" data-fr-steps>{#each FIRST_RUN as s, i (s.name)}<li data-fr-step={s.name}>{#if s.page}<a class={i === 0 && primary ? 'btn primary' : 't1'} href={s.page} title={s.cli ? `Or from a terminal: ${s.cli}` : undefined}>{s.name}</a>{:else}<span class="t1">{s.name}</span>{#if s.cli}{' '}<code class="mono">{s.cli}</code>{/if}{/if}{#if s.name === BUDGET_STEP && budget !== undefined && doors !== undefined}{' '}<span class="chip" data-fr-budget>{budget === null ? 'not set' : money(budget, doors?.[0]?.currency ?? '')}</span>{/if}</li>{/each}</ol>
  <h3 class="h4">Starting points</h3>
  <!-- the budget is in the currency the starting points are priced in (pkg/door Currency) -->
  {#if budget === undefined || doors === undefined}<Waiting say="Reading the starting points and the spending budget…" />{:else if doors === null}<p class="more" data-fr-doors-unknown>Pacto cannot read the starting points here, so what each costs is unknown.</p>
  {:else if doors}<ul class="rows" data-fr-doors>{#each doors as a (a.where)}{@const d = a.doors?.[0]}<li data-fr-door={a.where}><b>{START[a.where] ?? a.where}</b>{#if d}{' '}<code class="mono">{d.primary}</code>{' '}<span class="chip">{cost(d)}</span>{:else}{' '}<span class="chip muted">over the budget</span>{/if}</li>{/each}</ul>{/if}
</section>
