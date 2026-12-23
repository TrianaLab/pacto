<script module lang="ts">
  // viewDelivery (#600, phase M8; M16 phase 8): Now (To decide, Waiting, Moving now and the live map), History (the
  // Timeline filtered to promotions), Published and a decision's page; the Stages and autonomy
  // addresses open the map. The page's data loads before it renders.
  import { readModel, readToday, readPublished, readRefusals, historyOf } from '../../data/api/delivery.ts';
  import { readDecision } from '../../data/api/decision.ts';
  import { readAuditPage, auditQuery } from '../../data/api/ops.ts';
  import { PROMOTIONS, PROMOTION_ACTS } from './DlvHistoryView.svelte';
  import { pageParam } from '../../kit/kit.ts';
  import { ladderCode, passedOn } from './delivery.ts';
  import { readTeams } from '../../data/api/fleet.ts';
  import { loadIso } from '../../data/api/entity.ts';
  import { readMap } from '../../data/api/arrives.ts';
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
      // History is the Timeline filtered to promotions (#600 M16 phase 8): the Audit log's decisions, with its filters
      const [{ page }, m, teams] = await Promise.all([readAuditPage({ action: PROMOTION_ACTS, ...auditQuery(r.query), kind: [PROMOTIONS] }, pageParam('hp', Infinity, r.query)), readModel().catch(() => null), readTeams()]);
      return { sub, page, asOf: m?.model.asOf ?? '', code: m ? ladderCode(m.model) : null, teams };
    }
    if (sub === 'published') {
      const [P, refused, m, teams] = await Promise.all([readPublished(pageParam('pbp', Infinity, r.query)), readRefusals(), readModel().catch(() => null), readTeams()]);
      return { sub, P, refused, code: m ? ladderCode(m.model) : null, teams };
    }
    // Now (no tab) follows the Showing filter it draws; the Stages and autonomy tabs show every Stage
    // the platform map's ladder count reads with the page, so the ladders' heading never grows a Show all after it draws
    const [{ model, missing }, h, teams, map] = await Promise.all([readModel(!sub), readToday().catch(() => null), sub ? null : readTeams(), readMap()]);
    return { sub: '', M: model, missing, teams, passed: passedOn(h ? historyOf(h) : [], model.asOf), total: map?.ladders.length ?? null };
  }
</script>

<script lang="ts">
  import DlvNow from './DlvNow.svelte';
  import DlvHistoryView from './DlvHistoryView.svelte';
  import DlvPublished from './DlvPublished.svelte';
  import DlvDecision from './DlvDecision.svelte';
  let props: Record<string, any> = $props();
</script>

{#if props.sub === 'decisions'}<DlvDecision D={props.D} id={props.id} team={props.team} />{:else if props.sub === 'history'}<DlvHistoryView page={props.page} asOf={props.asOf} code={props.code} route={props.route} teams={props.teams} />{:else if props.sub === 'published'}<DlvPublished P={props.P} refused={props.refused} code={props.code} route={props.route} teams={props.teams} />{:else}<DlvNow M={props.M} missing={props.missing} route={props.route} teams={props.teams} passed={props.passed} total={props.total} />{/if}
