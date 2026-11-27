<script>
  // The links between domains (#600 P25), under the fleet map grouped by domain: where
  // the Domains list went when it folded into Home (amendment 2026-11-25i). It reads the
  // map's own ribbons, so its counts are the map's. Links with problems come first as
  // chips (the problem count beside the arrow, never on a line crossing), then the
  // strongest links as bars; every label keeps its full text in its title, and each
  // opens the calling domain's page. The table view lists every link. External systems
  // are no domain and stay out.
  import { fleetEntityUrl } from '../lib/router.ts';
  import { countOf, formatCount } from '../lib/format.ts';
  import { STATE_GLYPH } from '../lib/status.ts';
  import TableToggle from './TableToggle.svelte';

  /** @type {{ answer: import('../lib/api').FleetMapAnswer }} */
  let { answer } = $props();
  const SHOWN = 6;
  const OUT = new Set(['external', 'other']);
  const links = $derived.by(() => {
    const gs = answer.groups ?? [];
    return (answer.ribbons ?? []).flatMap((r) => {
      const a = gs[r.from], b = gs[r.to];
      if (!a || !b || OUT.has(a.kind) || OUT.has(b.kind)) return [];
      const bad = r.problems ?? 0;
      const words = `${a.label} → ${b.label}: ${countOf(r.total, 'dependency', 'dependencies')}${bad ? `, ${formatCount(bad)} with problems` : ''}`;
      const end = a.kind === 'domain' ? a : b.kind === 'domain' ? b : null;
      return [{ a, b, n: r.total, bad, words, href: end ? fleetEntityUrl('domain', end.key) : '' }];
    });
  });
  const bad = $derived(links.filter((l) => l.bad).sort((x, y) => y.bad - x.bad || y.n - x.n).slice(0, SHOWN));
  const strong = $derived([...links].sort((x, y) => y.n - x.n).slice(0, SHOWN));
  const most = $derived(Math.max(1, ...strong.map((l) => l.n)));
</script>

<!-- One text box per name pair, so a long pair wraps inside it and never sits close beside another box. -->
{#snippet arrow(l)}<span class="dl-pair"><bdi>{l.a.label}</bdi> → <bdi>{l.b.label}</bdi></span>{/snippet}
{#snippet chip(l)}<span class="dl-err" aria-hidden="true">{STATE_GLYPH.err}</span>{@render arrow(l)}<span class="visually-hidden">{', '}</span><span class="dl-n">{formatCount(l.bad)}<span class="visually-hidden">{' '}with problems</span></span>{/snippet}

{#if links.length}
  <div class="dl" data-testid="domain-links">
    <section class="dl-col" aria-labelledby="dl-bad-h">
      <h3 id="dl-bad-h" class="t-label">Links with problems</h3>
      {#if bad.length}
        <ul class="dl-chips">
          {#each bad as l (`${l.a.key}>${l.b.key}`)}
            <li>
              {#if l.href}<a class="dl-chip" href={l.href} title={l.words}>{@render chip(l)}</a>
              {:else}<span class="dl-chip" title={l.words}>{@render chip(l)}</span>{/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p class="t-meta">No link between domains carries a known problem.</p>
      {/if}
    </section>
    <section class="dl-col" aria-labelledby="dl-strong-h">
      <h3 id="dl-strong-h" class="t-label">Strongest links</h3>
      <ol class="dl-bars">
        {#each strong as l (`${l.a.key}>${l.b.key}`)}
          <li>
            {#if l.href}<a class="dl-name" href={l.href} title={l.words}>{@render arrow(l)}</a>{:else}<span class="dl-name" title={l.words}>{@render arrow(l)}</span>{/if}
            <span class="dl-bar" aria-hidden="true"><i style="width: {Math.round((l.n / most) * 100)}%"></i></span>
            <span class="t-meta dl-n">{formatCount(l.n)}</span>
          </li>
        {/each}
      </ol>
    </section>
    {#if answer.ribbonsTruncated}<p class="t-meta dl-note">The smallest links are left out: a map keeps at most 2,000.</p>{/if}
    <div class="dl-table">
      <TableToggle count={links.length} testid="domain-links-table">
        <div class="data-scroll"><table class="data-table">
          <caption class="visually-hidden">Links between domains</caption>
          <thead><tr><th scope="col">From</th><th scope="col">To</th><th scope="col">Dependencies</th><th scope="col">With problems</th></tr></thead>
          <tbody>
            {#each links as l (`${l.a.key}>${l.b.key}`)}
              <tr>
                <td data-label="From">{#if l.a.kind === 'domain'}<a href={fleetEntityUrl('domain', l.a.key)}><bdi>{l.a.label}</bdi></a>{:else}<bdi>{l.a.label}</bdi>{/if}</td>
                <td data-label="To">{#if l.b.kind === 'domain'}<a href={fleetEntityUrl('domain', l.b.key)}><bdi>{l.b.label}</bdi></a>{:else}<bdi>{l.b.label}</bdi>{/if}</td>
                <td data-label="Dependencies">{formatCount(l.n)}</td>
                <td data-label="With problems">{formatCount(l.bad)}</td>
              </tr>
            {/each}
          </tbody>
        </table></div>
      </TableToggle>
    </div>
  </div>
{/if}

<style>
  .dl { display: grid; gap: var(--sp-2) var(--sp-4); grid-template-columns: repeat(auto-fit, minmax(min(100%, 18rem), 1fr)); min-inline-size: 0; }
  .dl-col { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .dl-col h3, .dl-col p { margin: 0; }
  .dl-chips { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-2); }
  .dl-chip { display: inline-flex; align-items: center; gap: var(--sp-2); max-inline-size: 100%; min-block-size: 24px; padding: 0 var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-pill); background: var(--c-surface); overflow-wrap: anywhere; }
  .dl-err { color: var(--c-err); }
  .dl-pair { min-inline-size: 0; overflow-wrap: anywhere; }
  .dl-bars { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .dl-bars li { display: grid; grid-template-columns: minmax(0, 2fr) minmax(3rem, 1fr) max-content; gap: var(--sp-2); align-items: center; min-block-size: 24px; }
  .dl-name { overflow-wrap: anywhere; }
  .dl-bar { block-size: var(--sp-2); border-radius: var(--radius-pill); background: var(--c-surface-inset); overflow: hidden; }
  .dl-bar i { display: block; block-size: 100%; background: var(--c-accent); }
  .dl-n { font-variant-numeric: tabular-nums; }
  .dl-note, .dl-table { grid-column: 1 / -1; margin: 0; }
  @media (pointer: coarse) { .dl-chip, .dl-bars li { min-block-size: 44px; } }
</style>
