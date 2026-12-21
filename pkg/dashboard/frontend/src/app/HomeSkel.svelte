<script lang="ts">
  // Home's loading skeleton (#600 M16 phase 6): rows in the to do column and the drawing's place, while the first answers
  // read; its title and one line saying what it waits for paint at once (cold test 2, M9: grey rows alone for seconds).
  // The browser demo first starts its engine (boot.js: __pactoReady, then __pactoServe), the seconds of the wait: the line
  // says so (r4 M1); Home draws about a fifth of a second after the engine answers
  // Past the one load bound it says what it still waits for and offers a way out (kit/Waiting.svelte, U01)
  import Waiting, { booting } from './kit/Waiting.svelte';
  let { retry }: { retry?: () => void } = $props();
</script>

<div class="page home-skel"><h1>Home</h1><Waiting say={booting() ? 'Starting Pacto in your browser: the first visit takes a few seconds…' : 'Reading what needs you…'} {retry} /><div aria-hidden="true"><i></i><i></i><i></i><i></i><i></i></div><div aria-hidden="true"><i></i><i class="skel-map"></i></div></div>
