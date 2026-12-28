<script lang="ts">
  // LoadError (unified audit round 1, U25, RC23): the one way a page says a load failed. One sentence with the real cause
  // (Pacto updated, the connection dropped, it is slow, or the plain reason) and one action whose label the sentence names:
  // Reload gets the new version, Try again reads again. Drawn by the one State (R12-12, RC60): a slow read is its own state.
  import State from './State.svelte';
  import { failureOf, type Failure } from '../data/errors.ts';
  // f: the failure already worded; error: the raw failure of a read (kit/Res), worded here by failureOf
  let { f: given, error, retry, ...rest }: { f?: Failure; error?: unknown; retry?: () => void; [k: `data-${string}`]: string | undefined } = $props();
  const f = $derived(given ?? failureOf(error));
</script>

<State state={f.kind === 'slow' ? 'slow' : 'error'} {f} {retry} {...rest} />
