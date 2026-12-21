<script lang="ts">
  // LoadError (unified audit round 1, U25, RC23): the one way a page says a load failed. One sentence with the real cause
  // (Pacto updated, the connection dropped, or the plain reason) and one action whose label the sentence names: Reload
  // gets the new version, Try again reads again. Every page and kit part draws its failed load with this.
  import type { Failure } from '../data/errors.ts';
  let { f, retry, ...rest }: { f: Failure; retry?: () => void; [k: `data-${string}`]: string | undefined } = $props();
  const act = () => (f.act === 'Reload' || !retry ? location.reload() : retry());
</script>

<p class="callout err" role="alert" data-load-error={f.kind} {...rest}>{f.text}{' '}<button type="button" class="btn sm" onclick={act} data-load-error-act>{f.act}</button></p>
