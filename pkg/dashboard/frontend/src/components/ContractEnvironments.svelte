<script>
  // The contract page's Environments and values fold (#600 P19, audit G5): each declared
  // environment as a card, filtered by lifetime or expiry and paged at twenty (envf,
  // envp); then "Which values does each environment set?", a CSS grid of configuration
  // keys by environment whose cells are marks with a glyph and a word: set by the
  // environment's file, the schema default, not set, a secret (never its value) or
  // unknown when the file could not be read. Past eight environments the temporary ones
  // aggregate into one line that opens them as cards. The grid pages its rows at fifty
  // (mkp) and as many environment columns as its width holds (mep), so it never scrolls
  // sideways; its header row stays in view while the rows scroll. Its accessible table
  // is behind Search / table view.
  import Figure from './figure/Figure.svelte';
  import EnvironmentList from './EnvironmentList.svelte';
  import SegFilter from './SegFilter.svelte';
  import Pager from './Pager.svelte';
  import TableToggle from './TableToggle.svelte';
  import { configKeys, cellOf, matrixColumns, matrixView, columnsPerPage, envFilter, CELL } from '../lib/contractValues.ts';
  import { hashParam, hashHref } from '../lib/hashQuery.svelte.ts';
  import { clientPage, urlInt } from '../lib/paging.ts';
  import { formatCount, countOf } from '../lib/format.ts';

  let { revision, asOf = '' } = $props();
  const envs = $derived(revision.environments?.items ?? []);
  const rows = $derived(configKeys(revision.configurations?.items ?? []));
  const f = $derived(hashParam('envf'));
  const listed = $derived(clientPage(envFilter(envs, f), urlInt(hashParam('envp')), 20));
  const count = (k) => envFilter(envs, k).length;
  const cols = $derived(matrixColumns(envs));
  let width = $state(0);
  const per = $derived(columnsPerPage(width));
  const mx = $derived(matrixView(rows, cols.columns, urlInt(hashParam('mkp')), urlInt(hashParam('mep')), per));
  const KEY_WORDS = { file: "Set by the environment's values file", default: 'The schema default applies', unset: 'Not set, and the schema has no default', secret: 'A secret: its value is never read or shown', unknown: 'Unknown: the values file could not be read' };
  const KEY = Object.entries(KEY_WORDS).map(([k, label]) => ({ glyph: CELL[k].glyph, label }));
  const summary = $derived(`${countOf(rows.length, 'key')} across ${countOf(cols.columns.length, 'environment')}${cols.temporary ? `; ${countOf(cols.temporary, 'temporary environment')} counted apart` : ''}.`);
  const ENV_FIELDS = ['name', 'file', 'offering.ref', 'offering.compatibility', 'offering.values', 'lifetime', 'expires', 'owner.team', 'owner.dri', 'owner.contacts[].type', 'owner.contacts[].value', 'owner.contacts[].purpose'].map((x) => `environments[].${x}`).join(' ');
</script>

