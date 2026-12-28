<script lang="ts">
  // The labels Pacto writes on every object it creates for an item. Its events are the page's one Audit section (round 3
  // W10, RC33: one Timeline per view), so this box links to no second history. The source annotation names the item's
  // own reference when the fleet serves it.
  let { kind, id, source = '' }: { kind: string; id: string; source?: string } = $props();
  const text = $derived(`labels:   # on every object it creates; cloud resources get the same keys as tags\n  app.kubernetes.io/managed-by: pacto\n  pacto.trianalab.io/block: ${id}\n  pacto.trianalab.io/kind: ${kind}\n  pacto.trianalab.io/block-version: <version>\nannotations:\n  pacto.trianalab.io/source: ${source || '<reference>'}@<digest>`);
</script>

<section class="card kd-hist" aria-labelledby="kdh-h"><h2 class="h4" id="kdh-h">What Pacto writes <span class="more">on every object it creates for {kind}/{id}</span></h2><details class="lbl"><summary>Labels and annotations</summary><pre class="code">{text}</pre></details></section>
