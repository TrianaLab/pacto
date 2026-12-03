<script module lang="ts">
  export const hashS = (s: string) => [...s].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7);
</script>

<script lang="ts">
  // The mockup's avatar(): two letters on a hue from the id.
  let { id, big = false }: { id: string; big?: boolean } = $props();
</script>

<span class="av {big ? 'big' : ''}" aria-hidden="true" style="--h:{hashS(id) % 360}">{id.slice(0, 2).toUpperCase()}</span>
