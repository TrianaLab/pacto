<script module lang="ts">
  // viewDelivery (#600, phase M8; M16 phase 8): Now (To decide, Waiting, Moving now and the live map), History (the
  // Timeline filtered to promotions), Published and a decision's page; the Stages and autonomy
  // addresses open the map. The page's data loads before it renders.
  import { readModel, readPublished, readRefusals } from '../../data/delivery.ts';
  import { readDecision } from '../../data/delivery.ts';
  import { readAuditPage, auditQuery } from '../../data/delivery.ts';
  import { PROMOTIONS, DECIDED } from './DlvHistoryView.svelte';
  import { pageParam } from '../../kit/kit.ts';
  import { ladderCode } from './delivery.ts';
  import { readTeams } from '../../data/delivery.ts';
  import { loadIso } from '../../data/delivery.ts';
  import type { Route } from '../../router.ts';
  import { deliveryAbsent } from '../../data/errors.ts';

  // A dashboard that serves no delivery (profile observe, delivery.enabled=false) answers every read with the
  // DeliveryAbsent refusal: the page says so, and how to turn it on, never "This page could not load"
  export async function load(r: Route): Promise<Record<string, unknown>> {
    try { return await read(r); } catch (e) { if (deliveryAbsent(e)) return { sub: 'absent', why: e.message }; throw e; }
  }
  async function read(r: Route): Promise<Record<string, unknown>> {
    const sub = r.seg[1] ?? '';
    if (sub === 'decisions') {
      // the owner line names the service's team: a decision's model carries none, so the service is read beside it
      const id = r.seg.slice(2).join('/'); const D = await readDecision(id);
      const svc = D?.svc ? await loadIso(D.svc).catch(() => null) : null;
      return { sub, id, D, team: svc?.team ?? '' };
    }
    if (sub === 'history') {
      // History is the Timeline filtered to promotions (#600 M16 phase 8): the Audit log's decisions, with its filters
      const [{ page }, m, teams] = await Promise.all([readAuditPage({ did: [DECIDED], ...auditQuery(r.query), kind: [PROMOTIONS] }, pageParam('hp', Infinity, r.query)), readModel().catch(() => null), readTeams()]);
      return { sub, page, asOf: m?.model.asOf ?? '', code: m ? ladderCode(m.model) : null, teams };
    }
    if (sub === 'published') {
      const [P, refused, m, teams] = await Promise.all([readPublished(pageParam('pbp', Infinity, r.query)), readRefusals(), readModel().catch(() => null), readTeams()]);
      return { sub, P, refused, code: m ? ladderCode(m.model) : null, teams };
    }
    // Now (no tab) follows the Showing filter it draws; the Stages and autonomy tabs show every Stage
    const [{ model, missing }, teams] = await Promise.all([readModel(!sub), sub ? null : readTeams()]);
    return { sub: '', M: model, missing, teams };
  }
</script>

<script lang="ts">
  import DlvNow from './DlvNow.svelte';
  import DlvHistoryView from './DlvHistoryView.svelte';
  import DlvPublished from './DlvPublished.svelte';
  import DlvDecision from './DlvDecision.svelte';
  import PageHeader from '../../PageHeader.svelte';
  import Empty from '../../kit/Empty.svelte';
  let props: Record<string, any> = $props();
</script>

{#if props.sub === 'absent'}<PageHeader title="Delivery" /><Empty title="Delivery is off on this installation" why="Pacto reads and checks here, and promotes nothing. {props.why}" act={null} data-delivery-absent="1" />{:else if props.sub === 'decisions'}<DlvDecision D={props.D} id={props.id} team={props.team} />{:else if props.sub === 'history'}<DlvHistoryView page={props.page} asOf={props.asOf} code={props.code} route={props.route} teams={props.teams} />{:else if props.sub === 'published'}<DlvPublished P={props.P} refused={props.refused} code={props.code} route={props.route} teams={props.teams} />{:else}<DlvNow M={props.M} missing={props.missing} route={props.route} teams={props.teams} />{/if}
