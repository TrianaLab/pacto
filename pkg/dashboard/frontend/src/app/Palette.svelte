<script lang="ts">
  import { doorHref } from './kit/scope.ts';
  import { doorLinks } from './kit/docs.ts';
  import { modal } from './kit/modal.ts';
  // The command palette (Ctrl or Cmd+K, and "/"): recent first on open; a search shows one result per concept, at most
  // eight, with the rest folded under 'More results (N)'. Navigation runs here; every other command goes to the data
  // layer's palette.run.
  import { palette, closeSearch, openDialog, copyText, pathOf } from './ui.svelte.ts';
  import { agtFor, pageSpec, promptOf } from './kit/prompts.ts';
  import { SvelteSet } from 'svelte/reactivity';
  import { untrack } from 'svelte';
  import { paletteGroups, marks, kindLabel } from './palette.ts';

  const IC: Record<string, string> = { Action: 'M13 2 4 14h7l-1 8 9-12h-7z', Service: 'm12 3 8 4.5v9L12 21l-8-4.5v-9z', Contract: 'M6 3h9l3 3v15H6z|M9 9h6M9 13h6', Person: 'M4 21c1-4 4-6 8-6s7 2 8 6', Offering: 'm12 3 9 5-9 5-9-5z|m3 13 9 5 9-5', Repository: 'M5 4h11l3 3v13H5z|M9 4v6l2-1 2 1V4', Recent: 'M12 8v4l3 2' };
  const recent: string[] = JSON.parse(localStorage.getItem('pacto-recent') || '[]');
  // the query lives in palette.typed from the moment the palette opens (cold test 11 B1): keys typed before it drew are
  // already there, and no load resets it
  const q = $derived(palette.typed);
  // the highlighted result, by address, so results arriving later never move the highlight onto another row; null is the
  // default: the first result that signs or approves nothing
  let act = $state<string | null>(null);
  // an Enter on the default highlight while the search still ranks: it runs once the results for this query settle
  let waitEnter = $state(false);
  const open = new SvelteSet<string>();
  let inp: HTMLInputElement;
  let box: HTMLDivElement;

  const view = $derived.by(() => {
    const { groups, words, more, ask } = paletteGroups(q, palette.items, recent, palette.versions);
    const flat: ({ h: string; signs?: boolean } | { more: string })[] = [];
    const all = open.has('more') && more.length ? [...groups, { g: 'More results', list: more, n: more.length }] : groups;
    const rows = all.filter((g) => g.list.length).map((g, gi) => {
      const items = g.list.map((r) => ({ r, i: flat.push({ h: r.h, signs: r.signs }) - 1 }));
      return { ...g, gi, items };
    });
    const fold = more.length && !open.has('more') ? flat.push({ more: 'more' }) - 1 : -1;
    // R8-10 (RC15): the results listed, against what the fleet holds for the words (the server's total): a list cut short says so
    const shown = flat.length - (fold >= 0 ? 1 : 0) + (fold >= 0 ? more.length : 0);
    return { rows, flat, words, fold, nMore: more.length, ask, shown, cut: q.trim() && palette.total > shown ? palette.total : 0 };
  });
  const keyOf = (f: { h: string } | { more: string }) => ('h' in f ? f.h : 'more');
  // one palette rule (cold test 11 B1): a result that signs or approves is never highlighted by default, only by a move
  const cur = $derived.by(() => {
    const i = act === null ? -1 : view.flat.findIndex((f) => keyOf(f) === act);
    return i >= 0 ? i : view.flat.findIndex((f) => !('signs' in f && f.signs));
  });
  $effect(() => {
    inp.focus();
    untrack(() => {
      palette.query(palette.typed); // what was typed before the palette drew searches now; an empty query reads the decisions
      if (palette.enter) { palette.enter = false; waitEnter = true; }
    });
  });
  // Enter acts only on the results of the current query once their ranking settled
  $effect(() => {
    if (waitEnter && !palette.pending) { waitEnter = false; pick(cur); }
  });
  $effect(() => {
    box.querySelector<HTMLElement>(`#sr${cur}`)?.scrollIntoView?.({ block: 'nearest' });
  });

  function run(h: string, newTab = false) {
    if (newTab && h.startsWith('#/')) { window.open(location.pathname + location.search + h, '_blank', 'noopener'); return; }
    // R5-19, R7-11: an action that needs its object stays open and asks for it in the search ('freeze ' then the service)
    if (h.startsWith('ask:')) { palette.typed = h.slice(4); act = null; waitEnter = false; open.clear(); palette.query(palette.typed); inp.focus(); return; }
    closeSearch();
    if (!h) return;
    if (!h.startsWith('ap:')) localStorage.setItem('pacto-recent', JSON.stringify([...new Set([h, ...recent])].slice(0, 8)));
    if (h === 'ap:connect') openDialog({ kind: 'connect' });
    else if (h === 'ap:agents') openDialog({ kind: 'agents', tools: agtFor(pathOf().split('/').filter(Boolean)), page: promptOf(pageSpec()) });
    else if (h.startsWith('gloss:')) openDialog({ kind: 'glossary', term: h.slice(6) });
    else if (h === 'theme') window.dispatchEvent(new Event('pacto:theme'));
    else if (h === 'help') openDialog({ kind: 'help' });
    else if (h === 'menu:user') document.getElementById('user-btn')?.click();
    else if (h === 'ap:page') copyText(promptOf(pageSpec()).text);
    else if (h.startsWith('door:')) window.open(doorLinks()[Number(h.slice(5))]?.href, '_blank', 'noopener');
    else if (h.startsWith('scope:')) location.hash = h === 'scope:fleet' ? '#/?show=all' : '#/';
    else if (h.startsWith('#')) location.hash = doorHref(h); // R6-20: the one door rule, as every link
    else palette.run(h);
  }
  function pick(i: number, e?: KeyboardEvent | MouseEvent) {
    const f = view.flat[i];
    if (!f) return;
    if ('more' in f) { open.add(f.more); return; }
    run(f.h, !!e && (e.metaKey || e.ctrlKey));
  }
  // the palette keeps its keys (cold test 4 M11): Enter runs the result and closes it, Escape only closes it, and no key
  // typed here reaches a page shortcut behind it (Escape never opens or leaves edit mode)
  function onkeydown(e: KeyboardEvent) {
    e.stopPropagation();
    const move = (i: number) => { const f = view.flat[i]; if (f) act = keyOf(f); };
    if (e.key === 'ArrowDown') { move(Math.min(view.flat.length - 1, cur + 1)); e.preventDefault(); }
    else if (e.key === 'ArrowUp') { move(Math.max(0, cur - 1)); e.preventDefault(); }
    // Enter with nothing to open keeps the palette and selects what was typed, so the next keystroke starts again
    else if (e.key === 'Enter') { e.preventDefault(); if (act === null && palette.pending) waitEnter = true; else if (view.flat.length) pick(cur, e); else inp.select(); }
    else if (e.key === 'Escape') { e.preventDefault(); closeSearch(); }
  }
  function onclick(e: MouseEvent) {
    const t = e.target as HTMLElement;
    const sq = t.closest<HTMLElement>('[data-sq]');
    if (sq) { palette.typed = sq.dataset.sq ?? ''; act = null; waitEnter = false; open.clear(); palette.query(palette.typed); inp.focus(); return; }
    const r = t.closest<HTMLElement>('#sres [role=option][data-h], #sres [data-more]');
    if (r) pick(+r.id.slice(2), e);
  }
  const ex = $derived(palette.examples);
