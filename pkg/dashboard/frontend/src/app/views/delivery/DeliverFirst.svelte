<script module lang="ts">
  import TASKS from '../../../lib/generated/tasks.json' with { type: 'json' };
  // #706 B8: the one deliver step for a published service no Stage delivers yet, in the task registry's words (pkg/tasks
  // "Deliver a published service to its first environment"): the request `pacto delivery propose --service --environment
  // --to` sends. On a cluster that reads no members it is proposed on the cluster's one Stage of the service
  // (delivery.LocalRequest); on a hub a person signs it in a terminal, one request per member.
  export const DELIVER_TASK = (TASKS as { name: string; cli?: string }[]).find((t) => t.name === 'Deliver a published service to its first environment')!;
  export const deliverCli = (svc: string, env: string, digest: string) =>
    DELIVER_TASK.cli!.replace('<service>', svc).replace('<first environment>', env).replace('<sha256 digest>', digest || '<sha256 digest>');
  export const deliverRequest = (svc: string, env: string, digest: string) => ({ namespace: '', service: svc, environment: env, to: digest });
</script>

<script lang="ts">
  import Waiting from '../../kit/Waiting.svelte';
  import { readOnce, deliverFirst, type DeliveryPlan } from '../../data/delivery.ts';
  import { toastAct } from '../../kit/acting.ts';
  import Act from '../../kit/Act.svelte';
  import { whyText } from '../../data/errors.ts';
  import { opCheckLine } from '../../data/opCheck.ts';
  import { toneGlyph } from '../../kit/kit.ts';
  import { refreshAttention } from '../../data/attention.svelte.ts';
  import { openDialog, closeDialog, toast } from '../../ui.svelte.ts';
  // svc, ver and env: the service, the version to deliver and its first environment (the served services.undelivered row);
  // digest: what to deliver, pinned; primary: the page's one primary (the service page's header), else a row's button
  let { svc, ver, env, digest, primary = false }: { svc: string; ver: string; env: string; digest: string; primary?: boolean } = $props();
  // the plan of the request (null while it is read), and why Pacto could not plan it
  let plan = $state<DeliveryPlan | null>(null), why = $state('');
  const hub = $derived(!!(plan as { members?: unknown } | null)?.members);
  function go() {
    plan = null; why = '';
    openDialog({ kind: 'custom', label: `Deliver ${svc} ${ver} to ${env}`, body });
    readOnce('deliveryPlan', deliverRequest(svc, env, digest) as never).then((p) => { plan = p as DeliveryPlan; }, (e: unknown) => { why = whyText(e); });
  }
  // the plan you reviewed is proposed with its intent digest after the Undo window (data/api/delivery deliverFirst): anything
  // that moved since fails with PlanStale, said in the toast
  function deliver() {
    if (!plan?.intentDigest) return;
    closeDialog();
    toastAct(`Deliver ${svc} ${ver} to ${env}`, `deliver:${svc}:${env}`, deliverFirst({ ...deliverRequest(svc, env, digest), intentDigest: plan.intentDigest }, (r) => {
      const st = r.operation?.spec?.stage ?? svc;
      void refreshAttention();
      toast(`${svc} ${ver} is on its way to ${env}: its Stage ${st} shows it moving on Delivery`, { act: ['Open Delivery', () => (location.hash = '#/delivery')] });
    }, (e) => toast(`Not delivered: ${whyText(e)}`, { act: ['Dismiss', () => {}] })));
  }
</script>

{#snippet body()}<div class="dlv-first" data-deliver-first={svc}>
  {#if !plan && !why}<Waiting say="Planning it…" />
  {:else if plan && hub}<p class="more">A person signs it in a terminal, one request per member:</p><p><code class="mono" data-deliver-cli>{(plan as { members?: { next?: string } }).members?.next || deliverCli(svc, env, digest)}</code></p>
  {:else if plan}
    {#if plan.verdicts?.length}<ul class="rows" data-deliver-checks>{#each plan.verdicts as v, i (i)}{@const c = opCheckLine(v as never)}<li data-op-check={c.tone} data-gate={v.gate}><span class="g g-{c.tone}" aria-hidden="true">{toneGlyph(c.tone)}</span> <span class="t1">{c.text}</span></li>{/each}</ul>{/if}
    {#if plan.question}<p class="more" data-deliver-question>{plan.question}</p>{/if}
    <p class="actions"><Act action={{ op: 'deliveryPropose', ref: `service:${svc}`, what: svc, off: plan.predicted === 'Rejected' ? 'The plan refuses it: its checks are listed above.' : !plan.intentDigest ? 'Pacto planned nothing to propose.' : '' }} class="btn primary" data-deliver-go onclick={deliver}>Deliver {ver} to {env}</Act></p>
  {/if}
  {#if why}<p class="callout warn" role="alert" data-deliver-refused>{why}</p>{/if}
  <p class="more">From a terminal: <code class="mono" data-deliver-cmd>{deliverCli(svc, env, digest)}</code></p>
</div>{/snippet}
<button type="button" class="btn{primary ? ' primary' : ' sm'}" data-deliver={svc} data-deliver-env={env} onclick={go}>Deliver to {env}</button>
