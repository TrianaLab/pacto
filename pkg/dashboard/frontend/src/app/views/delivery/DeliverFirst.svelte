<script module lang="ts">
  import TASKS from '../../../lib/generated/tasks.json' with { type: 'json' };
  // #706 B8: the one deliver step for a published service with no Stage, in the task registry's words (pkg/tasks "Deliver a
  // published service to its first environment"): the same request `pacto delivery propose --service --environment --to`
  // sends. A member request is signed by a person (keyless, in their browser), so the dashboard plans it on the server
  // (POST /api/delivery/plan, the CLI's own plan) and gives the person the command that signs it.
  export const DELIVER_TASK = (TASKS as { name: string; cli?: string }[]).find((t) => t.name === 'Deliver a published service to its first environment')!;
  export const deliverCli = (svc: string, env: string, digest: string) =>
    DELIVER_TASK.cli!.replace('<service>', svc).replace('<first environment>', env).replace('<sha256 digest>', digest || '<sha256 digest>');
  export const deliverRequest = (svc: string, env: string, digest: string) => ({ namespace: '', service: svc, environment: env, to: digest });
</script>

<script lang="ts">
  import Waiting from '../../kit/Waiting.svelte';
  import { readOnce } from '../../data/delivery.ts';
  import { whyText } from '../../data/errors.ts';
  import { openDialog } from '../../ui.svelte.ts';
  // svc, ver and env: the service, the version to deliver and its first environment (the served services.undelivered row);
  // digest: what to deliver, pinned; primary: the page's one primary (the service page's header), else a row's button
  let { svc, ver, env, digest, primary = false }: { svc: string; ver: string; env: string; digest: string; primary?: boolean } = $props();
  // the plan's answer: '' while it is read, then the command a person runs to sign it, or why Pacto could not plan it
  let next = $state(''), why = $state('');
  function go() {
    next = ''; why = '';
    openDialog({ kind: 'custom', label: `Deliver ${svc} ${ver} to ${env}`, body });
    readOnce('deliveryPlan', deliverRequest(svc, env, digest) as never).then(
      (p) => { next = (p as { members?: { next?: string } }).members?.next || deliverCli(svc, env, digest); },
      (e: unknown) => { why = whyText(e); next = deliverCli(svc, env, digest); });
  }
</script>

{#snippet body()}<div class="dlv-first" data-deliver-first={svc}>
  <p>A person signs the request; each Stage then takes {ver} as its own gates decide.</p>
  {#if !next}<Waiting say="Planning it…" />
  {:else}{#if why}<p class="more" data-deliver-refused>Pacto could not plan it here: {why}. Sign it from a terminal where the hub is read:</p>{:else}<p class="more">Sign it from a terminal:</p>{/if}<p><code class="mono" data-deliver-cli>{next}</code></p>{/if}
</div>{/snippet}
<button type="button" class="btn{primary ? ' primary' : ' sm'}" data-deliver={svc} data-deliver-env={env} onclick={go}>Deliver to {env}</button>
