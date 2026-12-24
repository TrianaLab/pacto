<script lang="ts">
  import { fact, factSaid, factMore, heldFigure, heldSaid } from '../../data/facts.registry.ts';
  // Versions (unified audit round 1, U07, RC06): the one versions list of a service or an offering, sorted by semantic
  // version, newest first, each saying where it runs and its state (data/api/changes.ts versionsOf). href opens a version;
  // what names what the versions are of ('engine' for an offering's engine, so they never read as interface versions).
  import { plural } from '../../kit/kit.ts';
  import type { VerRow } from '../../data/api/changes.ts';
  // used: what a running version without a named environment reads (an offering's provider version a service uses)
  // of: the service whose versions these are: its count is the served fact (pkg/facts service.versions), as Changes reads it
  let { rows, href, what = 'Versions', max = 8, more = '', used = 'runs on a target', note = '', of = '' }: { rows: VerRow[]; href: (v: string) => string; what?: string; max?: number; more?: string; used?: string; note?: string; of?: string } = $props();
  const VF = $derived(of ? fact('service.versions', { object: of }, 0) : null);
  const SAID: Record<VerRow['state'], (r: VerRow) => string> = {
    running: (r) => (r.envs.length ? `runs in ${r.envs.join(', ')}` : used),
    unpublished: (r) => `${r.envs.length ? `runs in ${r.envs.join(', ')}` : used}; no revision of it is published`,
    next: () => 'published, not running yet',
    older: () => 'published, runs nowhere',
  };
  const TONE: Record<VerRow['state'], string> = { running: 'ok', unpublished: 'warn', next: 'wait', older: 'unknown' };
</script>

<section class="sec chg-vers" aria-labelledby="vers-h"><h2 id="vers-h" class="h4">{what} <span class="more">{VF ? factSaid(VF) : heldSaid(heldFigure('versions.listed', rows))}</span></h2>{#if note}<p class="more">{note}</p>{/if}
  {#if rows.length}<ul class="rows">{#each rows.slice(0, max) as r (r.v)}<li data-ver={r.state} data-v={r.v}><span class="t1">{#if r.key}<a href={href(r.v)}>{r.v}</a>{:else}{r.v}{/if}</span><span class="s"><span class="g g-{TONE[r.state]}" aria-hidden="true">●</span> {SAID[r.state](r)}</span></li>{/each}</ul>
  {#if rows.length > max}<p class="more">{plural(VF ? factMore(VF, max) : heldFigure('versions.listed', rows.slice(max)).total, 'older version')}{#if more}: <a href={more}>see the history</a>{/if}</p>{/if}
  {:else}<p class="more">Pacto knows no version of it yet: nothing is published and no target reports one.</p>{/if}
</section>
