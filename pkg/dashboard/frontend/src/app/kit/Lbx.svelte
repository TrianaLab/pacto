<script module lang="ts">
  // One listbox open at a time on the page.
  let closeOpen: (() => void) | null = null;
</script>

<script lang="ts">
  // lbx(): one listbox for every filter, searchable, single or multi (checkboxes), the same look everywhere.
  // Single: choosing applies. Multi: Space or click toggles, "Only this" (a click, or Enter on the row the keyboard is on, where it shows) picks one, "Select all matching" takes
  // every visible match, and Enter, Esc or a click outside applies what is ticked: closing never discards a choice (U38). Values go to the URL as one
  // comma-separated parameter; "Everything" clears it.
  import NoMatch from './NoMatch.svelte';
  import { tick, type Snippet } from 'svelte';
  import { nav } from '../ui.svelte.ts';
  import { lbxSel, lbxSummary, lbxGo } from './kit.ts';
  import { queryWords, inName } from './match.ts';
  import { popRoom } from './ovm.ts';
  type Opt = [value: string, label: string, count?: string | number | null];
  type Props = {
    id: string; key: string; label: string; groups: [group: string, opts: Opt[]][]; multi?: boolean; sel?: string[]; all?: string; allV?: string;
    cls?: string; btnCls?: string; popCls?: string; qCls?: string; ph?: string; sum?: Snippet; after?: Snippet;
  };
  let { id, key, label, groups, multi = false, sel: selProp, all, allV, cls = '', btnCls = '', popCls = '', qCls = '', ph, sum, after }: Props = $props();

  const sel = $derived(selProp ?? (nav.hash, lbxSel(key)));
  const flat = $derived(groups.flatMap((g) => g[1]));
  const names = $derived(sel.map((v) => flat.find((x) => x[0] === v)?.[1] || v.replace(/^inst:/, '')));
  // the options as the listbox numbers them: "Everything" first, then each non-empty group's options
  const rows = $derived.by(() => {
    let n = 1;
    return groups.filter(([, L]) => L.length).map(([g, L]) => ({ g, opts: L.map(([v, l, c]) => ({ id: `${id}-o${n++}`, v, l, c, text: l + (c != null ? ` ${c}` : '') + (multi ? 'Only this' : '') })) }));
  });

  let open = $state(false);
  let query = $state('');
  let picked = $state<Set<string> | null>(null); // a multi selection not applied yet
  let navKeys = $state(false);
  let active = $state('');
  let popStyle = $state('');
  let box: HTMLSpanElement;
  let btn: HTMLButtonElement;
  let pop: HTMLDivElement | undefined;
  let input: HTMLInputElement;

  const s2 = $derived(query.trim().toLowerCase());
  // R5-19 (RC15): the one search rule (kit/match.ts): words in any order, hyphens as spaces, the aliases people type
  const shown = (text: string) => !s2 || queryWords(s2).every((w) => inName(text, w));
  const isSel = (v: string) => (picked ? picked.has(v) : sel.includes(v));
  const everySel = $derived(picked ? picked.size === 0 : allV ? sel.includes(allV) : !sel.length);
  const visible = $derived([...(s2 ? [] : [`${id}-o0`]), ...rows.flatMap((r) => r.opts.filter((o) => shown(o.text)).map((o) => o.id))]);

  function place() {
    if (!open) return;
    const r = btn.getBoundingClientRect(); const vw = document.documentElement.clientWidth; const w = Math.min(352, vw - 16); const right = box.classList.contains('show-f');
    const p = popRoom(r, pop ? pop.scrollHeight : 160);
    popStyle = `position: fixed; top: ${p.top}px; left: ${Math.max(8, Math.min(right ? r.right - w : r.left, vw - 8 - w))}px; right: auto; inline-size: ${w}px; max-block-size: ${p.maxH}px; overflow-y: auto;`;
  }
  function setOpen(on: boolean, apply = true) {
    if (on === open) return;
    if (!on && multi && apply && picked) return applyPicked();
    if (!on) picked = null;
    open = on;
    if (on) {
      if (closeOpen) closeOpen();
      closeOpen = () => setOpen(false);
      query = '';
      active = `${id}-o0`;
      tick().then(() => { place(); input.focus(); });
    } else if (closeOpen) closeOpen = null;
  }
  function go(vals: string[]) {
    picked = null;
    open = false;
    closeOpen = null;
    lbxGo(key, vals);
    btn.focus({ preventScroll: true });
  }
  function applyPicked() {
    const v = flat.map((x) => x[0]).filter((x) => picked?.has(x));
    picked = null;
    if (v.join(',') === sel.join(',')) { open = false; closeOpen = null; return; }
    go(v);
  }
  function toggle(oid: string) {
    if (oid === `${id}-o0`) return go(allV ? [allV] : []);
    const o = rows.flatMap((r) => r.opts).find((x) => x.id === oid)!;
    if (!multi) return go([o.v]);
    const p = new Set(picked ?? sel.filter((v) => v !== allV));
    if (p.has(o.v)) p.delete(o.v); else p.add(o.v);
    picked = p;
  }
  function selectAll() {
    const p = new Set(picked ?? sel.filter((v) => v !== allV));
    for (const o of rows.flatMap((r) => r.opts)) if (visible.includes(o.id)) p.add(o.v);
    picked = p;
  }
  function onfilter() { active = visible[0] ?? ''; }
  function keydown(e: KeyboardEvent) {
    const cur = visible.indexOf(active);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      active = visible[Math.max(0, Math.min(visible.length - 1, cur + (e.key === 'ArrowDown' ? 1 : -1)))] ?? '';
      document.getElementById(active)?.scrollIntoView?.({ block: 'nearest' });
    } else if (e.key === ' ' && multi && active && navKeys) { e.preventDefault(); toggle(active); }
    else if (e.key === 'Enter') {
      e.preventDefault();
      if (multi && picked) applyPicked();
      else if (active && !multi) toggle(active);
      else if (active && multi) { if (active === `${id}-o0`) toggle(active); else go([rows.flatMap((r) => r.opts).find((x) => x.id === active)!.v]); }
      else setOpen(false);
    } else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); setOpen(false); btn.focus({ preventScroll: true }); }
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') navKeys = true; else if (e.key.length === 1 && e.key !== ' ') navKeys = false;
  }
  function optClick(e: MouseEvent, oid: string) {
    if ((e.target as Element).closest('[data-only]')) return go([rows.flatMap((r) => r.opts).find((x) => x.id === oid)!.v]);
    toggle(oid);
  }
  function outside(e: MouseEvent) { if (open && !box.contains(e.target as Node)) setOpen(false); }
  const keepFocus = (e: MouseEvent) => e.preventDefault(); // focus stays in the search field, so Enter and Space keep working
