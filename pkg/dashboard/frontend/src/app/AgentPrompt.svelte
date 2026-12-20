<script module lang="ts">
  // every Ask an agent drawn now, so one screen keeps exactly one (seen.v re-reads them as they come and go)
  const drawn = new Set<HTMLElement>();
  const seen = $state({ v: 0 });
</script>

<script lang="ts">
  // Ask an agent (flow audit C4): the one agent affordance, under one name. It draws only where the one rule allows it:
  // the page header (.ph), a dialog or drawer ([role=dialog]: the drill, a Fix or a removal), or a list header that
  // asks about the whole list ([data-ask]). Anywhere else (a row, a section, a fold) it draws nothing, and the "a" key
  // copies the page's prompt instead. The prompt text comes from the server's template set; the button only carries it.
  // Cold test 13 M7 and 14 M14: its accessible name is its name alone, so a search for the page's primary action never
  // finds it first; its goal is its description (title).
  import { untrack } from 'svelte';
  import { openDialog, prompts, apId, type PromptSpec } from './ui.svelte.ts';
  let { spec }: { spec: PromptSpec } = $props();
  const l = 'Ask an agent';
  const id = apId();
  let el = $state<HTMLElement>();
  // one agent entry per screen (a page, or a dialog over it): of the places the rule allows on one screen, the page
  // header's wins, else the first drawn; every other one draws nothing, so a page that adds its own beside the header's
  // never shows two (the Audit log did)
  const SLOT = '.ph, [role=dialog], [data-ask]';
  const screenOf = (x: Element) => x.closest('[role=dialog]') ?? x.closest('main .view') ?? x.closest('main') ?? document.body; /* each view of main is its own screen: a kept one sits hidden beside the one on show */
  $effect(() => { const x = el; if (!x) return; drawn.add(x); untrack(() => seen.v++); return () => { drawn.delete(x); untrack(() => seen.v++); }; });
  const on = $derived.by(() => {
    void seen.v; if (!el?.closest(SLOT)) return false;
    const mine = [...drawn].filter((x) => x.isConnected && x.closest(SLOT) && screenOf(x) === screenOf(el!)).sort((a, b) => (a.compareDocumentPosition(b) & 4 ? -1 : 1));
    return (mine.find((x) => x.closest('.ph')) ?? mine[0]) === el;
  });
  $effect(() => {
    if (!on) return;
    prompts.set(id, spec);
    return () => prompts.delete(id);
  });
</script>

<span class="ap ap-text" bind:this={el} hidden={!on || undefined}>{#if on}<button type="button" class="btn apb" data-ap-prev={id} aria-haspopup="dialog" aria-label={l} title="A prompt for your coding agent: {spec.goal}" onclick={(e) => { e.preventDefault(); e.stopPropagation(); openDialog({ kind: 'prompt', spec }); }}><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3"/><path d="m12 13 2 2-2 2M16 17h2"/></svg><span class="apl" aria-hidden="true">{l}</span></button>{/if}</span>
