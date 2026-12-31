<script lang="ts">
  // opsCard(): what changes for a platform engineer when the registry, not Git, holds the platform.
  import { OCIOPS } from '../../data/builder/reads.ts';
</script>

<section class="card opscard" aria-labelledby="ops-h"><h2 id="ops-h">From GitOps to OCIOps <span class="more">for platform engineers</span></h2><details class="md"><summary>What changes, item by item</summary><dl class="ops">{#each OCIOPS as [k, g, o] (k)}<div><dt>{k}</dt><dd><span class="more">{g}</span> <span aria-hidden="true">→</span><span class="visually-hidden"> becomes </span> <b>{o}</b></dd></div>{/each}</dl></details></section>
