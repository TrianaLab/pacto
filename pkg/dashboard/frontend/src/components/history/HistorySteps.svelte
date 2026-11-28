<script>
  // HistorySteps (#600 P21): one page of a contract history as groups of one major and
  // minor, newest first, each a row that says how many revisions it holds, their dates
  // and their problems. One group opens at a time and shows its steps as cards, a run
  // of compatible patches folded into one, at most STEP_CAP at once. The cards are one
  // tab stop (arrows walk them); Shift+arrow picks the card you leave as A and the one
  // you land on as B, Shift+click or the Pick button picks one at a time.
  import { tick } from 'svelte';
  import { plainIds } from '../../lib/format.ts';
  import { groupModel, classOf, refName, STEP_CAP } from '../../lib/history.ts';
  import { fleetEntityUrl } from '../../lib/router.ts';
  import { formatCount } from '../../lib/format.ts';

  /** @type {{ window: import('../../lib/api.ts').HistoryWindow, open: string, offset: number, picks: { a: string, b: string }, onopen: (label: string) => void, onoffset: (n: number) => void, onpick: (name: string, side?: 'a' | 'b') => void }} */
  let { window: w, open, offset, picks, onopen, onoffset, onpick } = $props();

  // Six groups first (the page holds up to twenty); the open one always shows.
  const FIRST = 6;
  let all = $state(false);
  const every = $derived((w.groups ?? []).map((g) => ({ g, m: groupModel(g) })));
  const openAt = $derived(every.findIndex(({ g }) => g.label === open));
  const groups = $derived(all || openAt >= FIRST ? every : every.slice(0, FIRST));
  const openGroup = $derived((w.groups ?? []).find((g) => g.label === open) ?? null);
  const openSteps = $derived(openGroup?.steps ?? []);
  const off = $derived(Math.min(offset, Math.max(0, openSteps.length - 1)));
  const shown = $derived(openSteps.slice(off, off + STEP_CAP));
  let focus = $state(0);
  let list = $state();
  const jumped = $derived(w.jumped?.key ?? '');
  $effect(() => {
    // A jump lands focus on the revision it found.
    const i = shown.findIndex((s) => s.key === jumped);
    focus = i >= 0 ? i : Math.min(focus, Math.max(0, shown.length - 1));
  });
  const short = (d) => (d ? d.replace(/^sha256:/, '').slice(0, 12) : '');
  const pickOf = (s) => (picks.a === refName(s) ? 'A' : picks.b === refName(s) ? 'B' : '');

  async function walk(e, i) {
    const d = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? 1 : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? -1 : e.key === 'Home' ? -i : e.key === 'End' ? shown.length - 1 - i : 0;
    if (!d) return;
    e.preventDefault();
    const j = Math.min(shown.length - 1, Math.max(0, i + d));
    if (e.shiftKey && j !== i) { onpick(refName(shown[i]), 'a'); onpick(refName(shown[j]), 'b'); }
    focus = j;
    await tick();
    list?.querySelectorAll('.hst-card')[j]?.focus();
  }
  function click(e, s) {
    if (!e.shiftKey) return;
    e.preventDefault();
    onpick(refName(s));
  }
</script>

