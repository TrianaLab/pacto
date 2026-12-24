<script lang="ts">
  import { fact, factSaid, factMore, heldFigure, heldSaid } from '../../data/facts.registry.ts';
  // Versions (unified audit round 1, U07, RC06): the one versions list of a service or an offering, sorted by semantic
  // version, newest first, each saying where it runs and its state (data/api/changes.ts versionsOf). href opens a version;
  // what names what the versions are of ('engine' for an offering's engine, so they never read as interface versions).
  import { plural } from '../../kit/kit.ts';
  import type { VerRow } from '../../data/api/changes.ts';
  // used: what a running version without a named environment reads (an offering's provider version a service uses)
  // of: the service whose versions these are: its count is the served fact (pkg/facts service.versions), as Changes reads it
  // of a service, each version's state and where it runs are the server's (pkg/facts service.versionStates: a target reports
  // it or a Stage applied it), never assembled here; rows is an offering engine's list, which its own page reads
  let { rows: given = [], href, what = 'Versions', max = 8, more = '', used = 'runs on a target', note = '', of = '' }: { rows?: VerRow[]; href: (v: string) => string; what?: string; max?: number; more?: string; used?: string; note?: string; of?: string } = $props();
  // asked once the section comes into view (the bottom of a service page): a page that is not scrolled there asks nothing,
  // as a closed fold asks for no figure until it opens; with no IntersectionObserver (a test) it asks at once
  let seen = $state(typeof IntersectionObserver === 'undefined');
  function inView(el: HTMLElement) {
    if (seen) return;
    const io = new IntersectionObserver((es) => { if (es.some((e) => e.isIntersecting)) { seen = true; io.disconnect(); } }, { rootMargin: '200px' });
    io.observe(el);
    return { destroy: () => io.disconnect() };
  }
  const VF = $derived(of && seen ? fact('service.versionStates', { object: of }, max) : null);
  const rows = $derived<VerRow[]>(of ? (VF?.rows ?? []).map((x) => { const [v, state, envs] = x.split('\t'); return { v, key: state === 'unpublished' ? '' : v, envs: envs ? envs.split(',') : [], state: state as VerRow['state'] }; }) : given);
  const SAID: Record<VerRow['state'], (r: VerRow) => string> = {
    running: (r) => (r.envs.length ? `runs in ${r.envs.join(', ')}` : used),
    unpublished: (r) => `${r.envs.length ? `runs in ${r.envs.join(', ')}` : used}; no revision of it is published`,
    next: () => 'published, not running yet',
    older: () => 'published, runs nowhere',
  };
  const TONE: Record<VerRow['state'], string> = { running: 'ok', unpublished: 'warn', next: 'wait', older: 'unknown' };
</script>

<!-- a service's versions draw once the server answered them; while read or unknown the section waits, as the service page's other reads do -->
{#if of && !seen}<div class="chg-vers-at" use:inView aria-hidden="true"></div>{:else if !of || VF?.known}<section class="sec chg-vers" aria-labelledby="vers-h"><h2 id="vers-h" class="h4">{what} <span class="more">{VF ? factSaid(VF) : heldSaid(heldFigure('versions.listed', rows))}</span></h2>{#if note}<p class="more">{note}</p>{/if}
  {#if rows.length}<ul class="rows">{#each rows.slice(0, max) as r (r.v)}<li data-ver={r.state} data-v={r.v}><span class="t1">{#if r.key}<a href={href(r.v)}>{r.v}</a>{:else}{r.v}{/if}</span><span class="s"><span class="g g-{TONE[r.state]}" aria-hidden="true">●</span> {SAID[r.state](r)}</span></li>{/each}</ul>
  {#if VF ? VF.more : rows.length > max}<p class="more">{plural(VF ? factMore(VF, max) : heldFigure('versions.listed', rows.slice(max)).total, 'older version')}{#if more}: <a href={more}>see the history</a>{/if}</p>{/if}
  {:else}<p class="more">Pacto knows no version of it yet: nothing is published and no target reports one.</p>{/if}
</section>
{/if}
