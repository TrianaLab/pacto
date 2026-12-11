<script module lang="ts">
  // viewDelivery (#600, phase M8): Now (the live map), History, Published and a decision's page; the Stages and autonomy
  // addresses open the map. The page's data loads before it renders.
  import { readModel, readHistory, readPublished, readRefusals, historyOf, readDecision, withDecided, shipped } from '../../data/api/delivery.ts';
  import { pageParam } from '../../kit/kit.ts';
  import { ladderCode, passedOn } from './delivery.ts';
  import { readTeams } from '../../data/api/fleet.ts';
  import { loadIso } from '../../data/api/entity.ts';
  import type { Route } from '../../router.ts';

  export async function load(r: Route): Promise<Record<string, unknown>> {
    const sub = r.seg[1] ?? '';
    if (sub === 'decisions') {
      // the owner line names the service's team: a decision's model carries none, so the service is read beside it
      const id = r.seg.slice(2).join('/'); const D = await readDecision(id);
      const svc = D?.svc ? await loadIso(D.svc).catch(() => null) : null;
      return { sub, id, D, team: svc?.team ?? '' };
    }
    if (sub === 'history') {
      const [h, m, teams] = await Promise.all([readHistory(pageParam('hp', Infinity, r.query), r.query.get('env') || '', r.query.get('correlationID') || ''), readModel().catch(() => null), readTeams()]);
      return { sub, H: withDecided(historyOf(h)), page: h.page, counts: h.counts ?? null, envs: m ? m.model.rungs.map((x) => x.id) : [], asOf: h.asOf, code: m ? ladderCode(m.model) : null, teams };
    }
    if (sub === 'published') {
      const [P, refused, m, teams] = await Promise.all([readPublished(pageParam('pbp', Infinity, r.query)), readRefusals(), readModel().catch(() => null), readTeams()]);
      return { sub, P, refused, code: m ? ladderCode(m.model) : null, teams };
    }
    // Now (no tab) follows the Showing filter it draws; the Stages and autonomy tabs show every Stage
    const [{ model }, h, teams] = await Promise.all([readModel(!sub), readHistory().catch(() => null), sub ? null : readTeams()]);
    const H = h ? historyOf(h) : [];
    return { sub: '', M: model, recent: withDecided(H.filter(shipped(model))).slice(0, 3), stages: h?.page?.total ?? null /* changes: Now reads history by change */, teams, passed: passedOn(H, model.asOf) };
  }
</script>

<script lang="ts">
  import DlvNow from './DlvNow.svelte';
  import DlvHistoryView from './DlvHistoryView.svelte';
  import DlvPublished from './DlvPublished.svelte';
  import DlvDecision from './DlvDecision.svelte';
  let props: Record<string, any> = $props();
</script>

{#if props.sub === 'decisions'}<DlvDecision D={props.D} id={props.id} team={props.team} />{:else if props.sub === 'history'}<DlvHistoryView H={props.H} page={props.page} counts={props.counts} envs={props.envs} asOf={props.asOf} code={props.code} route={props.route} teams={props.teams} />{:else if props.sub === 'published'}<DlvPublished P={props.P} refused={props.refused} code={props.code} route={props.route} teams={props.teams} />{:else}<DlvNow M={props.M} recent={props.recent} stages={props.stages} route={props.route} teams={props.teams} passed={props.passed} />{/if}
