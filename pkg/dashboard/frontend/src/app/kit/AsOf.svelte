<script lang="ts">
  // R7-35 (RC34): the one 24 h stamp names its zone beside it (asof-z), the one zone name every time on the page reads
  // What renderView appends to every page header's .asof: when the answer was read, from the one as-of clock (R4-14):
  // the newest of the fleet snapshot's last poll, every page's read and every record shown this session, so two pages
  // read at the same moment say the same time and it never moves back; nothing read, no text.
  import { stampText, tzLabel } from './kit.ts';
  import { sinceText } from '../../lib/format.ts';
  import { asOfClock, noteAsOf, live } from '../../lib/live.svelte.ts';
  // sep: the header wrote words before it (a version, an owner, signed), so a separator keeps them apart (R7-35: "signed
  // as of" read as one claim)
  let { asOf, sep = false }: { asOf?: string; sep?: boolean } = $props();
  // cold test 16 C7 (15 M4): the browser demo runs on a fixed story clock, so its time is said to be demo data, never read
  // as today's
  const demo = !!(window as unknown as { __pactoReady?: unknown }).__pactoReady;
  // R4-14 (RC34): one as-of clock for every page; this page's own read only moves it forward
  $effect(() => noteAsOf(asOf));
  const newest = $derived([asOf, asOfClock()].filter(Boolean).sort((a, b) => Date.parse(b!) - Date.parse(a!))[0]);
  // a page that read nothing with a time, before the first poll, says no time
  const t = $derived(newest && (asOf || live.asOf) ? stampText(newest) : '');
  // R8-36: the separator shows only after words the header really drew; a sub snippet that drew nothing left "·  as of"
  let sepEl = $state<HTMLElement>();
  let after = $state(true);
  $effect(() => { void t; if (!sepEl) return; let n = sepEl.previousSibling, any = false; while (n && !any) { any = n.nodeType !== Node.COMMENT_NODE && !!n.textContent?.trim(); n = n.previousSibling; } after = any; });
</script>

{#if t}{' '}{#if sep}<span class="asof-sep" aria-hidden="true" bind:this={sepEl} hidden={!after}>·</span>{#if after}{' '}{/if}{/if}<!-- text diet (2026-12-29): the as-of reads relative ("as of 7 weeks ago"); its stamp and zone sit in its title and its
     accessible name, never shown by default (text-budget.mjs, rule stamp); the hidden copy is the title's own words, never a
     variant of them (vqa-detect no-name: "(stamp zone)" differed from the title "stamp zone") --><span class="asoflbl" title="{t} {tzLabel()}">as of <span class="asof-ago" data-asof>{sinceText(newest)}</span><span class="visually-hidden">{' '}<span class="asof-t">{t}</span> <span class="asof-z" data-asof-zone>{tzLabel()}</span></span>{#if demo}<span class="asof-demo" data-asof-demo title="The demo runs on a fixed clock: its times are the demo's, not today's">{' (demo data)'}</span>{/if}</span>{/if}
