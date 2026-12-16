<script lang="ts">
  // stamp(): a short verdict in a tone.
  let { txt, tone }: { txt: string; tone: string } = $props();
</script>

<span class="stamp {tone}">{txt}</span>
