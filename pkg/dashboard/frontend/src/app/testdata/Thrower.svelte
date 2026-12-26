<script lang="ts">
  // A stand-in page that throws while it draws, as a keyed list with a repeated key does in a production build (R14-11)
  let { n }: { n: string } = $props();
  const v = $derived.by(() => { if (n === 'boom') throw Object.assign(new Error('https://svelte.dev/e/each_key_duplicate'), { name: 'Svelte error' }); return n; });
</script>

<h1 class="probe">{v}</h1>
