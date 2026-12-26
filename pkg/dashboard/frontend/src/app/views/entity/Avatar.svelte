<script module lang="ts">
  // a stable hue per id (a hash, never a figure)
  export const hashS = (s: string) => { let h = 7; for (const c of s) h = (h * 31 + c.charCodeAt(0)) >>> 0; return h; };
</script>

<script lang="ts">
  // avatar(): two letters on a hue from the id.
  let { id, big = false }: { id: string; big?: boolean } = $props();
</script>

<span class="av {big ? 'big' : ''}" aria-hidden="true" style="--h:{hashS(id) % 360}">{id.slice(0, 2).toUpperCase()}</span>
