<script module lang="ts">
  // The mockup's viewDelivery (#600, phase M8): Now (the live map), History and Published; the Stages and autonomy
  // addresses open the map. The page's data loads before it renders.
  import { readModel, readHistory, readPublished, readRefusals, historyOf } from '../../data/api/delivery.ts';
  import { legacyHref } from '../../router.ts';
  import type { Route } from '../../router.ts';

  export async function load(r: Route): Promise<Record<string, unknown>> {
    const sub = r.seg[1] ?? '';
    // a decision's page is not ported yet: it opens on the current dashboard
    if (sub === 'decisions') return { sub, legacy: legacyHref(r.path) };
    if (sub === 'history') {
      const [h, m] = await Promise.all([readHistory(), readModel().catch(() => null)]);
      return { sub, H: historyOf(h), envs: m ? m.model.rungs.map((x) => x.id) : [], asOf: h.asOf };
    }
    if (sub === 'published') {
      const [P, refused] = await Promise.all([readPublished(), readRefusals()]);
      return { sub, P, refused };
    }
    const [{ model }, h] = await Promise.all([readModel(), readHistory().catch(() => null)]);
    return { sub: '', M: model, recent: h ? historyOf(h).slice(0, 3) : [] };
  }
</script>

<script lang="ts">
  import DlvNow from './DlvNow.svelte';
  import DlvHistoryView from './DlvHistoryView.svelte';
  import DlvPublished from './DlvPublished.svelte';
  let props: Record<string, any> = $props();
</script>

{#if props.sub === 'decisions'}<div class="empty" data-port="pending"><b>This page is not on the new dashboard yet</b><a href={props.legacy}>Open it on the current dashboard</a></div>{:else if props.sub === 'history'}<DlvHistoryView H={props.H} envs={props.envs} asOf={props.asOf} route={props.route} />{:else if props.sub === 'published'}<DlvPublished P={props.P} refused={props.refused} route={props.route} />{:else}<DlvNow M={props.M} recent={props.recent} route={props.route} />{/if}