</script>

<div class="drawer-bg" data-sclose="1"></div><!-- svelte-ignore a11y_interactive_supports_focus, a11y_click_events_have_key_events --><div class="spal spal2" role="dialog" aria-modal="true" use:modal aria-label="Search and commands" onclick={onclick}><div class="sp-in"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg><label class="visually-hidden" for="sq">Search or run a command</label><input bind:this={inp} id="sq" type="search" role="combobox" aria-expanded="true" aria-controls="sres" aria-autocomplete="list" placeholder="Search services, teams, words or questions such as who changed prod" autocomplete="off" spellcheck="false" aria-activedescendant={cur >= 0 ? 'sr' + cur : undefined} bind:value={palette.typed} oninput={() => { act = null; waitEnter = false; open.clear(); palette.query(q); }} {onkeydown}><button type="button" class="sp-x" data-sclose="1" aria-label="Esc: close search">Esc</button></div><div bind:this={box} id="sres" role="listbox" aria-label="Results">{#each view.rows as g (g.g)}<div role="group" aria-labelledby="spg-{g.gi}" class="sp-g"><div class="sp-gh" id="spg-{g.gi}" role="presentation">{g.g}</div>{#each g.items as { r, i } (r.h)}{@const k = g.g === 'Recent' ? 'Recent' : r.k}<div role="option" id="sr{i}" aria-selected={i === cur} data-h={r.h} class="sp-r"><svg class="sp-ic" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">{#if k === 'Inferred service'}<path d="m12 3 8 4.5v9L12 21l-8-4.5v-9z" stroke-dasharray="3 2"/>{:else if k === 'External system'}<circle cx="12" cy="12" r="8"/>{:else if k === 'Team'}<circle cx="9" cy="8" r="3"/><circle cx="17" cy="9" r="2.5"/><path d="M3 20c1-4 3-6 6-6s5 2 6 6M15 14c3 0 5 2 6 5"/>{:else if k === 'Person'}<circle cx="12" cy="8" r="4"/><path d={IC.Person}/>{:else if k === 'Domain'}<rect x="3" y="3" width="8" height="8"/><rect x="13" y="3" width="8" height="8"/><rect x="3" y="13" width="8" height="8"/><rect x="13" y="13" width="8" height="8"/>{:else if k === 'Cluster'}<rect x="3" y="4" width="18" height="6" rx="1"/><rect x="3" y="14" width="18" height="6" rx="1"/>{:else if k === 'Recent'}<circle cx="12" cy="12" r="8"/><path d={IC.Recent}/>{:else}{#each (IC[k] ?? IC.Service).split('|') as d (d)}<path {d}/>{/each}{/if}</svg><span class="sp-t" title={r.t}>{#each marks(r.t, view.words) as m}{#if m.mark}<mark>{m.t}</mark>{:else}{m.t}{/if}{/each}</span><span class="sp-s" title={r.s || undefined}>{r.k === 'Term' ? r.s : kindLabel(r.k)}</span>{#if r.state}<span class="sp-chip" data-sp-state>{r.state}</span>{/if}{#if r.mine}<span class="sp-chip">mine</span>{/if}<span class="sp-k" aria-hidden="true">↵</span></div>{/each}</div>{:else}{#if view.ask}<div class="sp-empty" role="option" aria-selected="false" aria-disabled="true" data-sp-ask={view.ask.verb}><b>{view.ask.said}</b>{#if ex.service}<span>For example <button type="button" class="linkb" data-sq="{view.ask.verb} {ex.service}">{view.ask.verb} {ex.service}</button>.</span>{/if}</div>{:else if palette.pending}<div class="sp-empty" role="option" aria-selected="false" aria-disabled="true" data-sp-busy><b>Loading services and teams…</b></div>{:else if palette.failed}<div class="sp-empty" role="option" aria-selected="false" aria-disabled="true"><b>The search for “{q}” did not answer</b><span>Pacto did not answer the search of services and teams. <button type="button" class="linkb" data-sp-retry data-sq={q}>Search again</button></span></div>{:else}<div class="sp-empty" role="option" aria-selected="false" aria-disabled="true"><b>No match for “{q}”</b><span>No service, team, version or command has that name.{#if ex.service || ex.team || ex.version}{' '}Try {#if ex.service}a service such as <button type="button" class="linkb" data-sq={ex.service}>{ex.service}</button>{/if}{#if ex.service && (ex.team || ex.version)}{ex.team && ex.version ? ', ' : ' or '}{/if}{#if ex.team}a team such as <button type="button" class="linkb" data-sq={ex.team}>{ex.team}</button>{/if}{#if ex.team && ex.version}{' '}or {/if}{#if ex.version}a version such as <button type="button" class="linkb" data-sq={ex.version}>{ex.version}</button>{/if}.{/if}</span><span class="sp-fwd" data-sp-forward>Or look further: <a href="#/settings?q={encodeURIComponent(q)}" data-sclose="1">search the settings</a> or <a href="#/?glossary={encodeURIComponent(q)}" data-sclose="1">open the Glossary</a>.</span></div>{/if}{/each}{#if view.fold >= 0}<div role="option" id="sr{view.fold}" aria-selected={view.fold === cur} data-more="more" class="sp-r sp-more"><span class="sp-t">More results ({view.nMore.toLocaleString('en-US')})</span></div>{/if}</div>{#if view.cut}<p class="sp-trunc more" role="status" data-sp-trunc={view.cut}>Pacto lists the first {view.shown.toLocaleString('en-US')} of {view.cut.toLocaleString('en-US')} results. Type more of the name to narrow them.</p>{/if}<p class="sp-foot" aria-hidden="true"><span><kbd>↑</kbd><kbd>↓</kbd> move</span><span><kbd>↵</kbd> open</span><span><kbd>Ctrl ↵</kbd> new tab</span><span><kbd>Esc</kbd> close</span></p></div>
