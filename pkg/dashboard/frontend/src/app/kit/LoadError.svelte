<script lang="ts">
  // LoadError (unified audit round 1, U25, RC23): the one way a page says a load failed. One sentence with the real cause
  // (Pacto updated, the connection dropped, or the plain reason) and one action whose label the sentence names: Reload
  // gets the new version, Try again reads again. Every page and kit part draws its failed load with this.
  import { retried, failureOf, type Failure } from '../data/errors.ts';
  // f: the failure already worded; error: the raw failure of a read (kit/Res), worded here by failureOf
  let { f: given, error, retry, ...rest }: { f?: Failure; error?: unknown; retry?: () => void; [k: `data-${string}`]: string | undefined } = $props();
  const f = $derived(given ?? failureOf(error));
  // R6-08: Try again reads the frame again too (who is signed in, the scope), never only the page's own read
  const act = () => { if (f.act === 'Reload' || !retry) { location.reload(); return; } retried(); retry(); };
</script>

<p class="callout err" role="alert" data-load-error={f.kind} {...rest}>{f.text}{' '}<button type="button" class="btn sm" onclick={act} data-load-error-act>{f.act}</button></p>