<div class="ce" data-field="{ENV_FIELDS} ProductRevisionDetail:environments.count ProductRevisionDetail:environments.items ProductRevisionDetail:environments.total ProductRevisionDetail:environments.truncated ProductRevisionDetail:environments.failed ProductRevisionDetail:environments.skipped ProductRevisionDetail:environments.unverified">
  <SegFilter key="envf" label="Environments by lifetime" testid="environment-filter" options={[
    { value: '', label: 'All', count: envs.length },
    { value: 'persistent', label: 'Persistent', count: count('persistent') },
    { value: 'temporary', label: 'Temporary', count: count('temporary') },
    { value: 'expired', label: '▲ Expired', count: count('expired') },
  ]} />
  <EnvironmentList items={listed.items} {asOf} />
  <Pager page={listed.page} href={(o) => hashHref({ envp: o || null })} noun="environments" label="Environment pages" testid="environment-pager" count={listed.items.length} />
  {#if revision.environments?.truncated}<p class="ce-note">The dashboard holds {formatCount(revision.environments.count)} of {formatCount(revision.environments.total)} environments.</p>{/if}

  {#if rows.length && cols.columns.length}
    <Figure id="env-values" testid="environment-matrix" question="Which values does each environment set?" alt={summary} key={KEY}>
      {#snippet stage()}
        <div class="mx-wrap" bind:clientWidth={width}>
          <!-- svelte-ignore a11y_no_noninteractive_tabindex (its rows scroll inside the box; focus lets a keyboard reader scroll them) -->
          <div class="mx-scroll" role="region" aria-label="Values by key and environment" tabindex="0">
            <div class="mx" style:--mx-cols={mx.columns.length} aria-hidden="true" data-testid="environment-matrix-grid">
              <span class="mx-h mx-corner">Key</span>
              {#each mx.columns as e (e.name)}<span class="mx-h" title={e.name}><bdi>{e.name}</bdi>{#if e.expired}<span class="mx-x"> ▲ expired</span>{/if}</span>{/each}
              {#each mx.rows as k (`${k.block}/${k.key}`)}
                <span class="mx-k" title={k.key}><bdi>{k.key}</bdi></span>
                {#each mx.columns as e (e.name)}{@const c = cellOf(e, k)}<span class="mx-c" data-cell={c.state} title={c.title}><span class="mx-g">{CELL[c.state].glyph}</span><span class="mx-w">{CELL[c.state].word}</span></span>{/each}
              {/each}
            </div>
          </div>
        </div>
      {/snippet}
      {#snippet caption()}{summary}{/snippet}
    </Figure>
    <div class="mx-pagers">
      <Pager page={mx.rowPage} href={(o) => hashHref({ mkp: o || null })} noun="keys" label="Key pages" testid="matrix-key-pager" count={mx.rows.length} />
      <Pager page={mx.colPage} href={(o) => hashHref({ mep: o || null })} noun="environments" label="Environment columns" testid="matrix-env-pager" count={mx.columns.length} />
    </div>
    {#if cols.temporary}
      <p class="ce-note" data-testid="environment-temporary"><a href={hashHref({ envf: 'temporary', envp: null, section: 'environments' })}>{countOf(cols.temporary, 'temporary environment')}{cols.expired ? `, ${formatCount(cols.expired)} expired` : ''}</a> are counted apart; open them as cards.</p>
    {/if}
    <TableToggle count={rows.length} testid="environment-matrix-table">
      <table class="mx-table">
        <caption>Values by key and environment, keys {formatCount(mx.rowPage.offset + 1)} to {formatCount(mx.rowPage.offset + mx.rows.length)}</caption>
        <thead><tr><th scope="col">Key</th>{#each mx.columns as e (e.name)}<th scope="col">{e.name}</th>{/each}</tr></thead>
        <tbody>
          {#each mx.rows as k (`${k.block}/${k.key}`)}
            <tr><th scope="row">{k.block}: {k.key}</th>{#each mx.columns as e (e.name)}<td>{cellOf(e, k).title}</td>{/each}</tr>
          {/each}
        </tbody>
      </table>
    </TableToggle>
  {/if}
</div>

<style>
  .ce { display: flex; flex-direction: column; gap: var(--sp-3); min-inline-size: 0; }
  .ce-note { margin: 0; font-size: var(--text-sm); color: var(--c-text-3); overflow-wrap: anywhere; }
  .mx-wrap { min-inline-size: 0; inline-size: 100%; }
  .mx-scroll { max-block-size: 28rem; overflow-y: auto; overflow-x: hidden; min-inline-size: 0; }
  .mx { display: grid; grid-template-columns: minmax(0, 10rem) repeat(var(--mx-cols), minmax(0, 1fr)); min-inline-size: 0; font-size: var(--text-sm); }
  .mx > span { padding: var(--sp-1); border-block-end: 1px solid var(--c-border); min-inline-size: 0; overflow-wrap: anywhere; container-type: inline-size; }
  .mx-h { position: sticky; inset-block-start: 0; z-index: 1; background: var(--c-surface); color: var(--c-text-2); font-weight: 600; }
  .mx-x { color: var(--c-warn); font-weight: 400; }
  .mx-k { color: var(--c-text); font-family: var(--font-mono, monospace); }
  .mx-c { display: flex; gap: 0 var(--sp-2); align-items: baseline; flex-wrap: wrap; color: var(--c-text-2); }
  .mx-c[data-cell="default"], .mx-c[data-cell="unset"] { color: var(--c-text-3); }
  .mx-c[data-cell="unknown"] { color: var(--c-text-3); font-style: italic; }
  .mx-g { font-weight: 600; }
  @container (inline-size < 4.5rem) { .mx-w { display: none; } }
  .mx-pagers { display: flex; flex-direction: column; gap: var(--sp-1); }
  .mx-table { inline-size: 100%; }
  .mx-table th, .mx-table td { overflow-wrap: anywhere; }
</style>
