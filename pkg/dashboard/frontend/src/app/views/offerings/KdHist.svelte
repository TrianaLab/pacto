<script lang="ts">
  // The mockup's kind-detail History section: the Audit log filtered to the item, and the labels Pacto writes on every
  // object it creates for it. The source annotation names the item's own reference when the fleet serves it.
  import { withQ } from '../../kit/kit.ts';
  let { kind, id, source = '' }: { kind: string; id: string; source?: string } = $props();
  const text = $derived(`labels:   # on every object it creates; cloud resources get the same keys as tags\n  app.kubernetes.io/managed-by: pacto\n  pacto.trianalab.io/block: ${id}\n  pacto.trianalab.io/kind: ${kind}\n  pacto.trianalab.io/block-version: <version>\nannotations:\n  pacto.trianalab.io/source: ${source || '<reference>'}@<digest>`);
</script>

<section class="card kd-hist" aria-labelledby="kdh-h"><h2 class="h4" id="kdh-h">History and what Pacto writes <span class="more">{kind}/{id}</span></h2><p><a class="btn sm" href={withQ('#/audit', { obj: id })}>History</a> <span class="more">every publish, approval, operation and deletion of {id} in the Audit log</span></p><details class="lbl"><summary>What Pacto writes</summary><pre class="code">{text}</pre></details></section>
