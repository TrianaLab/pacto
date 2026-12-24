<script module lang="ts">
  // The one time bound of every load (unified audit round 1, U01, RC01): a load says what it waits for at once, and past
  // LOAD_BOUND_MS it says it takes longer than usual, names what Pacto still waits for and offers Try again and a way
  // out. Every loading state draws through this component (Waiting.test.ts holds the class check).
  export const LOAD_BOUND_MS = 10_000;
  type W = Window & { __pactoReady?: unknown; __pactoServe?: unknown; __pactoScale?: string; __pactoLoad?: { got: number; total: number; done?: boolean } };
  // R4-12 (RC23): the engine's download as it arrives (boot.js __pactoLoad), in words: '12.0 of 31.5 MB downloaded'
  const mb = (n: number) => (n / 1048576).toFixed(1);
  export function loadSaid(l: W['__pactoLoad'] = (window as W).__pactoLoad): string {
    if (!l || !booting()) return '';
    // R5-39: never a parenthesis inside the sentence a caller wraps in one; R8-36: the engine's size reads as its size, never
    // "engine of 38.9 MB": "the 38.9 MB engine is downloaded, starting it"
    if (l.done) return `the ${mb(l.got)} MB engine is downloaded, starting it`;
    return l.total ? `${mb(l.got)} of ${mb(l.total)} MB downloaded` : `${mb(l.got)} MB downloaded`;
  }
  // booting: the browser demo still starts its engine (boot.js: __pactoReady, then __pactoServe)
  export const booting = () => { const w = window as W; return !!w.__pactoReady && typeof w.__pactoServe !== 'function'; };
  // grown: the ?scale= the demo was opened with (boot.js __pactoScale), read from the query or the hash
  export const grown = () => (window as W).__pactoScale ?? '';
  // waitingFor: what Pacto waits for, in words, the same on every page
  export function waitingFor(): string {
    if (!booting()) return 'the answers this page reads';
    const s = grown();
    return s ? `the Pacto engine in this tab to build the large fleet you asked for (scale ${s})` : 'the Pacto engine in this tab to start';
  }
  // withoutScale: the same address with the large fleet left out, so a person who does not want to wait has a way out
  export function withoutScale(href = location.href): string {
    const u = new URL(href);
    u.searchParams.delete('scale');
    const [path, q = ''] = u.hash.split('?');
    const hq = new URLSearchParams(q);
    hq.delete('scale');
    u.hash = hq.toString() ? `${path}?${hq}` : path;
    return u.toString();
  }
</script>

<script lang="ts">
  import { onMount } from 'svelte';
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
  const again = () => { if (booting() || !retry) location.reload(); else { late = false; retried(); retry(); setTimeout(() => (late = true), LOAD_BOUND_MS); } };
</script>

<div class="waiting" data-waiting {...rest}>
  <p class="more" role="status"><span class="spin" aria-hidden="true">◌</span> {say}{#if load}{' '}<span class="more" data-waiting-load>({load})</span>{/if}{#if secs >= 2}{' '}<span class="more" aria-hidden="true" data-waiting-secs>{secs} s</span>{/if}</p>
  {#if late}
    <p class="callout warn" role="alert" data-waiting-late>This is taking longer than usual. Pacto is still waiting for {waitingFor()}{#if load}: {load}{/if}.
      <button type="button" class="btn sm" onclick={again} data-waiting-retry>Try again</button>
      {#if grown()}<a class="btn sm" href={withoutScale()} data-waiting-out>Open the usual fleet</a>{:else if location.hash.split('?')[0] !== '#/'}<a class="btn sm" href="#/" data-waiting-out>Go to Home</a>{/if}
    </p>
  {/if}
</div>
