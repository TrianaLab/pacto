<script lang="ts">
  import { is, wordOf } from '../data/states.ts';
  // The find box (qSuggest, qGlyph, qMark, qPick, find): type-ahead over the one search index the palette reads too
  // (data/shell/search.ts, R7-11 RC15), so both boxes find the same names. R14-16 (RC84): an outside system reads as one
  // (never under a domain or a team it does not belong to), and a count the index did not answer is left out, never 0. A team or domain groups the fleet view by it; a
  // service focuses it; any other kind opens its page. Arrow keys move, Enter picks, Escape closes.
  import { searchIndex, hitHref } from '../data/shell/search.ts';
  import { plural, q } from '../kit/kit.ts';
  import { nav } from '../ui.svelte.ts';
  import { homeHref } from '../kit/scope.ts';
  import { svcLink } from '../kit/selection.ts';
  import { focusService } from './focus.svelte.ts';
  import { rankHits, searchText } from './rank.ts';
  import NoMatch from '../kit/NoMatch.svelte';
  type Hit = { key: string; kind: string; name: string; sub: string; inferred?: boolean; href: string };
  // the kinds the map does not draw open their own page (pkg/facts States entity.kind)
  const ownPage = (kind: string) => is('entity.kind', kind, 'ownPage');
  let text = $state('');
  let hits = $state<Hit[]>([]);
  let total = $state(0);
  let open = $state(false);
  let act = $state(-1);
  let msg = $state('');
  let t: ReturnType<typeof setTimeout> | undefined;
  // R7-01 (RC32): the find box's text belongs to the view it searched: a change of scope, lens or grouping (the one page
  // state, kit/scope.ts) clears it and its no-match line, so no search of the old view stays drawn over the new one
  const viewKey = $derived((void nav.hash, ['show', 'lens', 'group'].map((k) => q().get(k) ?? '').join('|')));
  let lastView = '';
  $effect(() => { const k = viewKey; if (lastView && k !== lastView) { text = ''; open = false; hits = []; msg = ''; clearTimeout(t); seq++; } lastView = k; });
  let seq = 0;
  function suggest() {
    clearTimeout(t);
    const s = text.trim();
    if (!s) { open = false; return; }
    const n = ++seq;
    t = setTimeout(async () => {
      const r = await searchIndex(searchText(s), 10).catch(() => null);
      if (n !== seq) return;
      hits = rankHits((r?.entities ?? []).map((e) => ({ key: e.key, kind: e.kind, name: e.label, href: hitHref(e), sub: e.kind === 'domain' ? (e.services != null ? `Domain · ${plural(e.services, 'service')}` : 'Domain') : e.kind === 'owner' ? ((e.services ?? e.owned) != null ? `Team · ${plural((e.services ?? e.owned)!, 'service')}` : 'Team') : e.kind === 'external' ? ['Outside system', e.owner].filter(Boolean).join(' · ') : ownPage(e.kind) ? [wordOf('entity.kind', e.kind), e.owner].filter(Boolean).join(' · ') : [e.domain, e.owner].filter(Boolean).join(' · '), inferred: e.declaration === 'inferred' })), s);
      total = r?.total ?? 0; act = hits.length ? 0 : -1; open = true; msg = r ? '' : 'Search did not answer';
    }, 150);
  }
  // Clear: the search starts again, the focus back in the box
  function clear() { text = ''; open = false; hits = []; msg = ''; clearTimeout(t); seq++; document.getElementById('q')?.focus(); }
  function pick(h: Hit) {
    text = h.name; open = false;
    if (ownPage(h.kind)) { location.hash = h.href; return; }
    if (h.kind === 'domain' || h.kind === 'owner') { const g = h.kind === 'domain' ? 'domain' : 'team'; location.hash = homeHref({ group: g, [g]: h.name }); return; }
    // a service focuses the map on it; without a map or an answer it opens
    void focusService(h.name).then((ok) => { if (ok) (document.querySelector('#mapwrap .iso-stage') as HTMLElement | null)?.focus({ preventScroll: true }); else location.hash = svcLink({ name: h.name, external: h.kind === 'external' }); });
  }
  function keydown(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') { if (!open) suggest(); else if (hits.length) act = (act + 1) % hits.length; e.preventDefault(); }
    else if (e.key === 'ArrowUp') { if (open && hits.length) act = (act - 1 + hits.length) % hits.length; e.preventDefault(); }
    else if (e.key === 'Enter') { e.preventDefault(); if (open && act >= 0) pick(hits[act]); else msg = text.trim() && !open ? 'Press the down arrow to list the matches' : ''; }
    else if (e.key === 'Escape' && open) { open = false; e.stopPropagation(); e.preventDefault(); }
  }
  const parts = (s: string) => { const i = s.toLowerCase().indexOf(text.trim().toLowerCase()); return i < 0 ? [s, '', ''] : [s.slice(0, i), s.slice(i, i + text.trim().length), s.slice(i + text.trim().length)]; };
</script>

<form class="find" id="find" role="search" onsubmit={(e) => e.preventDefault()}>
  <label class="k" for="q">Search</label>
  <span class="combo">
    <input id="q" type="text" role="combobox" aria-autocomplete="list" aria-expanded={open ? 'true' : 'false'} aria-controls="q-list" aria-activedescendant={open && act >= 0 ? 'q-opt-' + act : undefined} placeholder="Find on the map: a service, team or domain" autocomplete="off" spellcheck="false" aria-describedby="find-msg" bind:value={text} oninput={suggest} onfocus={() => text && suggest()} onblur={() => setTimeout(() => (open = false), 120)} onkeydown={keydown}>
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <ul id="q-list" class="combo-list" role="listbox" aria-label="Matching services, teams and domains" hidden={!open || !hits.length}>{#each hits as h, n (h.key)}{@const [a, m, z] = parts(h.name)}<li role="option" id="q-opt-{n}" data-n={n} aria-selected={n === act} onmousedown={(e) => { e.preventDefault(); pick(h); }}>{#if h.kind === 'domain' || h.kind === 'owner'}<span class="gl" aria-hidden="true">▦</span>{:else if h.kind === 'external'}<span class="gl" aria-label="External system"><i class="ring"></i></span>{:else if h.inferred}<span class="gl" aria-label="Inferred"><i class="inf"></i></span>{:else}<span class="gl" aria-hidden="true"><i style="--bg:var(--c-neutral)"></i></span>{/if}<span class="nm">{a}<mark>{m}</mark>{z}</span><span class="dm">{h.sub}</span></li>{/each}{#if total > hits.length}<li class="foot" role="presentation">{plural(total - hits.length, 'more match', 'more matches')}. Keep typing to narrow.</li>{/if}</ul>
  </span>
  <!-- the one no-match state of every search input (W20 RC15): it offers a search of everything for the same words -->
  <span id="find-msg" class="find-msg" aria-live="polite">{msg}</span>
  <!-- R8-25: no match draws no empty list, only the one no-match line, with Clear to start the search again -->
  {#if open && !hits.length && text.trim()}<span class="find-none" data-find-none><NoMatch q={text.trim()} where="service, team or domain on the map" /><button type="button" class="btn sm" data-find-clear onclick={clear}>Clear</button></span>{/if}
</form>
