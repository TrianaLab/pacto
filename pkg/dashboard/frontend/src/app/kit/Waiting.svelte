<script module lang="ts">
  // The one time bound of every load (unified audit round 1, U01, RC01): a load says what it waits for at once, and past
  // LOAD_BOUND_MS it says it takes longer than usual, names what Pacto still waits for and offers Try again and a way
  // out. Every loading state draws through this component (Waiting.test.ts holds the class check).
  import { fixture } from '../data/bootParam.ts';
  export const LOAD_BOUND_MS = 10_000;
  type W = Window & { __pactoReady?: unknown; __pactoServe?: unknown; __pactoLoad?: { got: number; total: number; done?: boolean } };
  // R4-12 (RC23): the engine's download as it arrives (boot.js __pactoLoad), in words. R13-26 (RC60): in the reader's
  // words, how far along it is ('40% downloaded'), never the engine's size in megabytes, which blames a file for the wait
  export function loadSaid(l: W['__pactoLoad'] = (window as W).__pactoLoad): string {
    if (!l || !booting()) return '';
    // R5-39: never a parenthesis inside the sentence a caller wraps in one
    if (l.done) return 'starting Pacto';
    return l.total ? `${Math.min(99, Math.floor((l.got / l.total) * 100))}% downloaded` : 'downloading Pacto';
  }
  // said: the line a progress follows, without its trailing ellipsis (R16-12): "Loading this page (40% downloaded)", never
  // "Loading this page… (40% downloaded)". The progress is said once, on this line; the late notice never repeats it.
  export const said = (say: string) => say.replace(/\s*…$/, '');
  // booting: the browser demo still starts its engine (boot.js: __pactoReady, then __pactoServe)
  export const booting = () => { const w = window as W; return !!w.__pactoReady && typeof w.__pactoServe !== 'function'; };
  // grown: the large fleet the demo was opened with (boot.js parsed it: bootParam.ts fixture)
  export const grown = () => fixture().scale;
  // waitingFor: what Pacto waits for, in words, the same on every page
  export function waitingFor(): string {
    if (!booting()) return 'the answers this page reads';
    const s = grown();
    return s ? `the Pacto engine in this tab to build the large fleet you asked for (scale ${s})` : 'the Pacto engine in this tab to start';
  }
  // usualHref: the same page on the usual fleet (the address boot.js names without any fixture switch), so a person who
  // does not want to wait has a way out
  export const usualHref = () => location.pathname + fixture().usual + location.hash;
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import { retried } from '../data/errors.ts';
  // say: the line shown at once; retry: what Try again does once the engine is up (it reloads while the engine starts)
  let { say, retry, ...rest }: { say: string; retry?: () => void; [k: `data-${string}`]: string | undefined } = $props();
  let late = $state(false);
  let load = $state(loadSaid());
  // R18-23: past two seconds the line counts the seconds it has waited, so a long start shows it moves
  let secs = $state(0);
  onMount(() => {
    const t = setTimeout(() => (late = true), LOAD_BOUND_MS), s = setInterval(() => secs++, 1000), p = () => (load = loadSaid());
    addEventListener('pacto:load-progress', p);
    return () => { clearTimeout(t); clearInterval(s); removeEventListener('pacto:load-progress', p); };
  });
  const again0 = () => { if (booting() || !retry) location.reload(); else { late = false; retry?.(); setTimeout(() => (late = true), LOAD_BOUND_MS); } };
  // R14-13 (RC60): past its bound a load joins the page's one retry (kit/oneRetry): only the first late or failed state
  // shows the notice with Try again, which retries every read waiting on the page
  import { registerRetry, carries, retryAll } from './oneRetry.svelte.ts';
  let reg = $state<{ id: number; drop: () => void } | null>(null);
  $effect(() => { if (!late) return; const r = untrack(() => registerRetry(again0)); reg = r; return () => untrack(() => { r.drop(); reg = null; }); });
  const one = $derived(!reg || carries(reg.id));
  const again = () => { if (booting()) { location.reload(); return; } retried(); retryAll(); };
</script>

<!-- a part still read is busy (aria-busy): the page has not drawn its answer while any part says it reads, so nothing
     drawn moves when the part lands (the stress spec's layout shift after drawn) -->
<div class="waiting" data-waiting aria-busy="true" {...rest}>
  <p class="more" role="status"><span class="spin" aria-hidden="true">◌</span> {load ? said(say) : say}{#if load}{' '}<span class="more" data-waiting-load>({load})</span>{/if}{#if secs >= 2}{' '}<span class="more" aria-hidden="true" data-waiting-secs>{secs} s</span>{/if}</p>
  {#if late && one}
    <p class="callout warn" role="alert" data-waiting-late>This is taking longer than usual. Pacto is still waiting for {waitingFor()}.
      <button type="button" class="btn sm" onclick={again} data-waiting-retry>Try again</button>
      {#if grown()}<a class="btn sm" href={usualHref()} data-waiting-out>Open the usual fleet</a>{:else if location.hash.split('?')[0] !== '#/'}<a class="btn sm" href="#/" data-waiting-out>Go to Home</a>{/if}
    </p>
  {/if}
</div>
