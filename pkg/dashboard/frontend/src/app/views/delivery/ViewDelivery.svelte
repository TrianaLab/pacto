<script module lang="ts">
  // The mockup's viewDelivery (#600, phase M8): Now (the live map), History, Published and a decision's page; the Stages and autonomy
  // addresses open the map. The page's data loads before it renders.
  import { readModel, readHistory, readPublished, readRefusals, historyOf, readDecision, withDecided } from '../../data/api/delivery.ts';
  import { ladderCode } from './delivery.ts';
  import { readTeams } from '../../data/api/home.ts';
  import type { Route } from '../../router.ts';

  export async function load(r: Route): Promise<Record<string, unknown>> {
    const sub = r.seg[1] ?? '';
    if (sub === 'decisions') { const id = r.seg.slice(2).join('/'); return { sub, id, D: await readDecision(id) }; }
    if (sub === 'history') {
      const [h, m] = await Promise.all([readHistory(), readModel().catch(() => null)]);
      return { sub, H: withDecided(historyOf(h)), envs: m ? m.model.rungs.map((x) => x.id) : [], asOf: h.asOf, code: m ? ladderCode(m.model) : null };
    }
    if (sub === 'published') {
      const [P, refused, m] = await Promise.all([readPublished(), readRefusals(), readModel().catch(() => null)]);
      return { sub, P, refused, code: m ? ladderCode(m.model) : null };
    }
    // Now (no tab) follows the Showing filter it draws; the Stages and autonomy tabs show every Stage, as the mockup's
    const [{ model }, h, teams] = await Promise.all([readModel(!sub), readHistory().catch(() => null), sub ? null : readTeams()]);
    return { sub: '', M: model, recent: withDecided(h ? historyOf(h) : []).slice(0, 3), teams };
  }
</script>

<script lang="ts">
  import DlvNow from './DlvNow.svelte';
  import DlvHistoryView from './DlvHistoryView.svelte';
  import DlvPublished from './DlvPublished.svelte';
  import DlvDecision from './DlvDecision.svelte';
  let props: Record<string, any> = $props();
</script>

{#if props.sub === 'decisions'}<DlvDecision D={props.D} id={props.id} />{:else if props.sub === 'history'}<DlvHistoryView H={props.H} envs={props.envs} asOf={props.asOf} code={props.code} route={props.route} />{:else if props.sub === 'published'}<DlvPublished P={props.P} refused={props.refused} code={props.code} route={props.route} />{:else}<DlvNow M={props.M} recent={props.recent} route={props.route} teams={props.teams} />{/if}