<ol class="hst" data-testid="history-steps">
  {#each groups as { g, m } (g.label)}
    {@const isOpen = g.label === open}
    <li class="hst-group" data-open={isOpen || undefined} data-testid="history-group">
      <div class="hst-row">
        <span class="hst-title"><bdi>{m.title}</bdi></span>
        <span class="t-meta">{m.words}{#if m.from}{' · '}{m.from}{#if m.to !== m.from}{' – '}{m.to}{/if}{/if}</span>
        {#if m.breaking}<span class="hst-x t-err">✕ {formatCount(m.breaking)} breaking</span>{/if}
        {#if m.held}<span class="hst-x t-warn">▲ {formatCount(m.held)} held</span>{/if}
        {#if m.unknown}<span class="hst-x t-unknown">? {formatCount(m.unknown)} unknown</span>{/if}
        <button type="button" class="btn btn-sm btn-ghost hst-toggle" aria-expanded={isOpen} onclick={() => onopen(isOpen ? '' : g.label)}>{isOpen ? 'Collapse' : 'Expand'}<span class="visually-hidden"> {g.label}</span></button>
      </div>
      {#if isOpen}
        <ul class="hst-cards" bind:this={list} aria-label={`Revisions of ${g.label}`}>
          {#each shown as s, i (s.key)}
            {@const c = classOf(s.class)}
            {@const p = pickOf(s)}
            <li class="hst-step" data-class={s.class} data-picked={p || undefined} data-jumped={s.key === jumped || undefined} data-testid="history-step">
              <a class="hst-card" href={fleetEntityUrl('revision', s.key)} tabindex={i === focus ? 0 : -1} onkeydown={(e) => walk(e, i)} onclick={(e) => click(e, s)} onfocus={() => { focus = i; }}>
                {#if s.folded}
                  <b>{formatCount(s.folded)} compatible revisions</b>
                  <span class="t-meta">{s.version || plainIds(s.key)} – {s.through?.version || plainIds(s.through?.key)}</span>
                {:else}
                  <b>{s.version || plainIds(s.key)}</b>
                  {#if s.at}<span class="t-meta">{s.at.slice(0, 10)}</span>{/if}
                  {#if s.digest}<span class="hst-dig">{short(s.digest)}</span>{/if}
                {/if}
                <span class="hst-cls t-{c.tone}"><span aria-hidden="true">{c.glyph}</span> {c.word}</span>
                {#if s.reason}<span class="hst-reason" title={s.reason}>{s.reason}</span>{/if}
                {#if p}<span class="hst-pick">picked as {p}</span>{/if}
              </a>
              <button type="button" class="btn btn-sm hst-pickbtn" tabindex="-1" onclick={() => onpick(refName(s))} aria-label={`A/B: pick ${s.version || s.key} to compare`}>A/B</button>
            </li>
          {/each}
        </ul>
        {#if openSteps.length > STEP_CAP}
          <div class="hst-pager t-meta">
            {formatCount(off + 1)}–{formatCount(off + shown.length)} of {formatCount(openSteps.length)}
            <button type="button" class="btn btn-sm" disabled={off === 0} onclick={() => onoffset(Math.max(0, off - STEP_CAP))}>Newer</button>
            <button type="button" class="btn btn-sm" disabled={off + STEP_CAP >= openSteps.length} onclick={() => onoffset(off + STEP_CAP)}>Older</button>
          </div>
        {/if}
      {/if}
    </li>
  {:else}
    <li class="t-meta">No revision matches these filters.</li>
  {/each}
</ol>
{#if groups.length < every.length}
  <button type="button" class="btn btn-sm hst-more" onclick={() => { all = true; }} data-testid="history-more-groups">Show {formatCount(every.length - groups.length)} more {every.length - groups.length === 1 ? 'group' : 'groups'} on this page</button>
{/if}

<style>
  .hst-card b { overflow-wrap: anywhere; min-inline-size: 0; }
  .hst { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .hst-group { border: 1px solid var(--c-border); border-radius: var(--radius-sm); padding: var(--sp-1) var(--sp-3); min-inline-size: 0; }
  .hst-row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); min-inline-size: 0; }
  .hst-title { font-weight: 600; overflow-wrap: anywhere; min-inline-size: 0; }
  .hst-x { font-size: var(--text-sm); white-space: nowrap; }
  .hst-toggle { margin-inline-start: auto; }
  .hst-cards { list-style: none; margin: var(--sp-2) 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 11rem), 1fr)); gap: var(--sp-2); }
  .hst-step { display: flex; flex-direction: column; gap: var(--sp-1); min-inline-size: 0; }
  .hst-card { display: flex; flex-direction: column; gap: 2px; padding: var(--sp-2); border: 1px solid var(--c-border); border-radius: var(--radius-sm); color: var(--c-text); text-decoration: none; min-inline-size: 0; flex: 1; }
  .hst-card:hover { background: var(--c-surface-hover); }
  .hst-step[data-picked] .hst-card { border-color: var(--c-accent); }
  .hst-step[data-jumped] .hst-card { outline: 2px solid var(--c-accent-border); }
  .hst-step[data-class="breaking"] .hst-card { border-inline-start: 3px solid var(--c-err); }
  .hst-dig { font-family: var(--font-mono, monospace); font-size: var(--text-xs); color: var(--c-text-2); overflow-wrap: anywhere; }
  .hst-cls, .hst-pick { font-size: var(--text-sm); }
  .hst-pick { color: var(--c-accent); font-weight: 600; }
  .hst-reason { font-size: var(--text-xs); color: var(--c-text-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .hst-pickbtn { align-self: flex-start; }
  .hst-more { align-self: flex-start; }
  .hst-pager { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: center; padding-block-end: var(--sp-2); }
  .t-err { color: var(--c-err); }
  .t-warn { color: var(--c-warn); }
  .t-ok { color: var(--c-ok); }
  .t-unknown, .t-neutral { color: var(--c-text-2); }
</style>