</script>

<svelte:document onclick={outside} onscrollcapture={place} />
<svelte:window onresize={place} />
<span class="lbx {cls}" data-lbx={id} data-key={key} data-multi={multi ? '1' : undefined} data-sel={sel.join(',')} data-dirty={picked ? '1' : undefined} bind:this={box}><button type="button" class="btn lbx-btn {btnCls}" aria-haspopup="listbox" aria-expanded={open ? 'true' : 'false'} aria-controls="{id}-pop" bind:this={btn} onclick={() => setOpen(!open)}>{#if sum}{@render sum()}{:else}{label}: <b>{lbxSummary(names, all)}</b>{/if} <span aria-hidden="true">▾</span></button>{@render after?.()}
  <div class="lbx-pop {popCls}" id="{id}-pop" bind:this={pop} hidden={!open} style={popStyle || undefined}><input type="search" class="lbx-q {qCls}" placeholder={ph || 'Find'} aria-label={ph || 'Find ' + label.toLowerCase()} aria-controls="{id}-lb" aria-activedescendant={open ? active : ''} autocomplete="off" spellcheck="false" data-nav={navKeys ? '1' : undefined} bind:this={input} bind:value={query} oninput={onfilter} onkeydown={keydown}>{#if multi}<button type="button" class="btn sm lbx-all" hidden={!s2 || !visible.length} onmousedown={keepFocus} onclick={selectAll}>Select all matching</button>{/if}
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <ul class="lbx-lb" id="{id}-lb" role="listbox" tabindex="0" aria-label={label} aria-multiselectable={multi ? 'true' : undefined} aria-describedby={multi ? `${id}-how` : undefined} onmousedown={keepFocus} onfocusin={() => input.focus()}><li role="option" id="{id}-o0" data-v={allV || ''} data-every="1" class="lbx-every{open && active === `${id}-o0` ? ' act' : ''}" aria-selected={everySel} hidden={!!s2} onclick={(e) => optClick(e, `${id}-o0`)}>{all || 'Everything'}</li>{#each rows as r (r.g + r.opts[0].id)}{#if r.g}<li role="presentation" class="lbx-g" hidden={!r.opts.some((o) => shown(o.text))}>{r.g}</li>{/if}{#each r.opts as o (o.id)}<li role="option" id={o.id} data-v={o.v} aria-selected={isSel(o.v)} class={open && active === o.id ? 'act' : undefined} hidden={!shown(o.text)} onclick={(e) => optClick(e, o.id)}>{#if multi}<span class="lbx-ck" aria-hidden="true"></span>{/if}<span class="lbx-l">{o.l}</span>{#if o.c != null}{' '}<span class="more">{o.c}</span>{/if}{#if multi}<span class="lbx-only" data-only="1" aria-hidden="true">Only this</span>{/if}</li>{/each}{/each}</ul><!-- M-SH1: the one no-match state, with its next step (a search of everything), drawn only when nothing matches -->{#if !visible.length}<div class="lbx-none"><NoMatch q={query} where="option" /></div>{/if}{#if multi}<!-- R5-36 (RC66): "Only this" has a keyboard path, said where the listbox is: Enter picks only the highlighted row --><p class="more lbx-how" id="{id}-how">Space ticks a row; Enter or Only this picks only that row.</p>{/if}</div></span>
