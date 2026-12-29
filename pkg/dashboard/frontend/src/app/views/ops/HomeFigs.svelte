<script lang="ts">
  // The Home key figures in depth (maintainer feedback 12): one section per figure, its headline from the same selector
  // Home reads (kit/homeFigs.ts), then its breakdown by team, environment and domain, its trend over the window and the
  // list it counts. A Home figure drills here (?fig=); the way back is the crumb, never a link per panel (R7-03).
  import Fig from '../../kit/Fig.svelte';
  import LineChart from './LineChart.svelte';
  import { FIG, HOME_FIGS, LIST, breakdown, type HomeFig } from '../../kit/homeFigs.ts';
  import { matchOfCoverage } from '../../../lib/fleetHeadline.ts';
  import type { FleetMapAnswer } from '../../../lib/api.ts';
  import type { Stats } from './ops.ts';
  import FactFig from '../../kit/FactFig.svelte';
  import { fact } from '../../data/facts.registry.ts';
  import { homeScope } from '../../data/shell/home.ts';

  type Groups = NonNullable<FleetMapAnswer['groups']>;
  let { map, by, stats, labels, focus = '' }: { map: FleetMapAnswer | null; by: { team: Groups | null; environment: Groups | null; domain: Groups | null }; stats: Stats | null; labels: string[]; focus?: string } = $props();
  const TITLE: Record<HomeFig, string> = { services: 'Services', match: 'Match', complete: 'Completeness' };
  // the services headline, drawn through FactFig from the served fact Home reads (pkg/facts services)
  const FSv = $derived(fact('services', homeScope()));
  const BYS = [['team', 'By team'], ['environment', 'By environment'], ['domain', 'By domain']] as const;
  const B = $derived(stats?.buckets ?? []);
  const full = (c?: { judged?: number; fullyDescribed?: number } | null) => (c?.judged ? Math.round((100 * (c.fullyDescribed ?? 0)) / c.judged) : null);
  // the trend of each figure from the run records' coverage; the service count is not in a coverage record, so it has none
  // R12-03 (RC13): the newest bucket holds now, so with no coverage record of its own it takes the headline's figure, as the
  // Metrics page's chart does (ViewMetrics nowAt): the two never say Unknown and plotted for one figure
  const last = (i: number) => i === B.length - 1;
  const trend = $derived<Record<HomeFig, (number | null)[] | null>>({
    services: null,
    match: B.length ? B.map((b, i) => matchOfCoverage(b.coverage?.match)?.percent ?? (last(i) ? map?.match?.percent ?? null : null)) : null,
    complete: B.length ? B.map((b, i) => full(b.coverage?.contracts) ?? (last(i) ? full(map?.knowledge?.contractCompleteness) : null)) : null,
  });
  $effect(() => { if (focus) document.getElementById(`fig-${focus}`)?.scrollIntoView({ block: 'start' }); });
</script>

<section class="mfigs" aria-label="Home figures">
  {#each HOME_FIGS as id (id)}{@const f = FIG[id](map)}{@const tr = trend[id]}
    <section class="card mfig" id="fig-{id}" aria-labelledby="fig-{id}-h" data-fig-home={id}>
      <h2 class="h4" id="fig-{id}-h">{TITLE[id]}</h2>
      <p class="mfig-head"><b class="kf-n" data-fig-headline={id} data-fig={id} data-fig-scope="view" data-fig-value={id === 'services' && FSv.state === 'known' ? FSv.total : undefined}>{#if id === 'services' && FSv.state === 'known'}<FactFig f={FSv} bare />{:else}{f.value}{/if}</b> <span class="kf-l">{f.label}</span></p>
      <div class="grid g2">
        <!-- text diet: a breakdown with one value says nothing the headline does not, so it is hidden (a team's own Showing) -->
        {#each BYS.filter(([k]) => by[k] == null || breakdown(id, k, by[k]).length !== 1) as [k, l] (k)}{@const rows = breakdown(id, k, by[k])}
          <!-- R17-13: the headline counts each service once; an environment counts each place a service runs there (and each
               declared environment it does not run in), so its figures are another measure and the answer says so -->
          <Fig fig={id} question={l} answer={by[k] == null ? 'Unknown: Pacto could not read this grouping.' : !rows.length ? 'Zero groups of this kind in your view.' : k === 'environment' && id !== 'services' ? `Each environment counts every place a service runs there, so these never add up to the ${id === 'match' ? 'match' : 'completeness'} above, which counts each service once.` : undefined}>
            {#if rows.length}{@const max = Math.max(1, ...rows.map((r) => r.n ?? 0))}<ol class="bars hb" data-fig-by={k}>{#each rows as r (r.key)}<li><a href={r.href}><bdi>{r.label}</bdi></a><span class="bar"><i style="inline-size:{((r.n ?? 0) / max) * 100}%"></i></span><span class="v">{r.text}</span></li>{/each}</ol>{/if}
          </Fig>
        {/each}
        <Fig fig={id} question="Over time" answer={tr?.some((v) => v != null) ? undefined : id === 'services' ? 'The run records do not count services, so this figure has no history.' : 'The run records in this window do not carry this figure.'}>
          {#if tr?.some((v) => v != null)}<LineChart id="fig-{id}-tr" series={[{ name: TITLE[id], col: 'var(--c-accent)', pts: tr }]} {labels} />{/if}
        </Fig>
      </div>
      <p class="actions mfig-links"><a href={LIST[id][0]}>{LIST[id][1]}</a></p>
    </section>
  {/each}
</section>
